package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/levelstar"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

const worldsendChartKey = "WORLDSEND"

// UpdateWorldsendChartInput は WORLD'S END 譜面更新入力を表します。
type UpdateWorldsendChartInput struct {
	Attribute     *string
	LevelStar     *int
	Notes         *int
	NotesDesigner *string
}

// UpdateWorldsendSongInput は WORLD'S END 楽曲更新入力を表します。
// UpdateWikiPageTitle が false の場合、WikiPageTitle は無視して既存値を維持します。
// UnlockRequired が nil の場合も既存値を維持します。
type UpdateWorldsendSongInput struct {
	DisplayID           string
	Title               string
	WikiPageTitle       *string
	UpdateWikiPageTitle bool
	Reading             *string
	Artist              string
	Genre               *string
	BPM                 *int
	ReleasedAt          *time.Time
	Jacket              *string
	IsNew               bool
	UnlockRequired      *bool
	Charts              map[string]*UpdateWorldsendChartInput
}

// CreateWorldsendChartInput は WORLD'S END 譜面追加入力を表します。nil の場合は空行を挿入します。
type CreateWorldsendChartInput struct {
	Attribute     *string
	LevelStar     *int
	Notes         *int
	NotesDesigner *string
}

// CreateWorldsendSongInput は WORLD'S END 楽曲追加入力を表します。
type CreateWorldsendSongInput struct {
	OfficialIdx    string
	Title          string
	WikiPageTitle  *string
	Reading        *string
	Artist         string
	Genre          string
	BPM            *int
	ReleasedAt     *time.Time
	Jacket         *string
	IsNew          bool
	UnlockRequired bool
	Chart          *CreateWorldsendChartInput
}

// WorldsendUsecase は WORLD'S END 楽曲に関するユースケースを提供します。
type WorldsendUsecase interface {
	// GetAllWorldsendSongs は全 WORLD'S END 楽曲を取得します。
	// includeDeleted が true かつ requesterAccountTypeID が EDITOR 権限を満たさない場合、削除済み楽曲は除外されます。
	GetAllWorldsendSongs(ctx context.Context, includeDeleted bool, requesterAccountTypeID *int) ([]*entity.WorldsendSongWithChart, error)

	// GetWorldsendSongByDisplayID は指定された DisplayID の WORLD'S END 楽曲を取得します。
	// requesterAccountTypeIDがnilまたはEDITOR権限を満たさない場合、削除済み楽曲はErrSongNotFoundを返します。
	GetWorldsendSongByDisplayID(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.WorldsendSongWithChart, error)

	// DeleteWorldsendSong は指定された DisplayID の WORLD'S END 楽曲を論理削除します。
	DeleteWorldsendSong(ctx context.Context, displayID string) error

	// RestoreWorldsendSong は指定された DisplayID の WORLD'S END 楽曲を復活させます。
	RestoreWorldsendSong(ctx context.Context, displayID string) error

	// UpdateWorldsendSongs は WORLD'S END 楽曲および譜面情報を一括更新します。
	UpdateWorldsendSongs(ctx context.Context, requests []*UpdateWorldsendSongInput, masters *domainmasterdata.SongMasters) error

	// CreateWorldsendSong は新規 WORLD'S END 楽曲を追加します。
	// display_id はサーバー側で crypto/rand を使って生成します。
	// official_idx が重複する場合は repository.ErrDuplicateOfficialIdx を返します。
	// masters が nil の場合は内部エラーを返します。
	CreateWorldsendSong(ctx context.Context, input *CreateWorldsendSongInput, masters *domainmasterdata.SongMasters) (*entity.WorldsendSongWithChart, error)
}

// worldsendUsecase は WorldsendUsecase の実装です。
type worldsendUsecase struct {
	worldsendChartRepo repository.WorldsendChartRepository
	defaultExecutor    repository.Executor
	tm                 TransactionManager
	songCatalog        repository.SongCatalogProvider
}

// NewWorldsendUsecase は WorldsendUsecase の実装を生成します。
// songCatalog は保存成功後に同期的に再構築する共有キャッシュで、持たない場合は nil を渡します。
func NewWorldsendUsecase(worldsendChartRepo repository.WorldsendChartRepository, tm TransactionManager, defaultExecutor repository.Executor, songCatalog repository.SongCatalogProvider) WorldsendUsecase {
	return &worldsendUsecase{
		worldsendChartRepo: worldsendChartRepo,
		defaultExecutor:    defaultExecutor,
		tm:                 tm,
		songCatalog:        songCatalog,
	}
}

// GetAllWorldsendSongs は全 WORLD'S END 楽曲を取得します。
// includeDeleted が true かつ requesterAccountTypeID が EDITOR 権限を満たさない場合、削除済み楽曲は除外されます。
func (s *worldsendUsecase) GetAllWorldsendSongs(ctx context.Context, includeDeleted bool, requesterAccountTypeID *int) ([]*entity.WorldsendSongWithChart, error) {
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
		return catalog.WorldsendSongs(false), nil
	}

	songsWithCharts, err := s.worldsendChartRepo.FindAll(ctx, s.defaultExecutor, includeDeleted)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "failed to find all worldsend songs", "error", err)
		}
		return nil, err
	}

	return songsWithCharts, nil
}

