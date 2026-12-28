package repository

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerRepository_FindRatingNeighbors(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	ids := make([]int, 21)
	for i := range ids {
		ids[i] = i + 1
	}
	seedPlayers(t, db, ids...)
	_, err := db.Exec(`
		UPDATE players SET calculated_player_rating = CASE
			WHEN id = 20 THEN 17.0000 WHEN id >= 10 THEN 16.4217 ELSE 16.0000 + id / 10000
		END, best_average_rating = 16.5000, new_average_rating = 16.3040
		WHERE id < 21
	`)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET is_private = TRUE WHERE id IN (11, 12, 13, 14)")
	require.NoError(t, err)
	accepted := entity.FriendshipStatusAccepted
	_, err = db.Exec(`
		INSERT INTO friendships (user_id, friend_user_id, status_id, accepted_at)
		VALUES (13, 12, ?, CURRENT_TIMESTAMP), (12, 13, ?, CURRENT_TIMESTAMP), (13, 11, ?, CURRENT_TIMESTAMP)
	`, accepted, accepted, accepted)
	require.NoError(t, err)

	repo := NewPlayerRepository()
	rows, err := repo.FindRatingNeighbors(t.Context(), db, 13, 5)
	require.NoError(t, err)
	require.Len(t, rows, 11)
	assert.Equal(t, 2, rows[0].Rank)
	assert.Equal(t, 3, rows[0].Position)
	assert.Equal(t, new("user18"), rows[0].Username)
	assert.Nil(t, rows[4].Username)
	assert.Nil(t, rows[4].PlayerName)
	assert.Equal(t, 16.4217, rows[4].Rating)
	assert.Equal(t, new(16.5000), rows[4].BestAverage)
	assert.Equal(t, new(16.3040), rows[4].NewAverage)
	assert.True(t, rows[5].IsSelf)
	assert.Equal(t, new("user13"), rows[5].Username)
	assert.Equal(t, new("user12"), rows[6].Username)
	assert.Equal(t, new("player12"), rows[6].PlayerName)
	assert.Nil(t, rows[7].Username)
	assert.Nil(t, rows[7].PlayerName)
	assert.Equal(t, 12, rows[9].Rank)
	assert.Equal(t, 13, rows[10].Rank)

	top, err := repo.FindRatingNeighbors(t.Context(), db, 20, 5)
	require.NoError(t, err)
	require.Len(t, top, 6)
	assert.True(t, top[0].IsSelf)
	assert.Equal(t, 1, top[0].Rank)

	for _, id := range []int{21, 22} {
		rows, err := repo.FindRatingNeighbors(t.Context(), db, id, 5)
		require.NoError(t, err)
		assert.Empty(t, rows)
	}
}

func TestPlayerRepository_FindNeighbors_不審フラグ付きの本人は参考順位だけに含める(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	seedPlayers(t, db, 1, 2, 3, 4, 5)
	_, err := db.Exec(`UPDATE users SET is_suspicious = 1 WHERE id IN (2, 5)`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE players
		SET calculated_player_rating = CASE id WHEN 1 THEN 17 WHEN 5 THEN 18 WHEN 4 THEN 15 ELSE 16 END,
		    overpower_value = calculated_player_rating * 100`)
	require.NoError(t, err)

	repo := NewPlayerRepository()
	public, err := repo.FindRatingNeighbors(t.Context(), db, 3, 5)
	require.NoError(t, err)
	require.Len(t, public, 3)
	assert.Equal(t, new("user3"), public[1].Username)
	assert.Equal(t, 2, public[1].Rank)
	assert.Equal(t, new("user4"), public[2].Username)
	assert.Equal(t, 3, public[2].Rank)

	reference, err := repo.FindRatingNeighbors(t.Context(), db, 2, 5)
	require.NoError(t, err)
	require.Len(t, reference, 4)
	assert.Equal(t, new("user3"), reference[1].Username)
	assert.True(t, reference[2].IsSelf)
	assert.Equal(t, 2, reference[2].Rank)
	assert.Equal(t, 3, reference[2].Position)
	assert.Equal(t, 3, reference[3].Rank)
	assert.Equal(t, 3, reference[3].Position)

	op, err := repo.FindOverpowerNeighbors(t.Context(), db, 2, 5)
	require.NoError(t, err)
	require.Len(t, op, 4)
	assert.True(t, op[2].IsSelf)
	assert.Equal(t, 2, op[2].Rank)
	assert.Equal(t, 3, op[3].Rank)

	ranks, err := repo.FindProfileRanks(t.Context(), db, 2, false)
	require.NoError(t, err)
	assert.Nil(t, ranks.RatingRank)
	assert.Nil(t, ranks.OverpowerRank)
	ranks, err = repo.FindProfileRanks(t.Context(), db, 2, true)
	require.NoError(t, err)
	assert.Equal(t, new(2), ranks.RatingRank)
	assert.Equal(t, new(2), ranks.OverpowerRank)
}
