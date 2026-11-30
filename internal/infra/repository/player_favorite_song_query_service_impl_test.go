package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerFavoriteSongQueryServiceWrapsPersistenceErrors(t *testing.T) {
	tests := []struct {
		name string
		act  func(context.Context) error
	}{
		{
			name: "お気に入り一覧取得の永続化エラーはドメイン定義エラーになる",
			act: func(ctx context.Context) error {
				qs := &PlayerFavoriteSongQueryService{}
				_, err := qs.ListWithSongDetailsByPlayerID(ctx, closedDatabaseExecutor(t), 1)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.act(context.Background())
			require.Error(t, err)
			assert.ErrorIs(t, err, domainrepo.ErrRepositoryOperationFailed)
			assert.NotErrorIs(t, err, sql.ErrConnDone)
		})
	}
}

func setupFavoriteSongQueryTestDB(t *testing.T) *sqlx.DB {
	db := mysqltest.NewDatabase(t, "")
	seedPlayers(t, db, 1, 2)

	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, jacket, is_worldsend, is_deleted, genre_id, official_idx) VALUES
			(10, '0000000000000001', '楽曲A', 'Artist1', 'jacket_a.jpg', 0, 0, 1, '10'),
			(20, '0000000000000002', '楽曲B', 'Artist2', 'jacket_b.jpg', 0, 0, 1, '20'),
			(30, '0000000000000003', '削除済み楽曲', 'Artist3', NULL, 0, 1, 1, '30'),
			(40, '0000000000000004', 'WORLDS END', 'Artist4', NULL, 1, 0, 1, '40');
		INSERT INTO player_favorite_songs (player_id, song_id, created_at) VALUES
			(1, 10, '2026-07-05 12:00:00'),
			(1, 20, '2026-07-04 12:00:00'),
			(1, 30, '2026-07-03 12:00:00'),
			(1, 40, '2026-07-02 12:00:00'),
			(2, 10, '2026-07-01 12:00:00');
	`)
	require.NoError(t, err)
	return db
}

func TestFavoriteSongQuery_JoinsSongDetails(t *testing.T) {
	db := setupFavoriteSongQueryTestDB(t)
	rows, err := (&PlayerFavoriteSongQueryService{}).ListWithSongDetailsByPlayerID(context.Background(), db, 1)
	require.NoError(t, err)
	require.Len(t, rows, 2)

	assert.Equal(t, "0000000000000001", rows[0].DisplayID)
	assert.Equal(t, "楽曲A", rows[0].Title)
	require.NotNil(t, rows[0].Jacket)
	assert.Equal(t, "jacket_a.jpg", *rows[0].Jacket)
	assert.Equal(t, time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC), rows[0].FavoritedAt)

	assert.Equal(t, "0000000000000002", rows[1].DisplayID)
	assert.Equal(t, "楽曲B", rows[1].Title)
	require.NotNil(t, rows[1].Jacket)
	assert.Equal(t, "jacket_b.jpg", *rows[1].Jacket)
}

func TestFavoriteSongQuery_EmptyForPlayerWithoutFavorites(t *testing.T) {
	db := setupFavoriteSongQueryTestDB(t)

	rows, err := (&PlayerFavoriteSongQueryService{}).ListWithSongDetailsByPlayerID(context.Background(), db, 3)
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestFavoriteSongQuery_ExcludesDeletedAndWorldsend(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	seedPlayers(t, db, 1, 2)

	_, err := db.Exec(`
		INSERT INTO songs (id, display_id, title, artist, jacket, is_worldsend, is_deleted, genre_id, official_idx) VALUES
			(10, 'D001', 'Deleted', '', NULL, 0, 1, 1, '10'),
			(20, 'W001', 'Worldsend', '', NULL, 1, 0, 1, '20'),
			(30, 'N001', 'Normal', '', NULL, 0, 0, 1, '30');
		INSERT INTO player_favorite_songs (player_id, song_id, created_at) VALUES
			(1, 10, '2026-07-05 12:00:00'),
			(1, 20, '2026-07-04 12:00:00'),
			(1, 30, '2026-07-03 12:00:00');
	`)
	require.NoError(t, err)

	// Only Normal song should be returned
	rows, err := (&PlayerFavoriteSongQueryService{}).ListWithSongDetailsByPlayerID(context.Background(), db, 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "N001", rows[0].DisplayID)
}
