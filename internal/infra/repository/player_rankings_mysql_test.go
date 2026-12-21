package repository

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerRepository_FindTopRankings(t *testing.T) {
	// Given: 非公開ユーザーが首位、同値の2人、未計算の1人
	db := mysqltest.NewDatabase(t, "")
	seedPlayers(t, db, 1, 2, 3, 4)
	_, err := db.Exec(`
		UPDATE players SET
			calculated_player_rating = CASE id WHEN 1 THEN 17.5 WHEN 4 THEN NULL ELSE 16.25 END,
			best_average_rating = CASE id WHEN 1 THEN 17.6 END,
			new_average_rating = CASE id WHEN 1 THEN 17.3 END,
			overpower_value = CASE id WHEN 1 THEN 1000.000 WHEN 4 THEN NULL ELSE 123.455 END
		WHERE id <= 4
	`)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET is_private = TRUE WHERE id = 1")
	require.NoError(t, err)
	repo := NewPlayerRepository()

	// When
	rating, err := repo.FindTopRatingRanking(t.Context(), db, 10)
	require.NoError(t, err)
	overpower, err := repo.FindTopOverpowerRanking(t.Context(), db, 10)
	require.NoError(t, err)
	limited, err := repo.FindTopRatingRanking(t.Context(), db, 2)
	require.NoError(t, err)

	// Then: 未計算を除き、同値は同順位で、非公開でも名前を返す
	require.Len(t, rating, 3)
	assert.Equal(t, []int{1, 2, 2}, []int{rating[0].Rank, rating[1].Rank, rating[2].Rank})
	assert.Equal(t, new("user1"), rating[0].Username)
	assert.Equal(t, new("player1"), rating[0].PlayerName)
	assert.Equal(t, 17.5, rating[0].Rating)
	assert.Equal(t, new(17.6), rating[0].BestAverage)
	assert.Equal(t, new(17.3), rating[0].NewAverage)
	assert.Equal(t, new("user3"), rating[1].Username)
	assert.Nil(t, rating[1].BestAverage)

	require.Len(t, overpower, 3)
	assert.Equal(t, []int{1, 2, 2}, []int{overpower[0].Rank, overpower[1].Rank, overpower[2].Rank})
	assert.Equal(t, 123.455, overpower[2].Overpower)
	assert.Equal(t, new("user2"), overpower[2].Username)

	require.Len(t, limited, 2)
	assert.Equal(t, new("user3"), limited[1].Username)
}
