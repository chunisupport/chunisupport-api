package repository

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerRepository_FindRatingRank(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 1, 2, 3, 4)
	_, err := db.Exec("UPDATE users SET is_private = TRUE WHERE id = 1")
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, calculated_player_rating)
		VALUES (1, 1, 'Player 1', 1, 17.29, 17.2980),
		       (2, 2, 'Player 2', 1, 17.29, 17.2912),
		       (3, 3, 'Player 3', 1, 17.29, 17.2912),
		       (4, 4, 'Player 4', 1, 17.29, NULL)
	`)
	require.NoError(t, err)

	repo := NewPlayerRepository()
	for _, tt := range []struct {
		name     string
		playerID int
		want     *int
	}{
		{name: "最高レートは1位", playerID: 1, want: new(1)},
		{name: "非公開プレイヤーも集計する", playerID: 2, want: new(2)},
		{name: "計算レートまで同じなら同順位", playerID: 3, want: new(2)},
		{name: "計算レートがなければ順位なし", playerID: 4},
		{name: "プレイヤーがなければ順位なし", playerID: 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rank, err := repo.FindRatingRank(t.Context(), db, tt.playerID)
			require.NoError(t, err)
			assert.Equal(t, tt.want, rank)
		})
	}
}
