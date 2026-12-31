package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername"
	"github.com/chunisupport/chunisupport-api/internal/info"
	api_internal "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

const (
	tokyoLayout     = "2006/01/02 15:04"
	defaultSlotName = "none"
)

// playerDataUsecase は PlayerDataUsecase の実装です。
type playerDataUsecase struct {
	tm               TransactionManager
	userRepo         repository.UserRepository
	playerRepo       repository.PlayerRepository
	playerRecRepo    repository.PlayerRecordRepository
	worldsendRecRepo repository.WorldsendRecordRepository
	honorRepo        repository.HonorRepository
	playerDataRepo   repository.PlayerDataRepository
	lockedRepo       repository.PlayerLockedSongRepository
	masterCache      repository.PlayerDataMasterProvider
	scoreHistoryRepo repository.ScoreHistoryRepository
	courseRepo       repository.CourseRepository
	// appHMACSecret は登録元アカウントを識別するハッシュの秘密鍵です。
	appHMACSecret []byte
}

// NewPlayerDataUsecase は PlayerDataUsecase の実装を生成します。
// scoreHistoryRepo はスコア履歴の保存、courseRepo はコース記録の保存に使います。
// appHMACSecret は、譜面定数調査用IDから登録元のCHUNITHMアカウントを識別するハッシュを作るために使います。
func NewPlayerDataUsecase(
	tm TransactionManager,
	userRepo repository.UserRepository,
	playerRepo repository.PlayerRepository,
	playerRecRepo repository.PlayerRecordRepository,
	worldsendRecRepo repository.WorldsendRecordRepository,
	honorRepo repository.HonorRepository,
	playerDataRepo repository.PlayerDataRepository,
	lockedRepo repository.PlayerLockedSongRepository,
	masterCache repository.PlayerDataMasterProvider,
	scoreHistoryRepo repository.ScoreHistoryRepository,
	courseRepo repository.CourseRepository,
	appHMACSecret []byte,
) PlayerDataUsecase {
	if playerRecRepo == nil {
		panic("player record repository is required")
	}
	if lockedRepo == nil {
		panic("player locked song repository is required")
	}

	return &playerDataUsecase{
		tm:               tm,
		userRepo:         userRepo,
		playerRepo:       playerRepo,
		playerRecRepo:    playerRecRepo,
		worldsendRecRepo: worldsendRecRepo,
		honorRepo:        honorRepo,
		playerDataRepo:   playerDataRepo,
		lockedRepo:       lockedRepo,
		masterCache:      masterCache,
		scoreHistoryRepo: scoreHistoryRepo,
		courseRepo:       courseRepo,
		appHMACSecret:    appHMACSecret,
	}
}