// GetWorldsendSongByDisplayID は指定された DisplayID の WORLD'S END 楽曲を取得します。
// requesterAccountTypeIDがnilまたはEDITOR権限を満たさない場合、削除済み楽曲はErrSongNotFoundを返します。
func (s *worldsendUsecase) GetWorldsendSongByDisplayID(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.WorldsendSongWithChart, error) {
	songWithChart, err := s.worldsendChartRepo.FindByDisplayID(ctx, s.defaultExecutor, displayID)
	if err != nil {
		if errors.Is(err, repository.ErrSongNotFound) {
			return nil, repository.ErrSongNotFound
		}
		if !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "failed to find worldsend song by display_id", "display_id", displayID, "error", err)
		}
		return nil, err
	}

	// 削除済み楽曲の存在を隠すため、権限がなければ未検出として扱います。
	if !songWithChart.Song.IsActive() {
		if requesterAccountTypeID == nil || !info.HasRole(*requesterAccountTypeID, info.AccountTypeEditor) {
			return nil, repository.ErrSongNotFound
		}
	}

	return songWithChart, nil
}

// DeleteWorldsendSong は指定された DisplayID の WORLD'S END 楽曲を論理削除します。
func (s *worldsendUsecase) DeleteWorldsendSong(ctx context.Context, displayID string) error {
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		// SaveSong は読み取った全列を書き戻す。ロックせずに読むと同時編集が消える。
		songWithChart, err := s.worldsendChartRepo.FindByDisplayIDForChange(ctx, tx, displayID)
		if err != nil {
			return err
		}

		songWithChart.Song.Delete()
		return s.worldsendChartRepo.SaveSong(ctx, tx, songWithChart.Song)
	}); err != nil {
		return err
	}
	refreshSongCatalog(ctx, s.songCatalog)
	return nil
}

// RestoreWorldsendSong は指定された DisplayID の WORLD'S END 楽曲を復活させます。
func (s *worldsendUsecase) RestoreWorldsendSong(ctx context.Context, displayID string) error {
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		// SaveSong は読み取った全列を書き戻す。ロックせずに読むと同時編集が消える。
		songWithChart, err := s.worldsendChartRepo.FindByDisplayIDForChange(ctx, tx, displayID)
		if err != nil {
			return err
		}

		songWithChart.Song.Restore()
		return s.worldsendChartRepo.SaveSong(ctx, tx, songWithChart.Song)
	}); err != nil {
		return err
	}
	refreshSongCatalog(ctx, s.songCatalog)
	return nil
}

// UpdateWorldsendSongs は WORLD'S END 楽曲および譜面情報を一括更新します。

func (s *worldsendUsecase) UpdateWorldsendSongs(ctx context.Context, requests []*UpdateWorldsendSongInput, masters *domainmasterdata.SongMasters) error {
	if masters == nil {
		return fmt.Errorf("%w: masters is nil", ErrInternalError)
	}

	if len(requests) == 0 {
		return nil
	}

	updates, err := convertWorldsendRequestsToEntities(requests, masters)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidWorldsendInput, err)
	}

	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		return s.worldsendChartRepo.UpdateSongs(ctx, tx, updates)
	}); err != nil {
		if errors.Is(err, repository.ErrDuplicateDisplayID) {
			return fmt.Errorf("%w: %w", ErrInvalidWorldsendInput, err)
		}
		if !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "failed to update worldsend songs", "error", err)
		}
		return err
	}

	refreshSongCatalog(ctx, s.songCatalog)
	return nil
}

func convertWorldsendRequestsToEntities(requests []*UpdateWorldsendSongInput, masters *domainmasterdata.SongMasters) ([]*repository.WorldsendUpdate, error) {
	updates := make([]*repository.WorldsendUpdate, 0, len(requests))

	for idx, req := range requests {
		if req == nil {
			return nil, fmt.Errorf("requests[%d]: request is null", idx)
		}

		update, err := convertSingleRequestToUpdate(req, masters)
		if err != nil {
			return nil, fmt.Errorf("requests[%d].%w", idx, err)
		}
		updates = append(updates, update)
	}

	return updates, nil
}

