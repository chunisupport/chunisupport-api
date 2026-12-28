package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// songUsecaseImpl は SongUsecase の実装です。
type songUsecaseImpl struct {
	songRepo        repository.SongRepository
	masterCache     repository.SongMasterProvider
	tm              TransactionManager
	defaultExecutor repository.Executor
	favoriteRepo    repository.PlayerFavoriteSongRepository
	lockedRepo      repository.SongLockedRegistrationRepository
	songCatalog     repository.SongCatalogProvider
}

// NewSongUsecase は新しい SongUsecase を生成します。
func NewSongUsecase(
	songRepo repository.SongRepository,
	masterCache repository.SongMasterProvider,
	tm TransactionManager,
	defaultExecutor repository.Executor,
) SongUsecase {
	return &songUsecaseImpl{
		songRepo:        songRepo,
		masterCache:     masterCache,
		tm:              tm,
		defaultExecutor: defaultExecutor,
	}
}

// NewSongUsecaseWithCascadeDelete はお気に入り・未解禁設定の楽曲削除カスケード連携付きで SongUsecase を生成します。
// songCatalog は updated-at の参照元で、保存成功後に同期的に再構築します。
func NewSongUsecaseWithCascadeDelete(
	songRepo repository.SongRepository,
	masterCache repository.SongMasterProvider,
	tm TransactionManager,
	defaultExecutor repository.Executor,
	favoriteRepo repository.PlayerFavoriteSongRepository,
	lockedRepo repository.SongLockedRegistrationRepository,
	songCatalog repository.SongCatalogProvider,
) SongUsecase {
	return &songUsecaseImpl{
		songRepo:        songRepo,
		masterCache:     masterCache,
		tm:              tm,
		defaultExecutor: defaultExecutor,
		favoriteRepo:    favoriteRepo,
		lockedRepo:      lockedRepo,
		songCatalog:     songCatalog,
	}
}

// GetAllSongsExcludingWorldsend はWORLD'S END以外の全楽曲を取得します。
// includeDeleted が true かつ requesterAccountTypeID が EDITOR 権限を満たさない場合、削除済み楽曲は除外されます。
func (s *songUsecaseImpl) GetAllSongsExcludingWorldsend(ctx context.Context, includeDeleted bool, requesterAccountTypeID *int) ([]*entity.Song, error) {
	if includeDeleted {
		if requesterAccountTypeID == nil || !info.HasRole(*requesterAccountTypeID, info.AccountTypeEditor) {
			includeDeleted = false
		}
	}

	if !includeDeleted && s.songCatalog != nil {
		catalog, err := s.songCatalog.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		return catalog.Songs(false), nil
	}

	return s.songRepo.FindAllExcludingWorldsend(ctx, s.defaultExecutor, includeDeleted)
}

// GetSongCatalog は公開一覧の変換結果を同じ世代の間で再利用するために公開します。
func (s *songUsecaseImpl) GetSongCatalog(ctx context.Context) (*songcatalog.Catalog, error) {
	if s.songCatalog == nil {
		return nil, nil
	}
	return s.songCatalog.Snapshot(ctx)
}

// GetSongByDisplayID は指定されたDisplayIDの楽曲を取得します。
// requesterAccountTypeIDがnilまたはEDITOR権限を満たさない場合、削除済み楽曲はErrSongNotFoundを返します。
func (s *songUsecaseImpl) GetSongByDisplayID(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.Song, error) {
	song, err := s.songRepo.FindByDisplayID(ctx, s.defaultExecutor, displayID)
	if err != nil {
		return nil, err
	}

	// 削除済み楽曲の存在を隠すため、権限がなければ未検出として扱います。
	if !song.IsActive() {
		if requesterAccountTypeID == nil || !info.HasRole(*requesterAccountTypeID, info.AccountTypeEditor) {
			return nil, repository.ErrSongNotFound
		}
	}

	return song, nil
}

// GetSongsUpdatedAt は公開中の楽曲カタログに対応する更新時刻と変更世代を返します。
// 通常はメモリ上の値を返し、DBへ問い合わせません。
// 楽曲データと同じ世代の値を返すため、DB上の最新値より古い場合がありますが、データより先に進むことはありません。
func (s *songUsecaseImpl) GetSongsUpdatedAt(ctx context.Context) (*SongsUpdatedAtOutput, error) {
	// 楽曲カタログを持たない構成（静的データ出力など）は updated-at を提供しないため、誤用を明示的なエラーにします。
	if s.songCatalog == nil {
		return nil, errors.Join(ErrInternalError, errors.New("song catalog is not configured"))
	}
	catalog, err := s.songCatalog.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return &SongsUpdatedAtOutput{
		UpdatedAt: catalog.UpdatedAt(),
		Revision:  catalog.Revision(),
	}, nil
}

