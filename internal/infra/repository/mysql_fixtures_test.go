package repository

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func seedUsers(t testing.TB, db *sqlx.DB, ids ...int) {
	t.Helper()
	for _, id := range ids {
		_, err := db.Exec(`INSERT INTO users (id, username) VALUES (?, ?)`, id, fmt.Sprintf("user%d", id))
		require.NoError(t, err)
	}
}

func seedPlayers(t testing.TB, db *sqlx.DB, ids ...int) {
	t.Helper()
	seedUsers(t, db, ids...)
	for _, id := range ids {
		_, err := db.Exec(`INSERT INTO players (id, user_id, player_name, player_level, official_player_rating) VALUES (?, ?, ?, 1, 0)`, id, id, fmt.Sprintf("player%d", id))
		require.NoError(t, err)
	}
}

func seedSongs(t testing.TB, db *sqlx.DB, ids ...int) {
	t.Helper()
	for _, id := range ids {
		displayID := fmt.Sprintf("%016x", id)
		_, err := db.Exec(`INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx) VALUES (?, ?, ?, 'テスト', 1, ?)`, id, displayID, fmt.Sprintf("楽曲%d", id), strconv.Itoa(id))
		require.NoError(t, err)
	}
}

func seedCourses(t testing.TB, db *sqlx.DB, ids ...int) {
	t.Helper()
	for _, id := range ids {
		_, err := db.Exec(`INSERT INTO courses (id, display_id, official_idx, name, course_class_id) VALUES (?, ?, ?, ?, 1)`, id, fmt.Sprintf("%016x", id), strconv.Itoa(id), fmt.Sprintf("コース%d", id))
		require.NoError(t, err)
	}
}

func seedCharts(t testing.TB, db *sqlx.DB, ids ...int) {
	t.Helper()
	seedSongs(t, db, ids...)
	for _, id := range ids {
		_, err := db.Exec(`INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (?, ?, 4, 14.0)`, id, id)
		require.NoError(t, err)
	}
}

func seedWorldsendCharts(t testing.TB, db *sqlx.DB, ids ...int) {
	t.Helper()
	seedSongs(t, db, ids...)
	for _, id := range ids {
		_, err := db.Exec(`UPDATE songs SET is_worldsend = TRUE WHERE id = ?`, id)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO worldsend_charts (id, song_id) VALUES (?, ?)`, id, id)
		require.NoError(t, err)
	}
}