// Register はCHUNITHMプレイヤーデータをトランザクション内で登録・更新します。
// プレイヤー情報、称号、スコアの各種データを処理し、結果をPlayerDataResultで返します。
func (us *playerDataUsecase) Register(ctx context.Context, user *entity.User, payload *PlayerDataPayload, bodyHash string) (*api_internal.PlayerDataResult, error) {
	if user == nil {
		return nil, errors.New("invalid request: user is nil")
	}
	// 名前や日時の検証で payload のフィールドを参照するため、validatePlayerDataPayload より先に nil を弾きます。
	if payload == nil {
		return nil, &PlayerDataValidationError{Field: "payload", Message: "payload cannot be nil"}
	}

	nameVO, err := playername.NewPlayerName(payload.Name)
	if err != nil {
		return nil, &PlayerDataValidationError{Field: "name", Message: err.Error(), Err: err}
	}

	lastPlayedAt, updatedAt, err := parsePlayerDataTimes(payload.LastPlayed, payload.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if err := validatePlayerDataUpdatedAt(updatedAt, time.Now()); err != nil {
		return nil, err
	}

	if err := validatePlayerDataPayload(payload); err != nil {
		slog.WarnContext(ctx, "player data validation failed", "user_id", user.ID, "error", err.Error())
		return nil, fmt.Errorf("invalid player data: %w", err)
	}

	if err := validatePlayLogCount(payload.ScoreHistory); err != nil {
		return nil, err
	}

	teamObservation, err := newPlayerTeamObservation(payload.Team)
	if err != nil {
		return nil, err
	}

	summaryInput := &PlayerDataSummaryInput{
		Name:                     nameVO.String(),
		Level:                    payload.Level,
		OfficialRating:           normalizeOfficialMetric(*payload.Rating),
		OfficialOverpower:        normalizeOfficialMetric(*payload.Overpower.Value),
		OfficialOverpowerPercent: normalizeOfficialMetric(*payload.Overpower.Percentage),
		LastPlayedAt:             lastPlayedAt,
		TeamResolved:             teamObservation.resolved,
		Team:                     teamObservation.team,
	}
	// 古いブックマークレットは調査用IDを送らないため、形式が正しい場合だけ登録元アカウントの照合に使います。
	if hash, hashErr := friendcodehash.Compute(us.appHMACSecret, payload.ResearchPlayerID); hashErr == nil {
		summaryInput.FriendCodeHash = &hash
	}

	result := &api_internal.PlayerDataResult{
		AppVersion:     payload.AppVersion,
		ImportedAt:     time.Now().UTC(),
		Changes:        []api_internal.PlayerDataRecordChange{},
		SkippedRecords: []api_internal.SkippedRecord{},
	}
	registeredSPHonors := make([]registeredSPHonor, 0, 1)

	err = us.tm.Transactional(ctx, func(tx repository.Executor) error {
		lockedUser, lockErr := us.userRepo.FindByIDForUpdate(ctx, tx, user.ID)
		if lockErr != nil {
			return fmt.Errorf("failed to lock user before player data registration: %w", lockErr)
		}

		// 最初の非ロック読み取りより先にプレイヤーをロックし、未解禁設定の直前の更新も取り込みます。
		existingPlayer, lockErr := us.playerRepo.FindByUserIDForUpdate(ctx, tx, lockedUser.ID)
		if lockErr != nil {
			return lockErr
		}

		masters, loadErr := us.loadMasterData(ctx, tx, payload)
		if loadErr != nil {
			return loadErr
		}

		playLogs, validationErr := buildPlayLogs(payload.ScoreHistory, masters)
		if validationErr != nil {
			return validationErr
		}

		classID, baseID, classErr := resolveClassEmblemIDs(payload.ClassEmblem, masters)
		if classErr != nil {
			return classErr
		}
		summaryInput.ClassEmblemID = classID
		summaryInput.ClassBaseID = baseID
		summaryInput.PossessionID = resolvePossessionID(payload.Possession, masters)

		player, previousPlayer, prepareErr := us.preparePlayer(ctx, tx, lockedUser, existingPlayer, summaryInput, updatedAt)
		if prepareErr != nil {
			return prepareErr
		}
		playerID := player.ID
		result.PlayerID = playerID
		replayed, identityErr := us.validatePlayerDataIdentity(ctx, tx, playerID, updatedAt, bodyHash)
		if identityErr != nil {
			return identityErr
		}

		beforeRecords, beforeRecordsErr := us.playerRecRepo.FindByPlayerID(ctx, tx, playerID)
		if beforeRecordsErr != nil {
			return fmt.Errorf("failed to fetch player records before registration: %w", beforeRecordsErr)
		}
		beforeWorldsendRecords, beforeWorldsendRecordsErr := us.worldsendRecRepo.FindByPlayerID(ctx, tx, playerID)
		if beforeWorldsendRecordsErr != nil {
			return fmt.Errorf("failed to fetch player worldsend records before registration: %w", beforeWorldsendRecordsErr)
		}
		beforeStatistics, beforeStatisticsErr := service.CalculatePlayerRecordStatistics(beforeRecords, beforeWorldsendRecords)
		if beforeStatisticsErr != nil {
			return fmt.Errorf("failed to aggregate player records before registration: %w", beforeStatisticsErr)
		}

		skippedRecords := make([]api_internal.SkippedRecord, 0, 4)

		honorSkipped, registeredHonors, honorErr := us.applyHonors(ctx, tx, playerID, payload.Honors, masters)
		if honorErr != nil {
			return honorErr
		}
		registeredSPHonors = registeredHonors
		skippedRecords = append(skippedRecords, honorSkipped...)

		var resolvedPlayLogs []validatedPlayLog
		var newRecordTimes *playLogNewRecordTimes
		// 再送時はマスタの更新だけで保存済みの紐付けが変わらないようにします。
		if !replayed {
			var resolveErr error
			resolvedPlayLogs, resolveErr = us.resolvePlayLogs(ctx, tx, playLogs)
			if resolveErr != nil {
				return resolveErr
			}
			newRecordTimes = buildPlayLogNewRecordTimes(resolvedPlayLogs, updatedAt)
		}

		counts, scoreSkipped, changes, statistics, overpowerSummary, afterRecords, scoreErr := us.applyScoresWithNewRecordTimes(ctx, tx, playerID, payload.Scores, masters, updatedAt, beforeRecords, beforeStatistics, newRecordTimes)
		if scoreErr != nil {
			return scoreErr
		}
		if !replayed {
			if err := us.savePlayLogs(ctx, tx, playerID, resolvedPlayLogs); err != nil {
				return err
			}
		}
		skippedRecords = append(skippedRecords, scoreSkipped...)
		summaryInput.OverpowerValue = overpowerSummary.Value
		summaryInput.OverpowerPercent = overpowerSummary.Percent

		// 保存後のレコードからレーティングを求め、プレイヤーの保存をこの1回にまとめます。
		// プレイヤー行は冒頭でロック済みのため、読み直さずに同じ集約へ反映します。
		ratingStats, ratingErr := calculateRatingStats(afterRecords)
		if ratingErr != nil {
			return ratingErr
		}
		player.ChangeOverpower(summaryInput.OverpowerValue, summaryInput.OverpowerPercent)
		player.ChangeCalculatedRatings(ratingStats.PlayerRating, ratingStats.BestAverage, ratingStats.NewAverage)
		if saveErr := us.playerRepo.Save(ctx, tx, player); saveErr != nil {
			return saveErr
		}

		result.Counts = counts
		result.Counts.HonorsSkipped = len(honorSkipped)
		result.Changes = changes
		profileNames := masters.ProfileNames(summaryInput.ClassEmblemID, summaryInput.ClassBaseID, summaryInput.PossessionID)
		result.Profile = api_internal.PlayerDataProfile{
			PlayerID:          playerID,
			Name:              summaryInput.Name,
			Level:             summaryInput.Level,
			Rating:            &ratingStats.PlayerRating,
			ClassEmblemID:     summaryInput.ClassEmblemID,
			ClassEmblemBaseID: summaryInput.ClassBaseID,
			PossessionID:      summaryInput.PossessionID,
			ClassEmblem:       profileNames.ClassEmblem,
			ClassEmblemBase:   profileNames.ClassEmblemBase,
			Possession:        profileNames.Possession,
			LastPlayedAt:      summaryInput.LastPlayedAt,
			OverpowerValue:    summaryInput.OverpowerValue,
			OverpowerPercent:  summaryInput.OverpowerPercent,
		}
		result.Summary = api_internal.PlayerDataSummary{
			Name:             summaryInput.Name,
			Level:            summaryInput.Level,
			Rating:           &ratingStats.PlayerRating,
			LastPlayedAt:     summaryInput.LastPlayedAt,
			OverpowerValue:   summaryInput.OverpowerValue,
			OverpowerPercent: summaryInput.OverpowerPercent,
		}
		var previousRating *float64
		var previousOverpowerValue *float64
		if previousPlayer != nil {
			previousRating = previousPlayer.CalculatedRating
			previousOverpowerValue = previousPlayer.OverpowerValue
		}
		result.MetricDiffs = api_internal.PlayerDataMetricDiffs{
			Rating:           buildPlayerDataFloat64Diff(previousRating, &ratingStats.PlayerRating),
			OverpowerValue:   buildPlayerDataFloat64Diff(previousOverpowerValue, summaryInput.OverpowerValue),
			OverpowerPercent: buildPlayerDataOverpowerPercentDiff(previousOverpowerValue, summaryInput.OverpowerPercent, overpowerSummary.MaxOverpowerTotal),
		}
		result.Statistics = statistics
		result.SkippedRecords = skippedRecords

		latestUpdate, latestUpdateErr := buildPlayerLatestUpdate(result, updatedAt, bodyHash)
		if latestUpdateErr != nil {
			return latestUpdateErr
		}
		if latestUpdateErr = us.playerDataRepo.SaveLatestUpdate(ctx, tx, latestUpdate); latestUpdateErr != nil {
			if errors.Is(latestUpdateErr, entity.ErrConflictingPlayerDataBody) {
				return &PlayerDataConflictError{Reason: latestUpdateErr.Error(), Err: latestUpdateErr}
			}
			return latestUpdateErr
		}

		return nil
	})
	if err != nil {
		return nil, withPlayerDataRegistrationContext(user.ID, result.PlayerID, err)
	}

	logRegisteredSPHonors(ctx, registeredSPHonors)

	slog.InfoContext(ctx, "player data imported", "user_id", user.ID, "player_id", result.PlayerID, "hash", bodyHash)
	return result, nil
}

func withPlayerDataRegistrationContext(userID, playerID int, err error) error {
	if _, ok := errors.AsType[*PlayerDataValidationError](err); ok {
		return err
	}
	if _, ok := errors.AsType[*PlayerDataNotFoundError](err); ok {
		return err
	}
	if _, ok := errors.AsType[*PlayerDataConflictError](err); ok {
		return err
	}
	return fmt.Errorf("player data registration failed (user_id=%d, player_id=%d): %w", userID, playerID, err)
}

func (us *playerDataUsecase) validatePlayerDataIdentity(ctx context.Context, tx repository.Executor, playerID int, updatedAt time.Time, bodyHash string) (bool, error) {
	latestUpdate, err := us.playerDataRepo.FindLatestUpdateByPlayerIDForUpdate(ctx, tx, playerID)
	if err != nil {
		if errors.Is(err, repository.ErrPlayerLatestUpdateNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("failed to validate player data identity: %w", err)
	}
	if err := latestUpdate.ValidateInputIdentity(updatedAt, bodyHash); err != nil {
		return false, &PlayerDataConflictError{Reason: err.Error(), Err: err}
	}
	return latestUpdate.SourceUpdatedAt().Equal(updatedAt), nil
}

// parsePlayerDataTimes はゲーム由来の時刻をUTCへ正規化します。
// lastPlayed はCHUNITHM-NETが日本時間の時刻として出力する仕様であり、API出力用timezoneとは独立しています。
// updatedAtRaw の秒未満は切り捨てます。players.data_collected_at は秒精度で、端数を残すと保存時の四捨五入で
// 保存値が送信値より進み、同じデータの再送を古いデータと誤って判定するためです。
func parsePlayerDataTimes(lastPlayed, updatedAtRaw string) (*time.Time, time.Time, error) {
	var lastPlayedAt *time.Time
	if strings.TrimSpace(lastPlayed) != "" {
		parsed, err := parsePlayerDataJST(lastPlayed)
		if err != nil {
			return nil, time.Time{}, &PlayerDataValidationError{
				Field:   "last_played",
				Message: fmt.Sprintf("must match %s: %v", tokyoLayout, err),
				Err:     err,
			}
		}
		lastPlayedAt = &parsed
	}

	updatedAt, err := time.Parse(time.RFC3339, updatedAtRaw)
	if err != nil {
		return nil, time.Time{}, &PlayerDataValidationError{
			Field:   "updated_at",
			Message: fmt.Sprintf("must be RFC3339: %v", err),
			Err:     err,
		}
	}

	return lastPlayedAt, updatedAt.UTC().Truncate(time.Second), nil
}

// validatePlayerDataUpdatedAt は更新日時がサーバーの現在時刻より進みすぎていないことを確認します。
// 未来の日時を保存すると、以後の正しい日時の登録がその日時まで古いデータとして拒否され続けるためです。
func validatePlayerDataUpdatedAt(updatedAt, now time.Time) error {
	if updatedAt.After(now.Add(info.PlayerDataMaxClockSkew)) {
		return &PlayerDataValidationError{
			Field:   "updated_at",
			Message: fmt.Sprintf("must not be more than %s ahead of the server time", info.PlayerDataMaxClockSkew),
		}
	}
	return nil
}

var playerDataJST = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		return time.FixedZone("Asia/Tokyo", 9*60*60)
	}
	return loc
}()