// DeleteSong は指定されたDisplayIDの楽曲を論理削除します。
func (s *songUsecaseImpl) DeleteSong(ctx context.Context, displayID string) error {
	var err error
	for range info.SongDeletionMaxAttempts {
		err = s.tm.Transactional(ctx, func(tx repository.Executor) error {
			return s.deleteSong(ctx, tx, displayID)
		})
		if !errors.Is(err, repository.ErrSongDeletionPlayersChanged) {
			break
		}
	}
	if err != nil {
		return err
	}
	s.afterSongDataSaved(ctx)
	return nil
}

func (s *songUsecaseImpl) deleteSong(ctx context.Context, tx repository.Executor, displayID string) error {
	var playerIDs []int
	if s.lockedRepo != nil {
		var err error
		playerIDs, err = s.lockedRepo.LockPlayersForSongDeletion(ctx, tx, displayID)
		if err != nil {
			return err
		}
	}
	song, err := s.songRepo.FindByDisplayIDForChange(ctx, tx, displayID)
	if err != nil {
		return err
	}
	song.Delete()
	if err := s.songRepo.Save(ctx, tx, song); err != nil {
		return err
	}
	if s.favoriteRepo != nil {
		if err := s.favoriteRepo.DeleteBySongID(ctx, tx, song.ID); err != nil {
			return err
		}
	}
	if s.lockedRepo != nil {
		return s.lockedRepo.DeleteBySongID(ctx, tx, song.ID, playerIDs)
	}
	return nil
}

// DeleteUltimaChart は楽曲と譜面をロックし、対象譜面だけを削除します。
func (s *songUsecaseImpl) DeleteUltimaChart(ctx context.Context, displayID string) error {
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		song, err := s.songRepo.FindByDisplayIDForChange(ctx, tx, displayID)
		if err != nil {
			return err
		}
		if !song.IsActive() {
			return repository.ErrSongNotFound
		}
		for _, chart := range song.Charts {
			if chart.DifficultyID == entity.DifficultyIDUltima {
				return s.songRepo.DeleteUltimaChart(ctx, tx, chart.ID)
			}
		}
		return entity.ErrChartNotFound
	}); err != nil {
		return err
	}
	s.afterSongDataSaved(ctx)
	return nil
}

// RestoreSong は指定されたDisplayIDの楽曲を復活させます。
func (s *songUsecaseImpl) RestoreSong(ctx context.Context, displayID string) error {
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		song, err := s.songRepo.FindByDisplayIDForChange(ctx, tx, displayID)
		if err != nil {
			return err
		}

		song.Restore()
		return s.songRepo.Save(ctx, tx, song)
	}); err != nil {
		return err
	}
	s.afterSongDataSaved(ctx)
	return nil
}

// UpdateSongs は楽曲および譜面情報を一括更新します。
func (s *songUsecaseImpl) UpdateSongs(ctx context.Context, requests []*UpdateSongInput) error {
	if len(requests) == 0 {
		return nil
	}

	masters := s.masterCache.SongMasters()
	if masters == nil {
		return fmt.Errorf("master cache is not initialized")
	}

	updates, err := s.convertRequestsToUpdates(requests, masters)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSongInput, err)
	}

	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		if !slices.ContainsFunc(updates, func(update *repository.SongUpdate) bool {
			return update.NewChart != nil
		}) {
			return s.songRepo.UpdateSongs(ctx, tx, updates)
		}
		lockedSongs, err := s.applyNewCharts(ctx, tx, updates)
		if err != nil {
			return err
		}
		return s.songRepo.UpdateLockedSongs(ctx, tx, lockedSongs, updates)
	}); err != nil {
		// リクエスト内の display_id 重複は入力ミスなので 400 として扱えるよう包みます。
		if errors.Is(err, repository.ErrDuplicateDisplayID) {
			return fmt.Errorf("%w: %w", ErrInvalidSongInput, err)
		}
		return err
	}
	s.afterSongDataSaved(ctx)
	return nil
}

// applyNewCharts は追加を含む一括編集で、曲をまとめてロックしてから集約に譜面を追加します。
// ロック取得した楽曲は、更新時に同じクエリを再実行しないよう呼び出し側へ返します。
func (s *songUsecaseImpl) applyNewCharts(ctx context.Context, tx repository.Executor, updates []*repository.SongUpdate) ([]*entity.Song, error) {
	// 一括更新と同じ対象を同じ順番でロックし、同時に追加・編集してもロック順を逆転させません。
	displayIDs := make([]string, 0, len(updates))
	seen := make(map[string]bool, len(updates))
	for _, update := range updates {
		id := update.Song.DisplayID
		if seen[id] {
			return nil, repository.ErrDuplicateDisplayID
		}
		seen[id] = true
		displayIDs = append(displayIDs, id)
	}

	songs, err := s.songRepo.FindByDisplayIDsForChange(ctx, tx, displayIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*entity.Song, len(songs))
	for _, song := range songs {
		byID[song.DisplayID] = song
	}
	for _, update := range updates {
		song := byID[update.Song.DisplayID]
		if song == nil {
			return nil, fmt.Errorf("%w: song with display_id '%s' not found", repository.ErrSongNotFound, update.Song.DisplayID)
		}
		if update.NewChart != nil {
			if err := song.AddUltimaChart(update.NewChart); err != nil {
				if errors.Is(err, entity.ErrSongInactive) {
					return nil, repository.ErrSongNotFound
				}
				return nil, err
			}
		}
	}
	return songs, nil
}

