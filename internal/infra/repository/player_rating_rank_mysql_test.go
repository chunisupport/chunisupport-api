package repository

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerRepository_FindProfileRanks(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 1, 2, 3, 4, 5, 6)
	_, err := db.Exec("UPDATE users SET is_private = TRUE WHERE id = 1")
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, calculated_player_rating, overpower_value)
		VALUES (1, 1, 'Player 1', 1, 17.29, 17.2980, 123.456),
		       (2, 2, 'Player 2', 1, 17.29, 17.2912, 123.455),
		       (3, 3, 'Player 3', 1, 17.29, 17.2912, 123.455),
		       (4, 4, 'Player 4', 1, 17.29, NULL, 0.000),
		       (5, 5, 'Player 5', 1, 17.29, 17.2800, NULL)
	`)
	require.NoError(t, err)

	repo := NewPlayerRepository()
	for _, tt := range []struct {
		name          string
		playerID      int
		wantRating    *int
		wantOverpower *int
		wantTotal     *int
	}{
		{name: "最高値は1位", playerID: 1, wantRating: new(1), wantOverpower: new(1), wantTotal: new(6)},
		{name: "非公開プレイヤーも集計する", playerID: 2, wantRating: new(2), wantOverpower: new(2), wantTotal: new(6)},
		{name: "同値は同順位", playerID: 3, wantRating: new(2), wantOverpower: new(2), wantTotal: new(6)},
		{name: "未計算のレートは順位なし、OPゼロは4位", playerID: 4, wantOverpower: new(4), wantTotal: new(6)},
		{name: "未計算のOPは順位なし", playerID: 5, wantRating: new(4), wantTotal: new(6)},
		{name: "プレイヤーがなければ順位なし", playerID: 6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ranks, err := repo.FindProfileRanks(t.Context(), db, tt.playerID, false)
			require.NoError(t, err)
			assert.Equal(t, tt.wantRating, ranks.RatingRank)
			assert.Equal(t, tt.wantOverpower, ranks.OverpowerRank)
			assert.Equal(t, tt.wantTotal, ranks.TotalUsers)
		})
	}
}
