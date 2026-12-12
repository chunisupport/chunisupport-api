package repository

import (
	"context"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSongBatchDatasourceRepository_FindAll_初期状態は全データソースが有効で取得先が未設定(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	repo := NewSongBatchDatasourceRepository(db)

	// When
	datasources, err := repo.FindAll(context.Background())

	// Then
	require.NoError(t, err)
	require.Len(t, datasources, len(songbatch.SupportedDataSources()))
	for i, sourceType := range songbatch.SupportedDataSources() {
		assert.Equal(t, sourceType, datasources[i].Type)
		assert.True(t, datasources[i].Enabled)
		assert.Empty(t, datasources[i].Location)
		assert.Nil(t, datasources[i].UpdatedByUserID)
	}
}

func TestSongBatchDatasourceRepository_FindAll_行が欠けていれば専用エラーを返す(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec(`DELETE FROM song_batch_datasources WHERE source_type = 'mainframe'`)
	require.NoError(t, err)
	repo := NewSongBatchDatasourceRepository(db)

	// When
	_, err = repo.FindAll(context.Background())

	// Then
	assert.ErrorIs(t, err, domainrepo.ErrSongBatchDatasourceNotFound)
}

func TestSongBatchDatasourceRepository_Save(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 10)
	repo := NewSongBatchDatasourceRepository(db)
	datasources, err := repo.FindAll(context.Background())
	require.NoError(t, err)
	mainframe := datasources[3]
	require.Equal(t, songbatch.DataSourceMainframe, mainframe.Type)
	updatedAt := time.Date(2026, 12, 7, 1, 2, 3, 456000000, time.UTC)
	require.NoError(t, mainframe.Update(false, "new-sheet-id", 10, updatedAt))

	// When
	err = repo.Save(context.Background(), mainframe)

	// Then
	require.NoError(t, err)
	saved, err := repo.FindAll(context.Background())
	require.NoError(t, err)
	assert.Equal(t, mainframe, saved[3])
}

func TestSongBatchDatasourceRepository_Save_取得先が未設定でも追加楽曲を無効化できる(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 10)
	repo := NewSongBatchDatasourceRepository(db)
	ctx := context.Background()
	datasources, err := repo.FindAll(ctx)
	require.NoError(t, err)
	additionalSongs := datasources[1]
	require.Equal(t, songbatch.DataSourceAdditionalSongs, additionalSongs.Type)
	require.NoError(t, additionalSongs.Update(false, "", 10, time.Now().UTC().Truncate(time.Microsecond)))

	require.NoError(t, repo.Save(ctx, additionalSongs))

	saved, err := repo.FindAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, additionalSongs, saved[1])
	_, err = db.ExecContext(ctx, `UPDATE song_batch_datasources SET enabled = FALSE WHERE source_type = 'official'`)
	assert.Error(t, err)
}

func TestSongBatchDatasourceRepository_Save_行が存在しない場合は専用エラーを返す(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")
	repo := NewSongBatchDatasourceRepository(db)
	datasources, err := repo.FindAll(context.Background())
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM song_batch_datasources WHERE source_type = 'official'`)
	require.NoError(t, err)

	// When
	err = repo.Save(context.Background(), datasources[0])

	// Then
	assert.ErrorIs(t, err, domainrepo.ErrSongBatchDatasourceNotFound)
}

func TestSongBatchDatasourceRepository_FindByType(t *testing.T) {
	// Given: 手動SQLで mainframe の取得先に末尾空白つきURLを入れてしまった
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec(`UPDATE song_batch_datasources SET location = 'https://example.com/a.json ' WHERE source_type = 'mainframe'`)
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM song_batch_datasources WHERE source_type = 'otoge_db'`)
	require.NoError(t, err)
	repo := NewSongBatchDatasourceRepository(db)
	ctx := context.Background()

	t.Run("他の行が壊れていても対象の行を返す", func(t *testing.T) {
		datasource, err := repo.FindByType(ctx, songbatch.DataSourceSt1027)

		require.NoError(t, err)
		assert.Equal(t, songbatch.DataSourceSt1027, datasource.Type)
		assert.True(t, datasource.Enabled)
	})
	t.Run("対象の行が壊れていれば入力の検証エラーと区別できる専用エラーを返す", func(t *testing.T) {
		_, err := repo.FindByType(ctx, songbatch.DataSourceMainframe)

		assert.ErrorIs(t, err, domainrepo.ErrSongBatchDatasourceCorrupted)
	})
	t.Run("行がなければ専用エラーを返す", func(t *testing.T) {
		_, err := repo.FindByType(ctx, songbatch.DataSourceOtogeDb)

		assert.ErrorIs(t, err, domainrepo.ErrSongBatchDatasourceNotFound)
	})
}
