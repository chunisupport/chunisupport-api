package consolidation

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestExecuteBulkUpdateSongWikiPageTitles_特殊文字をそのまま保存する(t *testing.T) {
	tests := []struct {
		name  string
		title string
	}{
		{name: "シングルクォートを含む", title: "It's 'quoted'"},
		{name: "NULバイトを含む", title: "before\x00after"},
		{name: "SQL断片を含む", title: "x'); DROP TABLE songs; --"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 未設定と設定済みの楽曲
			ctx := context.Background()
			db, err := sqlx.Open("sqlite", ":memory:")
			require.NoError(t, err)
			defer db.Close()
			_, err = db.ExecContext(ctx, `
				CREATE TABLE songs (id INTEGER PRIMARY KEY, wiki_page_title TEXT);
				INSERT INTO songs (id, wiki_page_title) VALUES (1, NULL), (2, 'existing');
			`)
			require.NoError(t, err)

			// When
			affected, err := ExecuteBulkUpdateSongWikiPageTitles(ctx, db, []SongWikiPageTitleRecord{
				{ID: 1, WikiPageTitle: tt.title},
				{ID: 2, WikiPageTitle: tt.title},
			})

			// Then: 未設定の行だけが入力どおりの値で更新される
			require.NoError(t, err)
			assert.EqualValues(t, 1, affected)
			var titles []string
			require.NoError(t, db.SelectContext(ctx, &titles, `SELECT wiki_page_title FROM songs ORDER BY id`))
			assert.Equal(t, []string{tt.title, "existing"}, titles)
		})
	}
}

func TestExecuteBulkUpdateChartNotes_既存値と無効値で上書きしない(t *testing.T) {
	// Given: notes 未設定・0・設定済みの譜面
	ctx := context.Background()
	db, err := sqlx.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	_, err = db.ExecContext(ctx, `
		CREATE TABLE charts (song_id INTEGER, difficulty_id INTEGER, notes INTEGER);
		INSERT INTO charts VALUES (1, 4, NULL), (1, 5, 0), (2, 4, 900), (3, 4, NULL);
	`)
	require.NoError(t, err)

	// When
	affected, err := ExecuteBulkUpdateChartNotes(ctx, db, []ChartNotesRecord{
		{SongID: 1, DifficultyID: 4, Notes: 1000},
		{SongID: 1, DifficultyID: 5, Notes: 1100},
		{SongID: 2, DifficultyID: 4, Notes: 1200},
		{SongID: 3, DifficultyID: 4, Notes: 0},
	})

	// Then
	require.NoError(t, err)
	assert.EqualValues(t, 2, affected)
	var notes []sql.NullInt64
	require.NoError(t, db.SelectContext(ctx, &notes, `SELECT notes FROM charts ORDER BY song_id, difficulty_id`))
	assert.Equal(t, []sql.NullInt64{
		{Int64: 1000, Valid: true},
		{Int64: 1100, Valid: true},
		{Int64: 900, Valid: true},
		{},
	}, notes)
}
