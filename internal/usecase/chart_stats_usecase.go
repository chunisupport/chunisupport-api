package usecase

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// ChartStatsUsecase は譜面統計の取得ユースケースを提供します。
type ChartStatsUsecase interface {
	// GetChartStatsByDisplayIDAndDifficulty は指定されたDisplayIDと難易度の譜面統計を取得します。
	// difficultyNameは大文字の難易度名（"BASIC", "ADVANCED", "EXPERT", "MASTER", "ULTIMA"）
	// または "WORLD'S END" である必要があります。
	// requesterAccountTypeIDがnilまたはEDITOR権限を満たさない場合、削除済み楽曲はErrSongNotFoundを返します。
	GetChartStatsByDisplayIDAndDifficulty(ctx context.Context, displayID, difficultyName string, requesterAccountTypeID *int) (*entity.SingleChartStats, error)

	// GetChartBestSlotStatsByDisplayIDAndDifficulty は指定譜面のベスト枠採用統計を取得します。
	GetChartBestSlotStatsByDisplayIDAndDifficulty(ctx context.Context, displayID, difficultyName string, requesterAccountTypeID *int) (*entity.SingleChartBestSlotStats, error)
}

// GetChartBestSlotStatsByDisplayIDAndDifficulty は通常譜面のレート帯別ベスト枠採用統計を返します。
func (u *chartStatsUsecaseImpl) GetChartBestSlotStatsByDisplayIDAndDifficulty(ctx context.Context, displayID, difficultyName string, requesterAccountTypeID *int) (*entity.SingleChartBestSlotStats, error) {
	if difficultyName == info.StatsDifficultyWorldsend {
		return nil, ErrInvalidDifficulty
	}

	song, err := u.songRepo.FindByDisplayID(ctx, u.executor, displayID)
	if err != nil {
		return nil, err
	}
	if !song.IsActive() && (requesterAccountTypeID == nil || !info.HasRole(*requesterAccountTypeID, info.AccountTypeEditor)) {
		return nil, repository.ErrSongNotFound
	}

	entry, err := u.findChartEntryByDifficulty(song, difficultyName)
	if err != nil {
		return nil, err
	}
	stats, err := u.statsRepo.FindChartBestSlotStatsByChartIDs(ctx, u.executor, []int{entry.id})
	if err != nil {
		return nil, err
	}

	ratingBands := u.masterProvider.RatingBands()
	bandOrder := make(map[int]int, len(ratingBands))
	for _, band := range ratingBands {
		bandOrder[band.ID] = band.SortOrder
	}
	slices.SortFunc(stats, func(a, b *entity.ChartBestSlotStatsByRatingBand) int {
		return cmp.Compare(bandOrder[a.RatingBandID], bandOrder[b.RatingBandID])
	})

	return &entity.SingleChartBestSlotStats{SongID: song.DisplayID, Difficulty: entry.key, Stats: stats}, nil
}

type chartStatsUsecaseImpl struct {
	songRepo           repository.SongRepository
	worldsendChartRepo repository.WorldsendChartRepository
	statsRepo          repository.ChartStatsRepository
	masterCache        repository.SongMasterProvider
	masterProvider     repository.ChartStatsMasterProvider
	executor           repository.Executor
}

// NewChartStatsUsecase は ChartStatsUsecase の実装を生成します。
func NewChartStatsUsecase(
	songRepo repository.SongRepository,
	worldsendChartRepo repository.WorldsendChartRepository,
	statsRepo repository.ChartStatsRepository,
	masterCache repository.SongMasterProvider,
	masterProvider repository.ChartStatsMasterProvider,
	executor repository.Executor,
) ChartStatsUsecase {
	return &chartStatsUsecaseImpl{
		songRepo:           songRepo,
		worldsendChartRepo: worldsendChartRepo,
		statsRepo:          statsRepo,
		masterCache:        masterCache,
		masterProvider:     masterProvider,
		executor:           executor,
	}
}

type chartEntry struct {
	id  int
	key string
}