func parsePlayerDataJST(value string) (time.Time, error) {
	parsed, err := time.ParseInLocation(tokyoLayout, value, playerDataJST)
	return parsed.UTC(), err
}

// preparePlayer はロック済みのプレイヤーへ今回のプロフィールと公式指標を反映し、反映後と更新前の状態を返します。
// 既存プレイヤーの保存は登録処理の最後に1回だけ行います。
// 未登録の場合だけ、記録の外部キーに使うIDを確定するためここで作成して保存します。
func (us *playerDataUsecase) preparePlayer(ctx context.Context, tx repository.Executor, user *entity.User, existingPlayer *entity.Player, summary *PlayerDataSummaryInput, updatedAt time.Time) (*entity.Player, *entity.Player, error) {
	playerName, err := playername.NewPlayerName(summary.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid player name: %w", err)
	}

	player := existingPlayer
	var previousPlayer *entity.Player
	if player == nil {
		player = entity.NewPlayer(user.ID, playerName)
	} else {
		previous := *player
		previousPlayer = &previous
	}
	// 別アカウントのデータで上書きしないよう、プロフィールを変える前に登録元アカウントを照合します。
	if summary.FriendCodeHash != nil {
		if err := player.VerifyOrSetFriendCodeHash(*summary.FriendCodeHash); err != nil {
			return nil, nil, err
		}
	}
	player.ChangeProfileWithPossession(playerName, summary.Level, summary.ClassEmblemID, summary.ClassBaseID, summary.PossessionID, summary.LastPlayedAt)
	if summary.TeamResolved {
		player.ChangeTeam(summary.Team)
	}

	if err := player.ChangeOfficialMetrics(summary.OfficialRating, summary.OfficialOverpower, summary.OfficialOverpowerPercent, updatedAt); err != nil {
		return nil, nil, &PlayerDataConflictError{Reason: err.Error(), Err: err}
	}

	if existingPlayer == nil {
		if err := us.playerRepo.Save(ctx, tx, player); err != nil {
			return nil, nil, err
		}
	}

	if user.PlayerID == nil || *user.PlayerID != player.ID {
		user.LinkPlayer(player.ID)
		if err := us.userRepo.Save(ctx, tx, user); err != nil {
			return nil, nil, err
		}
	}

	return player, previousPlayer, nil
}

func (us *playerDataUsecase) Delete(ctx context.Context, user *entity.User) error {
	if user == nil {
		return errors.New("invalid request")
	}

	return us.tm.Transactional(ctx, func(tx repository.Executor) error {
		lockedUser, err := us.userRepo.FindByIDForUpdate(ctx, tx, user.ID)
		if err != nil {
			return fmt.Errorf("failed to lock user before deleting player data: %w", err)
		}

		if err := us.playerRepo.DeleteByUserID(ctx, tx, user.ID); err != nil {
			return fmt.Errorf("failed to delete player data: %w", err)
		}

		if !lockedUser.HasLinkedPlayer() {
			return nil
		}

		lockedUser.UnlinkPlayer()
		if err := us.userRepo.Save(ctx, tx, lockedUser); err != nil {
			return fmt.Errorf("failed to unlink player from user: %w", err)
		}

		return nil
	})
}
