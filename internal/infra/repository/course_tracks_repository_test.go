package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCourseRepository_FindTracks_公開取得では削除済み楽曲を除外する(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	seedCourses(t, db, 1)
	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, genre_id, official_idx, is_deleted) VALUES
			(100, 'active-song', '通常楽曲', '作者', 1, '100', FALSE),
			(101, 'deleted-song', '削除楽曲', '作者', 1, '101', TRUE);
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (10, 100, 1, 3.0), (11, 101, 1, 3.5);
		INSERT INTO course_tracks (course_id, track_no, selection_type) VALUES (1, 1, 'FIXED');
		INSERT INTO course_track_charts (course_id, track_no, chart_id) VALUES (1, 1, 10), (1, 1, 11);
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
