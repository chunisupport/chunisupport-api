package repository

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionRepository_FindLatest(t *testing.T) {
	db := newVersionRepositoryTestDB(t)
	_, err := db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES
		(101, 'CHUNITHM A', 'A', '2029-01-01'),
		(102, 'CHUNITHM B', 'B', '2030-01-01'),
		(103, 'CHUNITHM C', 'C', '2030-01-01')`)
	require.NoError(t, err)
	repo := NewVersionRepository(db)

	latest, err := repo.FindLatest(context.Background(), db)

	require.NoError(t, err)
	assert.Equal(t, 103, latest.ID)
}

func TestVersionRepository_ExistsSongInRange(t *testing.T) {
	db := newVersionRepositoryTestDB(t)
	seedSongs(t, db, 1, 2, 3)
	_, err := db.Exec(`UPDATE songs SET released_at = CASE id WHEN 2 THEN '2025-01-01' WHEN 3 THEN '2026-01-01' END`)
	require.NoError(t, err)
	repo := NewVersionRepository(db)
	ctx := context.Background()

	tests := []struct {
		name string
		from time.Time
		to   *time.Time
		want bool
	}{
		{name: "下端を含む", from: repositoryTestDate(2025, 1, 1), to: new(repositoryTestDate(2025, 1, 2)), want: true},
		{name: "上端を含まない", from: repositoryTestDate(2025, 1, 2), to: new(repositoryTestDate(2026, 1, 1)), want: false},
		{name: "上限なし", from: repositoryTestDate(2026, 1, 1), want: true},
		{name: "NULLは対象外", from: repositoryTestDate(2027, 1, 1), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.ExistsSongInRange(ctx, db, tt.from, tt.to)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestVersionRepository_CRUD(t *testing.T) {
	db := newVersionRepositoryTestDB(t)
	repo := NewVersionRepository(db)
	ctx := context.Background()
	version, err := entity.NewVersion("CHUNITHM TEST", "TEST", repositoryTestDate(2025, 1, 1))
	require.NoError(t, err)

	created, err := repo.Create(ctx, db, version)
	require.NoError(t, err)
	created.Name = "CHUNITHM VERSE II"
	created.ShortName = "VRS2"
	require.NoError(t, repo.Save(ctx, db, created))
	found, err := repo.FindByID(ctx, db, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "CHUNITHM VERSE II", found.Name)
	assert.Equal(t, "VRS2", found.ShortName)
	require.NoError(t, repo.Delete(ctx, db, created.ID))
	_, err = repo.FindByID(ctx, db, created.ID)
	assert.ErrorIs(t, err, domainrepo.ErrVersionNotFound)
	assert.ErrorIs(t, repo.Delete(ctx, db, created.ID), domainrepo.ErrVersionNotFound)
}

func newVersionRepositoryTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	return mysqltest.NewDatabase(t, "")
}

func repositoryTestDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestVersionRepository_バージョン名の重複でIDを消費しない(t *testing.T) {
	db := newVersionRepositoryTestDB(t)
	repo := NewVersionRepository(db)
	ctx := t.Context()
	release := repositoryTestDate(2099, 1, 1)
	first, err := entity.NewVersion("CHUNITHM Test Alpha", "TALPHA", release)
	require.NoError(t, err)
	first, err = repo.Create(ctx, db, first)
	require.NoError(t, err)

	for _, names := range [][2]string{
		{"CHUNITHM Test Alpha", "TBETA"},
		{"CHUNITHM Test Beta", "TALPHA"},
	} {
		conflict, err := entity.NewVersion(names[0], names[1], release.AddDate(0, 0, 1))
		require.NoError(t, err)
		_, err = repo.Create(ctx, db, conflict)
		require.ErrorIs(t, err, domainrepo.ErrVersionConflict)
	}

	second, err := entity.NewVersion("CHUNITHM Test Beta", "TBETA", release.AddDate(0, 0, 1))
	require.NoError(t, err)
	second, err = repo.Create(ctx, db, second)
	require.NoError(t, err)
	assert.Equal(t, first.ID+1, second.ID)

	require.NoError(t, second.Rename(second.Name, first.ShortName))
	require.ErrorIs(t, repo.Save(ctx, db, second), domainrepo.ErrVersionConflict)
}
