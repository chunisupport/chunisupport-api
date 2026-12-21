package repository

import (
	"context"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// 上位の行は全体の並びの先頭部分なので、取得した行だけで付けた RANK() が全体順位と一致します。
// 管理者向けのため、非公開設定のプレイヤーも名前を返します。
const playerTopRankingSQL = `
	WITH top AS (
		SELECT id, user_id, %[1]s
		FROM players
		WHERE %[1]s IS NOT NULL
		ORDER BY %[1]s DESC, id DESC
		LIMIT ?
	)
	SELECT t.%[1]s AS metric_value,
	       %[2]s
	       u.username,
	       p.player_name,
	       RANK() OVER (ORDER BY t.%[1]s DESC) AS metric_rank,
	       ROW_NUMBER() OVER (ORDER BY t.%[1]s DESC, t.id DESC) AS position
	FROM top t
	JOIN users u ON u.id = t.user_id
	JOIN players p ON p.id = t.id
	ORDER BY t.%[1]s DESC, t.id DESC
`

// SQLの列名と追加列は、順位の種類ごとに固定します。
var (
	ratingTopRankingQuery = fmt.Sprintf(playerTopRankingSQL, "calculated_player_rating",
		"p.best_average_rating AS best_average, p.new_average_rating AS new_average,")
	overpowerTopRankingQuery = fmt.Sprintf(playerTopRankingSQL, "overpower_value", "")
)

func findPlayerTopRanking(ctx context.Context, exec repository.Executor, query string, limit int) ([]playerNeighborRow, error) {
	var rows []playerNeighborRow
	if err := exec.SelectContext(ctx, &rows, query, limit); err != nil {
		return nil, err
	}
	return rows, nil
}

// FindTopRatingRanking は同レートに同じ順位を付け、表示順は近傍順位と同じく固定します。
func (r *playerRepository) FindTopRatingRanking(ctx context.Context, exec repository.Executor, limit int) ([]repository.RatingNeighbor, error) {
	rows, err := findPlayerTopRanking(ctx, exec, ratingTopRankingQuery, limit)
	if err != nil {
		return nil, err
	}
	return toRatingNeighbors(rows), nil
}

// FindTopOverpowerRanking は同値の計算OPに同じ順位を付け、表示順は近傍順位と同じく固定します。
func (r *playerRepository) FindTopOverpowerRanking(ctx context.Context, exec repository.Executor, limit int) ([]repository.OverpowerNeighbor, error) {
	rows, err := findPlayerTopRanking(ctx, exec, overpowerTopRankingQuery, limit)
	if err != nil {
		return nil, err
	}
	return toOverpowerNeighbors(rows), nil
}