func convertSingleRequestToUpdate(req *UpdateWorldsendSongInput, masters *domainmasterdata.SongMasters) (*repository.WorldsendUpdate, error) {
	chartReq, hasChartUpdate, err := validateAndGetWorldsendChartRequest(req.Charts)
	if err != nil {
		return nil, fmt.Errorf("charts: %w", err)
	}

	var genreID *int
	if req.Genre != nil {
		genreMaster, ok := masters.Genres[*req.Genre]
		if !ok {
			return nil, fmt.Errorf("invalid genre: %s", *req.Genre)
		}
		genreID = &genreMaster.ID
	}

	updatedSong := entity.NewSong()
	updatedSong.DisplayID = req.DisplayID
	updatedSong.Title = req.Title
	updatedSong.WikiPageTitle = req.WikiPageTitle
	updatedSong.Reading = req.Reading
	updatedSong.Artist = req.Artist
	updatedSong.GenreID = genreID
	updatedSong.BPM = req.BPM
	updatedSong.ReleasedAt = req.ReleasedAt
	updatedSong.Jacket = req.Jacket
	updatedSong.IsNew = req.IsNew
	updatedSong.IsWorldsend = true

	var updatedChart *entity.WorldsendChart
	if hasChartUpdate {
		var levelStarVO *levelstar.LevelStar
		if chartReq.LevelStar != nil {
			ls, err := levelstar.NewLevelStar(*chartReq.LevelStar)
			if err != nil {
				return nil, fmt.Errorf("charts.%s.level_star: %w", worldsendChartKey, err)
			}
			levelStarVO = &ls
		}

		var notesVO *notes.Notes
		if chartReq.Notes != nil {
			n, err := notes.NewNotes(*chartReq.Notes)
			if err != nil {
				return nil, fmt.Errorf("charts.%s.notes: %w", worldsendChartKey, err)
			}
			notesVO = &n
		}

		updatedChart = &entity.WorldsendChart{
			LevelStar:     levelStarVO,
			Attribute:     chartReq.Attribute,
			Notes:         notesVO,
			NotesDesigner: chartReq.NotesDesigner,
		}
	}

	return &repository.WorldsendUpdate{
		Song:                updatedSong,
		Chart:               updatedChart,
		UpdateWikiPageTitle: req.UpdateWikiPageTitle,
		UnlockRequired:      req.UnlockRequired,
	}, nil
}

func validateAndGetWorldsendChartRequest(charts map[string]*UpdateWorldsendChartInput) (*UpdateWorldsendChartInput, bool, error) {
	if len(charts) == 0 {
		return nil, false, nil
	}

	if len(charts) > 1 {
		keys := slices.Sorted(maps.Keys(charts))
		return nil, false, fmt.Errorf("only one chart key (%s) is allowed: got %v", worldsendChartKey, keys)
	}

	chart, ok := charts[worldsendChartKey]
	if !ok {
		var invalidKey string
		for k := range charts {
			invalidKey = k
		}
		return nil, false, fmt.Errorf("unsupported chart key: %s", invalidKey)
	}

	if chart == nil {
		return nil, false, fmt.Errorf("chart for %s is null", worldsendChartKey)
	}

	return chart, true, nil
}

// CreateWorldsendSong は新規 WORLD'S END 楽曲を追加します。
func (s *worldsendUsecase) CreateWorldsendSong(ctx context.Context, input *CreateWorldsendSongInput, masters *domainmasterdata.SongMasters) (*entity.WorldsendSongWithChart, error) {
	if masters == nil {
		return nil, fmt.Errorf("%w: masters is nil", ErrInternalError)
	}

	genreItem, ok := masters.Genres[input.Genre]
	if !ok {
		return nil, fmt.Errorf("%w: invalid genre=%s", ErrInvalidWorldsendInput, input.Genre)
	}
	genreID := genreItem.ID

	displayID, err := displayid.Generate()
	if err != nil {
		return nil, err
	}

	song := entity.NewSong()
	if err := song.SetOfficialIdx(input.OfficialIdx); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSongInput, err)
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
	song.IsWorldsend = true

	var chart *entity.WorldsendChart
	if input.Chart != nil {
		var levelStarVO *levelstar.LevelStar
		if input.Chart.LevelStar != nil {
			ls, err := levelstar.NewLevelStar(*input.Chart.LevelStar)
			if err != nil {
				return nil, fmt.Errorf("%w: level_star: %w", ErrInvalidWorldsendInput, err)
			}
			levelStarVO = &ls
		}

		var notesVO *notes.Notes
		if input.Chart.Notes != nil {
			n, err := notes.NewNotes(*input.Chart.Notes)
			if err != nil {
				return nil, fmt.Errorf("%w: notes: %w", ErrInvalidWorldsendInput, err)
			}
			notesVO = &n
		}

		chart = &entity.WorldsendChart{
			LevelStar:     levelStarVO,
			Attribute:     input.Chart.Attribute,
			Notes:         notesVO,
			NotesDesigner: input.Chart.NotesDesigner,
		}
	}

	var created *entity.WorldsendSongWithChart
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		result, err := s.worldsendChartRepo.CreateSong(ctx, tx, song, chart)
		if err != nil {
			return err
		}
		created = result
		return nil
	}); err != nil {
		return nil, err
	}

	refreshSongCatalog(ctx, s.songCatalog)
	return created, nil
}
