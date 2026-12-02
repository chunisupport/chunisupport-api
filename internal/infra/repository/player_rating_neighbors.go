package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

const ratingNeighborsQuery = `
	WITH target AS (
		SELECT id, user_id, calculated_player_rating
		FROM players
		WHERE user_id = ? AND calculated_player_rating IS NOT NULL
	),
	above AS (
		SELECT p.id, p.user_id, p.calculated_player_rating
		FROM players p
		WHERE p.calculated_player_rating > (SELECT calculated_player_rating FROM target)
		   OR (p.calculated_player_rating = (SELECT calculated_player_rating FROM target)
		       AND p.id > (SELECT id FROM target))
		ORDER BY p.calculated_player_rating ASC, p.id ASC
		LIMIT ?
	),
	below AS (
		SELECT p.id, p.user_id, p.calculated_player_rating
		FROM players p
		WHERE p.calculated_player_rating < (SELECT calculated_player_rating FROM target)
		   OR (p.calculated_player_rating = (SELECT calculated_player_rating FROM target)
		       AND p.id < (SELECT id FROM target))
		ORDER BY p.calculated_player_rating DESC, p.id DESC
		LIMIT ?
	),
	neighbors AS (
		SELECT id, user_id, calculated_player_rating FROM above
		UNION ALL
		SELECT id, user_id, calculated_player_rating FROM target
		UNION ALL
		SELECT id, user_id, calculated_player_rating FROM below
	),
	first_neighbor AS (
		SELECT id, calculated_player_rating
		FROM neighbors
		ORDER BY calculated_player_rating DESC, id DESC
		LIMIT 1
	),
	first_rank AS (
		SELECT
			(SELECT COUNT(*) FROM players p
			 WHERE p.calculated_player_rating > n.calculated_player_rating) AS higher,
			(SELECT COUNT(*) FROM players p
			 WHERE p.calculated_player_rating = n.calculated_player_rating AND p.id > n.id) AS ties_before
		FROM first_neighbor n
		LIMIT 1
	)
	SELECT n.calculated_player_rating AS rating,
	       p.best_average_rating AS best_average,
	       p.new_average_rating AS new_average,
	       n.id = t.id AS is_self,
	       CASE WHEN n.id = t.id OR NOT u.is_private
	                 OR (sent.user_id IS NOT NULL AND received.user_id IS NOT NULL)
	            THEN u.username END AS username,
	       CASE WHEN n.id = t.id OR NOT u.is_private
	                 OR (sent.user_id IS NOT NULL AND received.user_id IS NOT NULL)
	            THEN p.player_name END AS player_name,
	       f.higher + RANK() OVER (ORDER BY n.calculated_player_rating DESC) +
	           CASE WHEN n.calculated_player_rating = first_neighbor.calculated_player_rating
	                THEN 0 ELSE f.ties_before END AS rating_rank,
	       f.higher + f.ties_before +
	           ROW_NUMBER() OVER (ORDER BY n.calculated_player_rating DESC, n.id DESC) AS position
	FROM neighbors n
	CROSS JOIN target t
	CROSS JOIN first_neighbor
	CROSS JOIN first_rank f
	JOIN users u ON u.id = n.user_id
	JOIN players p ON p.id = n.id
	LEFT JOIN friendships sent ON sent.user_id = t.user_id AND sent.friend_user_id = n.user_id AND sent.status_id = ?
	LEFT JOIN friendships received ON received.user_id = n.user_id AND received.friend_user_id = t.user_id AND received.status_id = ?
	ORDER BY n.calculated_player_rating DESC, n.id DESC
`

// FindRatingNeighbors は同レートの行が取得範囲をまたいでも、全体順位と一致するようにします。
func (r *playerRepository) FindRatingNeighbors(ctx context.Context, exec repository.Executor, userID, limit int) ([]repository.RatingNeighbor, error) {
	var rows []struct {
		Rank        int      `db:"rating_rank"`
		Position    int      `db:"position"`
		Rating      float64  `db:"rating"`
		BestAverage *float64 `db:"best_average"`
		NewAverage  *float64 `db:"new_average"`
		Username    *string  `db:"username"`
		PlayerName  *string  `db:"player_name"`
		IsSelf      bool     `db:"is_self"`
	}
	accepted := entity.FriendshipStatusAccepted
	if err := exec.SelectContext(ctx, &rows, ratingNeighborsQuery, userID, limit, limit, accepted, accepted); err != nil {
		return nil, err
	}
	result := make([]repository.RatingNeighbor, len(rows))
	for i, row := range rows {
		result[i] = repository.RatingNeighbor(row)
	}
	return result, nil
}
