package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestCourseRepository_FindTracks_公開取得では削除済み楽曲を除外する(t *testing.T) {
	db, err := sqlx.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE course_tracks (course_id INTEGER, track_no INTEGER, selection_type TEXT, filter BLOB);
		CREATE TABLE course_track_charts (course_id INTEGER, track_no INTEGER, chart_id INTEGER);
		CREATE TABLE course_track_worldsend_charts (course_id INTEGER, track_no INTEGER, worldsend_chart_id INTEGER);
		CREATE TABLE charts (id INTEGER, song_id INTEGER, difficulty_id INTEGER);
		CREATE TABLE worldsend_charts (id INTEGER, song_id INTEGER);
		CREATE TABLE songs (id INTEGER, display_id TEXT, is_deleted BOOLEAN, is_worldsend BOOLEAN);
		CREATE TABLE difficulties (id INTEGER, name TEXT);
		INSERT INTO course_tracks VALUES (1, 1, 'FIXED', NULL);
		INSERT INTO course_track_charts VALUES (1, 1, 10), (1, 1, 11);
		INSERT INTO charts VALUES (10, 100, 1), (11, 101, 1);
		INSERT INTO songs VALUES (100, 'active-song', FALSE, FALSE), (101, 'deleted-song', TRUE, FALSE);
		INSERT INTO difficulties VALUES (1, 'BASIC');
	`)
	require.NoError(t, err)

	repo := NewCourseRepository(db)

	publicTracks, err := repo.FindTracks(context.Background(), db, []int{1}, false)
	require.NoError(t, err)
	require.Len(t, publicTracks[1], 1)
	assert.Equal(t, "active-song", publicTracks[1][0].Charts[0].SongID)

	internalTracks, err := repo.FindTracks(context.Background(), db, []int{1}, true)
	require.NoError(t, err)
	require.Len(t, internalTracks[1], 1)
	assert.ElementsMatch(t, []entity.CourseChartRef{
		{SongID: "active-song", Difficulty: "BASIC"},
		{SongID: "deleted-song", Difficulty: "BASIC"},
	}, internalTracks[1][0].Charts)
}
