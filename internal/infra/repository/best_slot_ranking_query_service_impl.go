package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/jmoiron/sqlx"
)

var _ domainrepo.BestSlotRankingQueryService = (*BestSlotRankingQueryService)(nil)

// BestSlotRankingQueryService はベスト枠採用率ランキングを1ページ分ずつDBから読み取ります。
type BestSlotRankingQueryService struct {
	db *sqlx.DB
}

// NewBestSlotRankingQueryService はランキング読み取りサービスを生成します。
func NewBestSlotRankingQueryService(db *sqlx.DB) *BestSlotRankingQueryService {
	return &BestSlotRankingQueryService{db: db}
}

type bestSlotRankingRow struct {
	SongDisplayID        string                      `db:"display_id"`
	SongTitle            string                      `db:"title"`
	Difficulty           string                      `db:"difficulty"`
	ChartConst           chartconstant.ChartConstant `db:"const"`
	IsConstUnknown       bool                        `db:"is_const_unknown"`
	BestPlayerCount      int                         `db:"best_player_count"`
	BestPlayerPercentage float64                     `db:"best_player_percentage"`
	AverageScore         *float64                    `db:"average_score"`
	PrecedingCount       int                         `db:"preceding_count"`
}

func (q *BestSlotRankingQueryService) List(ctx context.Context, ratingBandID int, cursor *domainrepo.BestSlotRankingCursor, limit int) (*domainrepo.BestSlotRankingPage, error) {
	eligibleCount, err := findEligiblePlayerCount(ctx, q.db, ratingBandID)
	if err != nil {
		return nil, err
	}

	// 次ページの有無を判定するため、1件多く取得する
	rows, err := findBestSlotRankingRows(ctx, q.db, ratingBandID, cursor, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]domainrepo.BestSlotRankingItem, 0, len(rows))
	for i, row := range rows {
		items = append(items, domainrepo.BestSlotRankingItem{
			Rank:                 row.PrecedingCount + i + 1,
			SongDisplayID:        row.SongDisplayID,
			SongTitle:            row.SongTitle,
			Difficulty:           row.Difficulty,
			ChartConst:           row.ChartConst,
			IsConstUnknown:       row.IsConstUnknown,
			BestPlayerCount:      row.BestPlayerCount,
			BestPlayerPercentage: row.BestPlayerPercentage,
			AverageScore:         row.AverageScore,
		})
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

// ランキングの対象は、採用者が1人以上いる有効な通常譜面です。
// 統計のインデックス順に読み進めて途中で打ち切れるよう、STRAIGHT_JOIN で統計テーブルを駆動表に固定します。
const (
	bestSlotRankingStatsFilter = `
		best.rating_band_id = :rating_band_id
		AND best.best_player_percentage IS NOT NULL
		AND best.best_player_count > 0
	`
	bestSlotRankingSource = `
		FROM chart_best_slot_stats_by_rating_band best
		STRAIGHT_JOIN charts c ON c.id = best.chart_id
		STRAIGHT_JOIN songs s ON s.id = c.song_id AND s.is_deleted = 0 AND s.is_worldsend = 0
		STRAIGHT_JOIN difficulties d ON d.id = c.difficulty_id
	`
	// 割合はDECIMALのまま比較し、浮動小数点数への変換による境界のずれを避けます。
	bestSlotRankingCursorPercentage = `CAST(:percentage AS DECIMAL(65, 30))`
	// カーソルより後ろの行だけに絞る条件です。1つ目の条件でインデックスの読み取り範囲を限定します。
	bestSlotRankingAfterCursor = `
		AND best.best_player_percentage <= ` + bestSlotRankingCursorPercentage + `
		AND (
			best.best_player_percentage < ` + bestSlotRankingCursorPercentage + `
			OR best.best_player_count < :player_count
			OR (best.best_player_count = :player_count AND (
				s.display_id > :display_id
				OR (s.display_id = :display_id AND d.name > :difficulty)
			))
		)
	`
	// カーソル以前（カーソル位置を含む）の件数です。深いページで全件を結合しないよう、
	// 割合がカーソルより高い行はインデックスだけで数えて対象外楽曲の分を差し引き、同率の行だけ結合して数えます。
	bestSlotRankingPrecedingCount = `
		(
			SELECT COUNT(*)
			FROM chart_best_slot_stats_by_rating_band best
			WHERE ` + bestSlotRankingStatsFilter + `
			  AND best.best_player_percentage > ` + bestSlotRankingCursorPercentage + `
		) - (
			SELECT COUNT(*)
			FROM songs s
			STRAIGHT_JOIN charts c ON c.song_id = s.id
			STRAIGHT_JOIN chart_best_slot_stats_by_rating_band best ON best.chart_id = c.id
			WHERE (s.is_deleted <> 0 OR s.is_worldsend <> 0)
			  AND ` + bestSlotRankingStatsFilter + `
			  AND best.best_player_percentage > ` + bestSlotRankingCursorPercentage + `
		) + (
			SELECT COUNT(*)
			` + bestSlotRankingSource + `
			WHERE ` + bestSlotRankingStatsFilter + `
			  AND best.best_player_percentage = ` + bestSlotRankingCursorPercentage + `
			  AND (
				best.best_player_count > :player_count
				OR (best.best_player_count = :player_count AND (
					s.display_id < :display_id
					OR (s.display_id = :display_id AND d.name <= :difficulty)
				))
			  )
		)
	`
)

// bestSlotRankingQuery は1ページ分の取得SQLを組み立てます。
// 楽曲ID・難易度まで含む並び順はインデックスだけでは満たせず、そのまま並べ替えると全件の結合が必要になります。
// そこで先に取得件数目の割合を求め、その割合以上の行（同率の行を含む）だけを結合・並べ替えの対象にします。
// 行と順位を同じ時点の統計から求めるため、1つのSQLで取得します。
func bestSlotRankingQuery(precedingCount, cursorFilter string) string {
	return `
		WITH boundary AS (
			SELECT best.best_player_percentage
			` + bestSlotRankingSource + `
			WHERE ` + bestSlotRankingStatsFilter + cursorFilter + `
			ORDER BY best.best_player_percentage DESC
			LIMIT 1 OFFSET :boundary_offset
		)
		SELECT
			s.display_id,
			s.title,
			d.name AS difficulty,
			c.const,
			c.is_const_unknown,
			best.best_player_count,
			best.best_player_percentage,
			stats.average_score,
			` + precedingCount + ` AS preceding_count
		` + bestSlotRankingSource + `
		LEFT JOIN chart_stats_by_rating_band stats
		  ON stats.chart_id = best.chart_id
		 AND stats.rating_band_id = best.rating_band_id
		WHERE ` + bestSlotRankingStatsFilter + cursorFilter + `
		  AND best.best_player_percentage >= COALESCE((SELECT best_player_percentage FROM boundary), 0)
		ORDER BY
			best.best_player_percentage DESC,
			best.best_player_count DESC,
			s.display_id ASC,
			d.name ASC
		LIMIT :row_count
	`
}

// findBestSlotRankingRows はカーソルより後ろの行を、ランキング順に最大 rowCount 件取得します。
func findBestSlotRankingRows(ctx context.Context, exec domainrepo.Executor, ratingBandID int, cursor *domainrepo.BestSlotRankingCursor, rowCount int) ([]bestSlotRankingRow, error) {
	params := map[string]any{
		"rating_band_id":  ratingBandID,
		"boundary_offset": rowCount - 1,
		"row_count":       rowCount,
	}
	query := bestSlotRankingQuery("0", "")
	if cursor != nil {
		query = bestSlotRankingQuery(bestSlotRankingPrecedingCount, bestSlotRankingAfterCursor)
		params["percentage"] = strconv.FormatFloat(cursor.BestPlayerPercentage, 'f', -1, 64)
		params["player_count"] = cursor.BestPlayerCount
		params["display_id"] = cursor.SongDisplayID
		params["difficulty"] = cursor.Difficulty
	}
	query, args, err := sqlx.Named(query, params)
	if err != nil {
		return nil, fmt.Errorf("%w: bind best-slot ranking query: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	var rows []bestSlotRankingRow
	if err := exec.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("%w: list best-slot ranking stats: %w", domainrepo.ErrRepositoryOperationFailed, err)
	}
	return rows, nil
}
