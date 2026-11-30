package repository

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/jmoiron/sqlx"
)

var _ domainrepo.BestSlotRankingQueryService = (*BestSlotRankingQueryService)(nil)

// BestSlotRankingQueryService は統計行と通常譜面マスターを一括結合します。
// 譜面マスターはページ送りのたびに読み直さないよう、プロセス内の楽曲カタログから引きます。
type BestSlotRankingQueryService struct {
	db          *sqlx.DB
	songCatalog domainrepo.SongCatalogProvider
}

// NewBestSlotRankingQueryService はランキング読み取りサービスを生成します。
func NewBestSlotRankingQueryService(db *sqlx.DB, songCatalog domainrepo.SongCatalogProvider) *BestSlotRankingQueryService {
	return &BestSlotRankingQueryService{db: db, songCatalog: songCatalog}
}

type bestSlotRankingStatsRow struct {
	ChartID              int      `db:"chart_id"`
	BestPlayerCount      int      `db:"best_player_count"`
	BestPlayerPercentage float64  `db:"best_player_percentage"`
	AverageScore         *float64 `db:"average_score"`
}

func (q *BestSlotRankingQueryService) List(ctx context.Context, ratingBandID int, cursor *domainrepo.BestSlotRankingCursor, limit int) (*domainrepo.BestSlotRankingPage, error) {
	eligibleCount, err := findEligiblePlayerCount(ctx, q.db, ratingBandID)
	if err != nil {
		return nil, err
	}

	rows, err := findBestSlotRankingRows(ctx, q.db, ratingBandID)
	if err != nil {
		return nil, err
	}

	catalog, err := q.songCatalog.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	itemByChartID := bestSlotRankingChartItems(catalog)

	items := make([]domainrepo.BestSlotRankingItem, 0, len(rows))
	for _, row := range rows {
		// 削除済み・WORLD'S END の譜面はカタログの有効な通常譜面に含まれないため除外される
		item, ok := itemByChartID[row.ChartID]
		if !ok {
			continue
		}
		item.BestPlayerCount = row.BestPlayerCount
		item.BestPlayerPercentage = row.BestPlayerPercentage
		item.AverageScore = row.AverageScore
		items = append(items, item)
	}
	slices.SortFunc(items, compareBestSlotRankingItems)
	for i := range items {
		items[i].Rank = i + 1
	}
	if cursor != nil {
		items = slices.DeleteFunc(items, func(item domainrepo.BestSlotRankingItem) bool {
			return compareBestSlotRankingItemToCursor(item, cursor) <= 0
		})
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	page := &domainrepo.BestSlotRankingPage{EligiblePlayerCount: eligibleCount, Items: items}
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		page.NextCursor = &domainrepo.BestSlotRankingCursor{
			BestPlayerPercentage: last.BestPlayerPercentage,
			BestPlayerCount:      last.BestPlayerCount,
			SongDisplayID:        last.SongDisplayID,
			Difficulty:           last.Difficulty,
		}
	}
	return page, nil
}

func findEligiblePlayerCount(ctx context.Context, exec domainrepo.Executor, ratingBandID int) (int, error) {
	var count int
	err := exec.GetContext(ctx, &count, `
		SELECT eligible_player_count
		FROM chart_best_slot_stats_by_rating_band
		WHERE rating_band_id = ?
		ORDER BY chart_id
		LIMIT 1
	`, ratingBandID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("%w: find eligible player count: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	return count, nil
}

func findBestSlotRankingRows(ctx context.Context, exec domainrepo.Executor, ratingBandID int) ([]bestSlotRankingStatsRow, error) {
	const query = `
		SELECT
			best.chart_id,
			best.best_player_count,
			best.best_player_percentage,
			stats.average_score
		FROM chart_best_slot_stats_by_rating_band best
		LEFT JOIN chart_stats_by_rating_band stats
		  ON stats.chart_id = best.chart_id
		 AND stats.rating_band_id = best.rating_band_id
		WHERE best.rating_band_id = ?
		  AND best.best_player_percentage IS NOT NULL
		  AND best.best_player_count > 0
	`
	var rows []bestSlotRankingStatsRow
	if err := exec.SelectContext(ctx, &rows, query, ratingBandID); err != nil {
		return nil, fmt.Errorf("%w: list best-slot ranking stats: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	return rows, nil
}

// bestSlotRankingChartItems は有効な通常譜面ごとに、楽曲情報だけを埋めたランキング項目を作ります。
func bestSlotRankingChartItems(catalog *songcatalog.Catalog) map[int]domainrepo.BestSlotRankingItem {
	songs := catalog.Songs(false)
	items := make(map[int]domainrepo.BestSlotRankingItem, len(songs)*5)
	for _, song := range songs {
		for _, chart := range song.Charts {
			difficulty, ok := service.DifficultyNameByID(chart.DifficultyID)
			if !ok {
				continue
			}
			items[chart.ID] = domainrepo.BestSlotRankingItem{
				SongDisplayID:  song.DisplayID,
				SongTitle:      song.Title,
				Difficulty:     difficulty,
				ChartConst:     chart.Const,
				IsConstUnknown: chart.IsConstUnknown,
			}
		}
	}
	return items
}

func compareBestSlotRankingItems(a, b domainrepo.BestSlotRankingItem) int {
	if result := cmp.Compare(b.BestPlayerPercentage, a.BestPlayerPercentage); result != 0 {
		return result
	}
	if result := cmp.Compare(b.BestPlayerCount, a.BestPlayerCount); result != 0 {
		return result
	}
	if result := cmp.Compare(a.SongDisplayID, b.SongDisplayID); result != 0 {
		return result
	}
	return cmp.Compare(a.Difficulty, b.Difficulty)
}

func compareBestSlotRankingItemToCursor(item domainrepo.BestSlotRankingItem, cursor *domainrepo.BestSlotRankingCursor) int {
	return compareBestSlotRankingItems(item, domainrepo.BestSlotRankingItem{
		SongDisplayID:        cursor.SongDisplayID,
		Difficulty:           cursor.Difficulty,
		BestPlayerCount:      cursor.BestPlayerCount,
		BestPlayerPercentage: cursor.BestPlayerPercentage,
	})
}
