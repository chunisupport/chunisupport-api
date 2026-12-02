package repository

import (
	"context"
	"database/sql"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/masterfingerprint"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerLockedSongRepositoryWrapsPersistenceErrors(t *testing.T) {
	tests := []struct {
		name string
		act  func(context.Context) error
	}{
		{
			name: "未解禁楽曲一覧取得の永続化エラーはドメイン定義エラーになる",
			act: func(ctx context.Context) error {
				repo := &PlayerLockedSongRepository{}
				_, err := repo.ListByPlayerID(ctx, closedDatabaseExecutor(t), 1)
				return err
			},
		},
		{
			name: "未解禁楽曲作成の永続化エラーはドメイン定義エラーになる",
			act: func(ctx context.Context) error {
				repo := &PlayerLockedSongRepository{}
				return repo.Create(ctx, closedDatabaseExecutor(t), &entity.PlayerLockedSong{
					PlayerID: 1,
					SongID:   1,
					IsUltima: true,
				})
			},
		},
		{
			name: "未解禁楽曲削除の永続化エラーはドメイン定義エラーになる",
			act: func(ctx context.Context) error {
				repo := &PlayerLockedSongRepository{}
				return repo.Delete(ctx, closedDatabaseExecutor(t), 1, 1, true)
			},
		},
		{
			name: "未解禁楽曲表示用一覧取得の永続化エラーはドメイン定義エラーになる",
			act: func(ctx context.Context) error {
				queryService := &PlayerLockedSongQueryService{}
				_, err := queryService.ListWithSongDisplayIDAndTitleByPlayerID(ctx, closedDatabaseExecutor(t), 1)
				return err
			},
		},
		{
			name: "楽曲ID解決の永続化エラーはドメイン定義エラーになる",
			act: func(ctx context.Context) error {
				resolver := &PlayerSongIDResolver{}
				_, err := resolver.ResolveSongIDByDisplayID(ctx, closedDatabaseExecutor(t), "0000000000000001")
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given

			// When
			err := tt.act(context.Background())

			// Then
			require.Error(t, err)
			assert.ErrorIs(t, err, domainrepo.ErrRepositoryOperationFailed)
			assert.NotErrorIs(t, err, sql.ErrConnDone)
		})
	}
}

func TestPlayerLockedSongRepositoryListByPlayerID(t *testing.T) {
	// Given
	repo := &PlayerLockedSongRepository{}
	db := mysqltest.NewDatabase(t, "")
	seedPlayers(t, db, 1, 2)
	seedSongs(t, db, 10, 20, 30)
	_, err := db.Exec(`
		INSERT INTO player_locked_songs (player_id, song_id, is_ultima)
		VALUES
			(1, 20, FALSE),
			(1, 10, TRUE),
			(2, 30, FALSE)
	`)
	require.NoError(t, err)

	// When
	got, err := repo.ListByPlayerID(context.Background(), db, 1)

	// Then
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, 1, got[0].PlayerID)
	assert.Equal(t, 10, got[0].SongID)
	assert.True(t, got[0].IsUltima)
	assert.Equal(t, 1, got[1].PlayerID)
	assert.Equal(t, 20, got[1].SongID)
	assert.False(t, got[1].IsUltima)
}

func TestResolveSongIDByDisplayIDReturnsNilWhenNoRows(t *testing.T) {
	// Given
	resolver := &PlayerSongIDResolver{}
	db := mysqltest.NewDatabase(t, "")

	// When
	id, err := resolver.ResolveSongIDByDisplayID(context.Background(), db, "0000000000000001")

	// Then
	require.NoError(t, err)
	assert.Nil(t, id)
}

func closedDatabaseExecutor(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("mysql", "")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return db
}

func TestPlayerLockedSongRepositoryDeleteBySongID_影響するプレイヤーの再計算済み記録を無効にする(t *testing.T) {
	// Given
	db := setupTestDB(t)
	fingerprint := masterfingerprint.Compute([]byte("master")).String()
	for _, id := range []int{1, 2} {
		seedPlayerForBatchList(t, db, id, fingerprint)
	}
	seedSongs(t, db, 10, 20)
	_, err := db.Exec(`INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES (1, 10, FALSE), (2, 20, FALSE)`)
	require.NoError(t, err)

	// When
	err = (&PlayerLockedSongRepository{}).DeleteBySongID(context.Background(), db, 10)

	// Then
	require.NoError(t, err)
	var fingerprints []sql.NullString
	require.NoError(t, db.Select(&fingerprints, `SELECT recalculated_master_fingerprint FROM players ORDER BY id`))
	assert.Equal(t, []sql.NullString{{}, {String: fingerprint, Valid: true}}, fingerprints)
	var remaining []int
	require.NoError(t, db.Select(&remaining, `SELECT song_id FROM player_locked_songs ORDER BY song_id`))
	assert.Equal(t, []int{20}, remaining)
}
