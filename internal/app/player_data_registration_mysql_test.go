package app

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	infra "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingPlayerRecordRepository struct {
	domainrepo.PlayerRecordRepository
	findByPlayerIDCalls int
}

func (r *countingPlayerRecordRepository) FindByPlayerID(ctx context.Context, exec domainrepo.Executor, playerID int) ([]*entity.PlayerRecord, error) {
	r.findByPlayerIDCalls++
	return r.PlayerRecordRepository.FindByPlayerID(ctx, exec, playerID)
}

func TestPlayerDataRegistrationMySQL_全件取得1回でDB再取得の結果と一致する(t *testing.T) {
	db := mysqltest.NewDatabase(t, "PLAYER_PERSISTENCE_MYSQL_DSN")
	ctx := context.Background()

	// Given: ユーザー・楽曲（通常・ULTIMA・未解禁対象・削除済み・WE）を準備する
	_, err := db.ExecContext(ctx, `INSERT INTO users (id, username) VALUES (101, 'regtestuser')`)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_deleted, is_worldsend) VALUES
			(1, '0000000000000001', 'Song One', 'Artist 1', 1, '1001', 0, 0),
			(2, '0000000000000002', 'Song Two', 'Artist 2', 1, '1002', 0, 0),
			(3, '0000000000000003', 'Song Three', 'Artist 3', 1, '1003', 0, 0),
			(4, '0000000000000004', 'Deleted Song', 'Artist 4', 1, '1004', 1, 0),
			(5, '0000000000000005', 'Worldsend Song', 'Artist 5', 1, '2001', 0, 1)
	`)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES
			(11, 1, 4, 15.0),
			(12, 2, 4, 14.5),
			(13, 3, 4, 13.8),
			(14, 3, 5, 14.9),
			(15, 4, 4, 15.4)
	`)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO worldsend_charts (id, song_id, level_star, attribute) VALUES
			(21, 5, 5, '狂')
	`)
	require.NoError(t, err)

	masterCache, err := masterdata.Preload(ctx, db)
	require.NoError(t, err)

	userRepo := infra.NewUserRepository(db)
	playerRepo := infra.NewPlayerRepository()
	rawPlayerRecordRepo := infra.NewPlayerRecordRepository(db, masterCache)
	countingRecordRepo := &countingPlayerRecordRepository{PlayerRecordRepository: rawPlayerRecordRepo}
	worldsendRecordRepo := infra.NewWorldsendRecordRepository(db, masterCache)
	honorRepo := infra.NewHonorRepository()
	playerDataRepo := infra.NewPlayerDataRepository(db)
	lockedRepo := infra.NewPlayerLockedSongRepository()
	scoreHistoryRepo := infra.NewScoreHistoryRepository(db)
	courseRepo := infra.NewCourseRepository(db)
	tm := transaction.NewTransactionManager(db)

	uc := usecase.NewPlayerDataUsecase(
		tm,
		userRepo,
		playerRepo,
		countingRecordRepo,
		worldsendRecordRepo,
		honorRepo,
		playerDataRepo,
		lockedRepo,
		masterCache,
		scoreHistoryRepo,
		courseRepo,
		nil,
	)

	user, err := userRepo.FindByID(ctx, db, 101)
	require.NoError(t, err)

	verifyMatchesDB := func(t *testing.T, playerID int, beforeStats service.PlayerRecordStatisticsSnapshot, got *playerdataresult.PlayerDataResult) service.PlayerRecordStatisticsSnapshot {
		t.Helper()
		dbRecords, err := rawPlayerRecordRepo.FindByPlayerID(ctx, db, playerID)
		require.NoError(t, err)
		dbWorldsend, err := worldsendRecordRepo.FindByPlayerID(ctx, db, playerID)
		require.NoError(t, err)
		afterStats, err := service.CalculatePlayerRecordStatistics(dbRecords, dbWorldsend)
		require.NoError(t, err)

		// 統計差分が DB再取得の結果と一致すること
		assert.Equal(t, beforeStats.Overall.TotalHighScore, got.Statistics.Overall.TotalHighScore.Before)
		assert.Equal(t, afterStats.Overall.TotalHighScore, got.Statistics.Overall.TotalHighScore.After)
		assert.Equal(t, afterStats.Overall.TotalHighScore-beforeStats.Overall.TotalHighScore, got.Statistics.Overall.TotalHighScore.Delta)
		assert.Equal(t, afterStats.Overall.Achievements.AJ, got.Statistics.Overall.RecordStatistics.AJ.After)
		assert.Equal(t, afterStats.Overall.Achievements.FC, got.Statistics.Overall.RecordStatistics.FC.After)
		assert.Equal(t, afterStats.Overall.Achievements.CLR, got.Statistics.Overall.RecordStatistics.CLR.After)
		assert.Equal(t, afterStats.Overall.Achievements.FCH, got.Statistics.Overall.RecordStatistics.FCH.After)
		assert.Equal(t, afterStats.Overall.Achievements.MAX, got.Statistics.Overall.RecordStatistics.MAX.After)
		assert.Equal(t, afterStats.Overall.Achievements.SSSPlus, got.Statistics.Overall.RecordStatistics.SSSPlus.After)
		for _, groupName := range service.PlayerRecordStatisticsGroupNames() {
			assert.Equal(t, afterStats.ByDifficulty[groupName].TotalHighScore, got.Statistics.ByDifficulty[groupName].TotalHighScore.After, "group=%s", groupName)
			assert.Equal(t, afterStats.ByDifficulty[groupName].Achievements.AJ, got.Statistics.ByDifficulty[groupName].RecordStatistics.AJ.After, "group=%s", groupName)
			assert.Equal(t, afterStats.ByDifficulty[groupName].Achievements.FC, got.Statistics.ByDifficulty[groupName].RecordStatistics.FC.After, "group=%s", groupName)
			assert.Equal(t, afterStats.ByDifficulty[groupName].Achievements.FCH, got.Statistics.ByDifficulty[groupName].RecordStatistics.FCH.After, "group=%s", groupName)
		}

		// OVER POWER が DB再取得の結果と一致すること
		opStats, err := playerDataRepo.GetOverpowerTargetStatsWithExecutor(ctx, db, domainrepo.OverpowerTargetFilter{
			ExcludeWorldsend: true,
			ExcludeDeleted:   true,
			PlayerID:         &playerID,
		})
		require.NoError(t, err)
		lockedSongs, err := lockedRepo.ListByPlayerID(ctx, db, playerID)
		require.NoError(t, err)
		lockedSet := service.NewPlayerLockedSongSet(lockedSongs)
		opRecords := make([]service.OverpowerRecord, 0, len(dbRecords))
		for _, rec := range dbRecords {
			isUltima := rec.ChartDifficulty != nil && rec.ChartDifficulty.Name == info.DifficultyNameUltima
			if lockedSet.IsLocked(rec.Song.ID, isUltima) {
				continue
			}
			opRecords = append(opRecords, service.OverpowerRecord{
				SongID:      rec.Song.ID,
				Score:       uint32(rec.Score),
				ChartConst:  rec.Chart.Const.Float64(),
				ComboLampID: rec.ComboLampID,
			})
		}
		wantOPValue, wantOPPercent := service.CalcOverpowerSummary(opRecords, opStats.MaxOverpowerTotal)
		require.NotNil(t, got.Profile.OverpowerValue)
		require.NotNil(t, got.Profile.OverpowerPercent)
		assert.InDelta(t, wantOPValue, *got.Profile.OverpowerValue, 0.0001)
		assert.InDelta(t, wantOPPercent, *got.Profile.OverpowerPercent, 0.0001)

		// レーティング三値が DB再取得の結果と一致すること
		var bestRecords, newRecords []service.RatingSlotRecord
		for _, rec := range dbRecords {
			rs := service.RatingSlotRecord{ChartID: rec.ChartID, Score: uint32(rec.Score), ChartConst: rec.Chart.Const.Float64()}
			switch rec.Slot.Name {
			case "best":
				bestRecords = append(bestRecords, rs)
			case "new":
				newRecords = append(newRecords, rs)
			}
		}
		wantRating := service.AggregateOfficialRating(bestRecords, newRecords)
		savedPlayer, err := playerRepo.FindByID(ctx, db, playerID)
		require.NoError(t, err)
		require.NotNil(t, got.Profile.Rating)
		require.NotNil(t, savedPlayer.CalculatedRating)
		require.NotNil(t, savedPlayer.BestAverageRating)
		require.NotNil(t, savedPlayer.NewAverageRating)
		assert.InDelta(t, wantRating.PlayerRating, *got.Profile.Rating, 0.0001)
		assert.InDelta(t, wantRating.PlayerRating, *savedPlayer.CalculatedRating, 0.0001)
		assert.InDelta(t, wantRating.BestAverage, *savedPlayer.BestAverageRating, 0.0001)
		assert.InDelta(t, wantRating.NewAverage, *savedPlayer.NewAverageRating, 0.0001)

		return afterStats
	}

	// When 1: 初回登録（通常譜面3件 + 削除済み楽曲1件 + WE1件）
	playLogEntry := usecase.PlayerDataPlayLogEntry{
		Title: "Song One", Diff: "master", Jacket: new("song1.jpg"),
		Score: new(1007500), ClearLamp: new("clear"), ComboLv: new(2), FullChain: new(1),
		IsNew: new(false), PlayedAt: "2026/11/01 18:00",
	}
	firstUpdatedAt := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	firstPayload := &usecase.PlayerDataPayload{
		Name:         "テストプレイヤー",
		Level:        50,
		Rating:       new(16.0),
		Overpower:    usecase.PlayerDataOverpowerPayload{Value: new(100.0), Percentage: new(1.0)},
		UpdatedAt:    firstUpdatedAt.Format(time.RFC3339),
		ScoreHistory: []usecase.PlayerDataPlayLogEntry{playLogEntry},
		Scores: usecase.PlayerDataScorePayload{
			Standard: []usecase.PlayerDataScoreEntry{
				{Idx: "1001", Diff: "MAS", Score: 1007500, ClearLamp: new("clear"), ComboLv: new(2), FullChain: new(1), Slot: new("best"), Order: new(1)},
				{Idx: "1002", Diff: "MAS", Score: 1005000, ClearLamp: new("hard"), ComboLv: new(1), FullChain: new(1), Slot: new("new"), Order: new(1)},
				{Idx: "1003", Diff: "MAS", Score: 1009000, ClearLamp: new("brave"), ComboLv: new(3), FullChain: new(3), Slot: new("best_candidate"), Order: new(1)},
				{Idx: "1004", Diff: "MAS", Score: 1010000, ClearLamp: new("absolute"), ComboLv: new(3), FullChain: new(2), Slot: new("best"), Order: new(2)},
			},
			Worldsend: []usecase.PlayerDataScoreEntry{
				{Idx: "2001", Score: 1008000, ClearLamp: new("clear"), ComboLv: new(2), FullChain: new(1)},
			},
		},
	}

	emptyStats, err := service.CalculatePlayerRecordStatistics(nil, nil)
	require.NoError(t, err)

	countingRecordRepo.findByPlayerIDCalls = 0
	firstResult, err := uc.Register(ctx, user, firstPayload, "hash-first")
	require.NoError(t, err)
	assert.Equal(t, 1, countingRecordRepo.findByPlayerIDCalls, "初回登録で通常譜面の全件取得は1回であること")
	afterFirstStats := verifyMatchesDB(t, firstResult.PlayerID, emptyStats, firstResult)

	// Given 2: Song 2 を未解禁曲に設定し、2回目の登録（更新・枠変更・入力外枠解除・新規ULTIMA・削除済み更新）を行う
	_, err = db.ExecContext(ctx, `INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES (?, 2, 0)`, firstResult.PlayerID)
	require.NoError(t, err)

	user, err = userRepo.FindByID(ctx, db, 101)
	require.NoError(t, err)

	secondUpdatedAt := firstUpdatedAt.Add(time.Hour)
	secondPayload := &usecase.PlayerDataPayload{
		Name:         "テストプレイヤー",
		Level:        51,
		Possession:   "kiwami",
		Rating:       new(16.2),
		Overpower:    usecase.PlayerDataOverpowerPayload{Value: new(120.0), Percentage: new(1.2)},
		UpdatedAt:    secondUpdatedAt.Format(time.RFC3339),
		ScoreHistory: []usecase.PlayerDataPlayLogEntry{playLogEntry},
		Scores: usecase.PlayerDataScorePayload{
			Standard: []usecase.PlayerDataScoreEntry{
				// 1001: スコア・ランプ・枠を更新（best -> best_candidate）
				{Idx: "1001", Diff: "MAS", Score: 1010000, ClearLamp: new("absolute"), ComboLv: new(3), FullChain: new(4), Slot: new("best_candidate"), Order: new(1)},
				// 1002: 入力外にして枠解除（new -> none）を発生させる
				// 1003 MAS: 成績不変・枠のみ変更（best_candidate -> best）
				{Idx: "1003", Diff: "MAS", Score: 1009000, ClearLamp: new("brave"), ComboLv: new(3), FullChain: new(3), Slot: new("best"), Order: new(1)},
				// 1003 ULT: 新規追加（new 枠）
				{Idx: "1003", Diff: "ULT", Score: 1009500, ClearLamp: new("catastrophy"), ComboLv: new(3), FullChain: new(2), Slot: new("new"), Order: new(1)},
				// 1004: 削除済み楽曲の枠解除と更新
				{Idx: "1004", Diff: "MAS", Score: 1009999, ClearLamp: new("absolute"), ComboLv: new(3), FullChain: new(2), Slot: new("none")},
			},
			Worldsend: []usecase.PlayerDataScoreEntry{
				{Idx: "2001", Score: 1009500, ClearLamp: new("hard"), ComboLv: new(3), FullChain: new(2)},
			},
		},
	}

	countingRecordRepo.findByPlayerIDCalls = 0
	secondResult, err := uc.Register(ctx, user, secondPayload, "hash-second")
	require.NoError(t, err)
	assert.Equal(t, "kiwami", secondResult.Profile.Possession)
	savedPlayer, err := playerRepo.FindByID(ctx, db, secondResult.PlayerID)
	require.NoError(t, err)
	assert.Equal(t, 6, savedPlayer.PossessionID)
	assert.Equal(t, 1, countingRecordRepo.findByPlayerIDCalls, "2回目登録で通常譜面の全件取得は1回であること")
	verifyMatchesDB(t, secondResult.PlayerID, afterFirstStats, secondResult)

	// When 3: 秒未満の端数が付いた更新日時で登録し、同じデータを再送する
	thirdPayload := *secondPayload
	thirdPayload.UpdatedAt = secondUpdatedAt.Add(time.Hour + 700*time.Millisecond).Format(time.RFC3339Nano)
	_, err = uc.Register(ctx, user, &thirdPayload, "hash-third")
	require.NoError(t, err)
	_, err = uc.Register(ctx, user, &thirdPayload, "hash-third")

	// Then 3: 保存時の丸めで古いデータと誤判定されず、再送も成功する
	require.NoError(t, err)
}