// UpdateChartConstant は公式IDと難易度の先頭3文字を使って既存譜面の定数を更新します。
func (s *songUsecaseImpl) UpdateChartConstant(ctx context.Context, input UpdateChartConstantInput) (*entity.Song, error) {
	masters := s.masterCache.SongMasters()
	if masters == nil {
		return nil, fmt.Errorf("master cache is not initialized")
	}

	difficultyPrefix := strings.ToUpper(input.Difficulty)
	if len(difficultyPrefix) != 3 {
		return nil, fmt.Errorf("%w: difficulty=%s", ErrInvalidDifficulty, input.Difficulty)
	}

	difficultyID := 0
	for name, difficulty := range masters.Difficulties {
		if strings.HasPrefix(name, difficultyPrefix) {
			if difficultyID != 0 {
				return nil, fmt.Errorf("%w: ambiguous difficulty=%s", ErrInvalidDifficulty, input.Difficulty)
			}
			difficultyID = difficulty.ID
		}
	}
	if difficultyID == 0 {
		return nil, fmt.Errorf("%w: difficulty=%s", ErrInvalidDifficulty, input.Difficulty)
	}

	constant, err := chartconstant.NewChartConstant(input.Const)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSongInput, err)
	}

	var updatedSong *entity.Song
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		song, err := s.songRepo.FindByOfficialIdxForChange(ctx, tx, input.OfficialIdx)
		if err != nil {
			return err
		}
		if err := song.ChangeChartConstant(difficultyID, constant, input.IsConstUnknown); err != nil {
			if errors.Is(err, entity.ErrChartNotFound) {
				return fmt.Errorf("%w: difficulty=%s", ErrChartNotFound, difficultyPrefix)
			}
			return err
		}
		if err := s.songRepo.Save(ctx, tx, song); err != nil {
			return err
		}
		updatedSong = song
		return nil
	}); err != nil {
		return nil, err
	}

	s.afterSongDataSaved(ctx)
	return updatedSong, nil
}

// CalcSongMaxOP は楽曲の最大譜面定数から理論値の最大OPを計算します。
// MaxChartConst はドメインサービスにより譜面集約で設定済みです。
func (s *songUsecaseImpl) CalcSongMaxOP(song *entity.Song) float64 {
	if song == nil {
		return 0
	}

	return service.CalcSongMaxOP(song.MaxChartConst)
}

// convertRequestsToUpdates はユースケース入力からリポジトリの更新情報リストに変換します。
// IDフィールドは既存データの参照に使用されないため、0のままです。
func (s *songUsecaseImpl) convertRequestsToUpdates(requests []*UpdateSongInput, masters *domainmasterdata.SongMasters) ([]*repository.SongUpdate, error) {
	result := make([]*repository.SongUpdate, 0, len(requests))

	for _, req := range requests {
		var genreID *int
		if req.Genre != nil {
			if item, ok := masters.Genres[*req.Genre]; ok {
				genreID = &item.ID
			} else {
				return nil, fmt.Errorf("invalid genre: %s (song: %s)", *req.Genre, req.DisplayID)
			}
		}

		song := entity.NewSong()
		song.DisplayID = req.DisplayID
		song.Title = req.Title
		song.WikiPageTitle = req.WikiPageTitle
		song.Reading = req.Reading
		song.Artist = req.Artist
		song.GenreID = genreID
		song.BPM = req.BPM
		song.ReleasedAt = req.ReleasedAt
		song.Jacket = req.Jacket

		var newChart *entity.Chart
		charts := make([]*entity.Chart, 0, len(req.Charts))
		for diffName, chartReq := range req.Charts {
			diffKey := strings.ToUpper(diffName)
			item, ok := masters.Difficulties[diffKey]
			if !ok {
				return nil, fmt.Errorf("invalid difficulty: %s (song: %s)", diffName, req.DisplayID)
			}
			difficultyID := item.ID

			cc, err := chartconstant.NewChartConstant(chartReq.Const)
			if err != nil {
				return nil, fmt.Errorf("invalid chart constant (song: %s, difficulty: %s): %w", req.DisplayID, diffName, err)
			}

			var notesVO *notes.Notes
			if chartReq.Notes != nil {
				n, err := notes.NewNotes(*chartReq.Notes)
				if err != nil {
					return nil, fmt.Errorf("invalid notes (song: %s, difficulty: %s): %w", req.DisplayID, diffName, err)
				}
				notesVO = &n
			}

			chart := &entity.Chart{
				DifficultyID:   difficultyID,
				Const:          cc,
				IsConstUnknown: chartReq.IsConstUnknown,
				Notes:          notesVO,
				NotesDesigner:  chartReq.NotesDesigner,
			}
			if req.CreateUltima && difficultyID == entity.DifficultyIDUltima {
				if newChart != nil {
					return nil, fmt.Errorf("create_ultima requires exactly one ULTIMA chart (song: %s)", req.DisplayID)
				}
				newChart = chart
			} else {
				charts = append(charts, chart)
			}
		}

		if req.CreateUltima && newChart == nil {
			return nil, fmt.Errorf("create_ultima requires exactly one ULTIMA chart (song: %s)", req.DisplayID)
		}
		song.Charts = charts
		result = append(result, &repository.SongUpdate{
			Song:                song,
			UpdateWikiPageTitle: req.UpdateWikiPageTitle,
			UnlockRequired:      req.UnlockRequired,
			IsNew:               req.IsNew,
			NewChart:            newChart,
		})
	}

	return result, nil
}