// GetChartStatsByDisplayIDAndDifficulty は指定されたDisplayIDと難易度の譜面統計を取得します。
// requesterAccountTypeIDがnilまたはEDITOR権限を満たさない場合、削除済み楽曲はErrSongNotFoundを返します。
func (u *chartStatsUsecaseImpl) GetChartStatsByDisplayIDAndDifficulty(ctx context.Context, displayID, difficultyName string, requesterAccountTypeID *int) (*entity.SingleChartStats, error) {
	// WORLD'S ENDはsongRepo.FindByDisplayIDで取得できないため、専用フローで処理する。
	if difficultyName == info.StatsDifficultyWorldsend {
		return u.getWorldsendSingleChartStats(ctx, displayID, requesterAccountTypeID)
	}

	song, err := u.songRepo.FindByDisplayID(ctx, u.executor, displayID)
	if err != nil {
		return nil, err
	}

	if !song.IsActive() {
		if requesterAccountTypeID == nil || !info.HasRole(*requesterAccountTypeID, info.AccountTypeEditor) {
			return nil, repository.ErrSongNotFound
		}
	}

	ratingBands := u.masterProvider.RatingBands()

	entry, err := u.findChartEntryByDifficulty(song, difficultyName)
	if err != nil {
		return nil, err
	}

	statsRows, err := u.statsRepo.FindChartStatsByChartIDs(ctx, u.executor, []int{entry.id})
	if err != nil {
		return nil, err
	}

	bandOrder := make(map[int]int, len(ratingBands))
	for _, band := range ratingBands {
		bandOrder[band.ID] = band.SortOrder
	}

	slices.SortFunc(statsRows, func(a, b *entity.ChartStatsByRatingBand) int {
		return cmp.Compare(bandOrder[a.RatingBandID], bandOrder[b.RatingBandID])
	})

	return &entity.SingleChartStats{SongID: song.DisplayID, Difficulty: entry.key, Stats: statsRows}, nil
}

// getWorldsendSingleChartStats はWORLD'S END譜面の統計をworldsendChartRepo経由で取得します。
// songRepo.FindByDisplayIDがWORLD'S END楽曲を除外するため、専用メソッドで処理します。
func (u *chartStatsUsecaseImpl) getWorldsendSingleChartStats(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.SingleChartStats, error) {
	worldsend, err := u.worldsendChartRepo.FindByDisplayID(ctx, u.executor, displayID)
	if err != nil {
		return nil, err
	}

	// 削除済み楽曲の存在を隠すため、権限がなければ未検出として扱います。
	if !worldsend.Song.IsActive() {
		if requesterAccountTypeID == nil || !info.HasRole(*requesterAccountTypeID, info.AccountTypeEditor) {
			return nil, repository.ErrSongNotFound
		}
	}

	ratingBands := u.masterProvider.RatingBands()

	statsRows, err := u.statsRepo.FindWorldsendChartStatsByChartIDs(ctx, u.executor, []int{worldsend.Chart.ID})
	if err != nil {
		return nil, err
	}

	bandOrder := make(map[int]int, len(ratingBands))
	for _, band := range ratingBands {
		bandOrder[band.ID] = band.SortOrder
	}

	slices.SortFunc(statsRows, func(a, b *entity.ChartStatsByRatingBand) int {
		return cmp.Compare(bandOrder[a.RatingBandID], bandOrder[b.RatingBandID])
	})

	return &entity.SingleChartStats{SongID: worldsend.Song.DisplayID, Difficulty: info.StatsDifficultyWorldsend, Stats: statsRows}, nil
}

// findChartEntryByDifficulty は通常難易度（WORLD'S END以外）の譜面エントリを検索します。
// WORLD'S ENDはGetChartStatsByDisplayIDAndDifficultyで事前に処理されるため、ここには到達しません。
func (u *chartStatsUsecaseImpl) findChartEntryByDifficulty(song *entity.Song, difficultyName string) (*chartEntry, error) {
	masters := u.masterCache.SongMasters()
	if masters == nil {
		return nil, fmt.Errorf("master cache is not initialized")
	}

	for _, chart := range song.Charts {
		name, ok := masters.DifficultyNamesByID[chart.DifficultyID]
		if ok && name == difficultyName {
			return &chartEntry{id: chart.ID, key: difficultyName}, nil
		}
	}

	validDifficulty := false
	for _, name := range masters.DifficultyNamesByID {
		if name == difficultyName {
			validDifficulty = true
			break
		}
	}
	if !validDifficulty {
		return nil, ErrInvalidDifficulty
	}

	return nil, ErrChartNotFound
}
