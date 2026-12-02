package consolidation

import (
	"context"
	"fmt"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/songchart"
	"github.com/chunisupport/chunisupport-api/internal/infra/songbatch/songchart/songcharttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdditionalSongsConsolidator_BulkUpsertSongs_分割と既存値保持(t *testing.T) {
	// Given
	ctx := context.Background()
	workspace, err := songchart.NewSongChartWorkspace(ctx, songchart.Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer workspace.Close()
	_, err = workspace.DB().ExecContext(ctx, `
		INSERT INTO songs (display_id, title, artist, genre_id, bpm, released_at, official_idx, jacket, is_worldsend, is_deleted)
		VALUES ('existing', '手動タイトル', 'Artist', 1, 180, '2024-01-01', 'EXISTING', 'manual.jpg', 0, 0)
	`)
	require.NoError(t, err)

	records := make([]additionalSongRecordForUpsert, 0, 3501)
	records = append(records, additionalSongRecordForUpsert{
		DisplayID:   "existing",
		Title:       "収集タイトル",
		Artist:      "Artist",
		GenreID:     1,
		OfficialIdx: "EXISTING",
		IsWorldsEnd: 0,
	})
	for i := range 3500 {
		records = append(records, additionalSongRecordForUpsert{
			DisplayID:   fmt.Sprintf("additional-%04d", i),
			Title:       fmt.Sprintf("Additional %04d", i),
			Artist:      "Artist",
			GenreID:     1,
			OfficialIdx: fmt.Sprintf("ADDITIONAL-%04d", i),
			IsWorldsEnd: 0,
		})
	}
	consolidator := &AdditionalSongsConsolidator{workspace: workspace}

	// When
	err = consolidator.bulkUpsertSongs(ctx, records)

	// Then
	require.NoError(t, err)
	var count int
	require.NoError(t, workspace.DB().GetContext(ctx, &count, `SELECT COUNT(*) FROM songs`))
	assert.Equal(t, 3501, count)
	var title, releasedAt, jacket string
	var bpm int
	require.NoError(t, workspace.DB().QueryRowxContext(ctx, `SELECT title, bpm, released_at, jacket FROM songs WHERE official_idx = 'EXISTING'`).Scan(&title, &bpm, &releasedAt, &jacket))
	assert.Equal(t, "収集タイトル", title)
	assert.Equal(t, 180, bpm)
	assert.Equal(t, "2024-01-01", releasedAt)
	assert.Equal(t, "manual.jpg", jacket)
}

func TestAdditionalSongsConsolidator_BulkUpsertCharts_未設定ノーツを保持する(t *testing.T) {
	// Given
	ctx := context.Background()
	workspace, err := songchart.NewSongChartWorkspace(ctx, songchart.Config{Genres: songcharttest.Genres(), Difficulties: songcharttest.Difficulties(), DSN: "file:" + t.Name() + "?mode=memory&cache=shared&_pragma=foreign_keys(ON)"})
	require.NoError(t, err)
	defer workspace.Close()
	_, err = workspace.DB().ExecContext(ctx, `
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_worldsend, is_deleted)
		VALUES (1, 'song-1', 'Song', 'Artist', 1, 'SONG-1', 0, 0);
		INSERT INTO charts (song_id, difficulty_id, const, is_const_unknown, notes)
		VALUES (1, 1, 4.0, 0, 100)
	`)
	require.NoError(t, err)
	consolidator := &AdditionalSongsConsolidator{workspace: workspace}

	// When
	err = consolidator.bulkUpsertCharts(ctx, []additionalChartRecordForUpsert{{
		SongID:         1,
		DifficultyID:   1,
		Const:          5.0,
		IsConstUnknown: 0,
	}})

	// Then
	require.NoError(t, err)
	var gotConst float64
	var gotNotes *int
	require.NoError(t, workspace.DB().QueryRowxContext(ctx, `SELECT const, notes FROM charts WHERE song_id = 1 AND difficulty_id = 1`).Scan(&gotConst, &gotNotes))
	assert.Equal(t, 5.0, gotConst)
	require.NotNil(t, gotNotes)
	assert.Equal(t, 100, *gotNotes)
}