// CreateSong は新規楽曲を追加します。
// display_id はサーバー側で生成します。
func (s *songUsecaseImpl) CreateSong(ctx context.Context, input *CreateSongInput) (*entity.Song, error) {
	if input == nil {
		return nil, fmt.Errorf("%w: input is nil", ErrInvalidDifficulty)
	}

	song := entity.NewSong()
	if err := song.SetOfficialIdx(input.OfficialIdx); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSongInput, err)
	}

	masters := s.masterCache.SongMasters()
	if masters == nil {
		return nil, fmt.Errorf("master cache is not initialized")
	}

	genreItem, ok := masters.Genres[input.Genre]
	if !ok {
		return nil, fmt.Errorf("%w: genre=%s", ErrInvalidSongInput, input.Genre)
	}
	genreID := genreItem.ID

	seen := make(map[string]struct{}, len(input.Charts))
	charts := make([]*entity.Chart, 0, len(input.Charts))
	for _, chartInput := range input.Charts {
		if chartInput == nil {
			return nil, fmt.Errorf("%w: charts contains nil element", ErrInvalidSongInput)
		}
		diffKey := strings.ToUpper(chartInput.Difficulty)
		if _, dup := seen[diffKey]; dup {
			return nil, fmt.Errorf("%w: duplicate difficulty=%s", ErrInvalidSongInput, chartInput.Difficulty)
		}
		seen[diffKey] = struct{}{}
		item, ok := masters.Difficulties[diffKey]
		if !ok {
			return nil, fmt.Errorf("%w: difficulty=%s", ErrInvalidDifficulty, chartInput.Difficulty)
		}

		cc, err := chartconstant.NewChartConstant(chartInput.Const)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid chart constant (difficulty: %s): %w", ErrInvalidSongInput, chartInput.Difficulty, err)
		}

		var notesVO *notes.Notes
		if chartInput.Notes != nil {
			n, err := notes.NewNotes(*chartInput.Notes)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid notes (difficulty: %s): %w", ErrInvalidSongInput, chartInput.Difficulty, err)
			}
			notesVO = &n
		}

		charts = append(charts, &entity.Chart{
			DifficultyID:   item.ID,
			Const:          cc,
			IsConstUnknown: chartInput.IsConstUnknown,
			Notes:          notesVO,
			NotesDesigner:  chartInput.NotesDesigner,
		})
	}

	displayID, err := displayid.Generate()
	if err != nil {
		return nil, err
	}

	song.DisplayID = displayID.String()
	song.Title = input.Title
	song.WikiPageTitle = input.WikiPageTitle
	song.Reading = input.Reading
	song.Artist = input.Artist
	song.GenreID = &genreID
	song.BPM = input.BPM
	song.ReleasedAt = input.ReleasedAt
	song.Jacket = input.Jacket
	song.IsNew = input.IsNew
	song.UnlockRequired = input.UnlockRequired
	song.Charts = charts

	var created *entity.Song
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		result, err := s.songRepo.Create(ctx, tx, song)
		if err != nil {
			return err
		}
		created = result
		return nil
	}); err != nil {
		return nil, err
	}

	s.afterSongDataSaved(ctx)
	return created, nil
}

// afterSongDataSaved は楽曲データのコミット後に、楽曲データから作るプロセス内キャッシュを更新します。
func (s *songUsecaseImpl) afterSongDataSaved(ctx context.Context) {
	refreshSongCatalog(ctx, s.songCatalog)
}
