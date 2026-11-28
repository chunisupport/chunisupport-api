package repository

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type observedVersionRepository struct {
	domainrepo.VersionRepository
	lockStarted chan struct{}
}

func (r observedVersionRepository) ExistsSongInRange(ctx context.Context, exec domainrepo.Executor, from time.Time, to *time.Time) (bool, error) {
	close(r.lockStarted)
	return r.VersionRepository.ExistsSongInRange(ctx, exec, from, to)
}

func TestVersionDeleteMySQL_同期中の楽曲が確定するまで削除判定を待つ(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	repo := observedVersionRepository{VersionRepository: NewVersionRepository(db), lockStarted: make(chan struct{})}
	release := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	version, err := entity.NewVersion("CHUNITHM Lock Test", "LT", release)
	require.NoError(t, err)
	version, err = repo.Create(ctx, db, version)
	require.NoError(t, err)

	tx, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO songs (display_id, title, artist, genre_id, official_idx, released_at, is_worldsend, is_deleted)
		VALUES ('song000000000001', 'Lock Test', 'Artist', 1, '123', ?, FALSE, FALSE)
	`, release)
	require.NoError(t, err)

	uc := usecase.NewVersionUsecase(repo, nil, transaction.NewTransactionManager(db), db)
	result := make(chan error, 1)
	go func() {
		result <- uc.Delete(ctx, version.ID)
	}()
	select {
	case <-repo.lockStarted:
	case err := <-result:
		require.FailNow(t, "カタログのロック取得前に削除処理が終了しました", "%v", err)
	case <-ctx.Done():
		require.NoError(t, ctx.Err())
	}
	select {
	case err := <-result:
		require.FailNow(t, "楽曲同期のコミット前に削除処理が終了しました", "%v", err)
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, TouchSongCatalogRevision(ctx, tx))
	require.NoError(t, tx.Commit())
	select {
	case err := <-result:
		assert.ErrorIs(t, err, usecase.ErrVersionInUse)
	case <-ctx.Done():
		require.NoError(t, ctx.Err())
	}
}
