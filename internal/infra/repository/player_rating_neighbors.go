package repository

import (
	"context"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// 不審フラグ付きの本人を表示用に加えても、ウィンドウ関数で他の行の順位を押し下げないよう補正します。
const playerNeighborsSQL = `
	WITH target AS (
		SELECT p.id, p.user_id, p.%[1]s, u.is_suspicious
		FROM players p
		JOIN users u ON u.id = p.user_id
		WHERE p.user_id = ? AND p.%[1]s IS NOT NULL
	),
	above AS (
		SELECT p.id, p.user_id, p.%[1]s
		FROM players p
		JOIN users u ON u.id = p.user_id
		CROSS JOIN target t
		WHERE u.is_suspicious = 0
		  AND (p.%[1]s > t.%[1]s OR (p.%[1]s = t.%[1]s AND p.id > t.id))
		ORDER BY p.%[1]s ASC, p.id ASC
		LIMIT ?
	),
	below AS (
		SELECT p.id, p.user_id, p.%[1]s
		FROM players p
		JOIN users u ON u.id = p.user_id
		CROSS JOIN target t
		WHERE u.is_suspicious = 0
		  AND (p.%[1]s < t.%[1]s OR (p.%[1]s = t.%[1]s AND p.id < t.id))
		ORDER BY p.%[1]s DESC, p.id DESC
		LIMIT ?
	),
	neighbors AS (
		SELECT id, user_id, %[1]s FROM above
		UNION ALL
		SELECT id, user_id, %[1]s FROM target
		UNION ALL
		SELECT id, user_id, %[1]s FROM below
	),
	first_neighbor AS (
		SELECT id, %[1]s
		FROM neighbors
		ORDER BY %[1]s DESC, id DESC
		LIMIT 1
	),
	first_rank AS (
		SELECT
			(SELECT COUNT(*) FROM players p
			 JOIN users u ON u.id = p.user_id
			 WHERE u.is_suspicious = 0 AND p.%[1]s > n.%[1]s) AS higher,
			(SELECT COUNT(*) FROM players p
			 JOIN users u ON u.id = p.user_id
			 WHERE u.is_suspicious = 0 AND p.%[1]s = n.%[1]s AND p.id > n.id) AS ties_before
		FROM first_neighbor n
		LIMIT 1
	)
	SELECT n.%[1]s AS metric_value,
	       %[2]s
	       n.id = t.id AS is_self,
	       CASE WHEN n.id = t.id OR NOT u.is_private
	                 OR (sent.user_id IS NOT NULL AND received.user_id IS NOT NULL)
	            THEN u.username END AS username,
	       CASE WHEN n.id = t.id OR NOT u.is_private
	                 OR (sent.user_id IS NOT NULL AND received.user_id IS NOT NULL)
	            THEN p.player_name END AS player_name,
	       f.higher + RANK() OVER (ORDER BY n.%[1]s DESC) +
	           CASE WHEN n.%[1]s = first_neighbor.%[1]s
	                THEN 0 ELSE f.ties_before END -
	           CASE WHEN t.is_suspicious = 1 AND t.%[1]s > n.%[1]s THEN 1 ELSE 0 END AS metric_rank,
	       f.higher + f.ties_before +
	           ROW_NUMBER() OVER (ORDER BY n.%[1]s DESC, n.id DESC) -
	           CASE WHEN t.is_suspicious = 1 AND
	                     (t.%[1]s > n.%[1]s OR (t.%[1]s = n.%[1]s AND t.id > n.id))
	                THEN 1 ELSE 0 END AS position
	FROM neighbors n
	CROSS JOIN target t
	CROSS JOIN first_neighbor
	CROSS JOIN first_rank f
	JOIN users u ON u.id = n.user_id
	JOIN players p ON p.id = n.id
	LEFT JOIN friendships sent ON sent.user_id = t.user_id AND sent.friend_user_id = n.user_id AND sent.status_id = ?
	LEFT JOIN friendships received ON received.user_id = n.user_id AND received.friend_user_id = t.user_id AND received.status_id = ?
	ORDER BY n.%[1]s DESC, n.id DESC
`

// SQLの列名と追加列は、順位の種類ごとに固定します。
var (
	ratingNeighborsQuery = fmt.Sprintf(playerNeighborsSQL, "calculated_player_rating",
		"p.best_average_rating AS best_average, p.new_average_rating AS new_average,")
	overpowerNeighborsQuery = fmt.Sprintf(playerNeighborsSQL, "overpower_value", "")
)

type playerNeighborRow struct {
	Rank        int      `db:"metric_rank"`
	Position    int      `db:"position"`
	Value       float64  `db:"metric_value"`
	BestAverage *float64 `db:"best_average"`
	NewAverage  *float64 `db:"new_average"`
	Username    *string  `db:"username"`
	PlayerName  *string  `db:"player_name"`
	IsSelf      bool     `db:"is_self"`
}

func findPlayerNeighbors(ctx context.Context, exec repository.Executor, query string, userID, limit int) ([]playerNeighborRow, error) {
	var rows []playerNeighborRow
	accepted := entity.FriendshipStatusAccepted
	if err := exec.SelectContext(ctx, &rows, query, userID, limit, limit, accepted, accepted); err != nil {
		return nil, err
	}
	return rows, nil
}

// FindRatingNeighbors は同レートの行が取得範囲をまたいでも、全体順位と一致するようにします。
func (r *playerRepository) FindRatingNeighbors(ctx context.Context, exec repository.Executor, userID, limit int) ([]repository.RatingNeighbor, error) {
	rows, err := findPlayerNeighbors(ctx, exec, ratingNeighborsQuery, userID, limit)
	if err != nil {
		return nil, err
	}
	return toRatingNeighbors(rows), nil
}

// FindOverpowerNeighbors は計算OPの範囲を使い、同値のプレイヤーに同じ全体順位を返します。
func (r *playerRepository) FindOverpowerNeighbors(ctx context.Context, exec repository.Executor, userID, limit int) ([]repository.OverpowerNeighbor, error) {
	rows, err := findPlayerNeighbors(ctx, exec, overpowerNeighborsQuery, userID, limit)
	if err != nil {
		return nil, err
	}
	return toOverpowerNeighbors(rows), nil
}

func toRatingNeighbors(rows []playerNeighborRow) []repository.RatingNeighbor {
	result := make([]repository.RatingNeighbor, len(rows))
	for i, row := range rows {
		result[i] = repository.RatingNeighbor{
			Rank:        row.Rank,
			Position:    row.Position,
			Rating:      row.Value,
			BestAverage: row.BestAverage,
			NewAverage:  row.NewAverage,
			Username:    row.Username,
			PlayerName:  row.PlayerName,
			IsSelf:      row.IsSelf,
		}
	}
	return result
}

func toOverpowerNeighbors(rows []playerNeighborRow) []repository.OverpowerNeighbor {
	result := make([]repository.OverpowerNeighbor, len(rows))
	for i, row := range rows {
		result[i] = repository.OverpowerNeighbor{
			Rank:       row.Rank,
			Position:   row.Position,
			Overpower:  row.Value,
			Username:   row.Username,
			PlayerName: row.PlayerName,
			IsSelf:     row.IsSelf,
		}
	}
	return result
}
