package masterdata

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// TestCache_MasterDataMastersWithoutVersions_古い状態でもバージョンをDBから読まない は、
// バージョンDBの障害中でもメモリ上のマスタだけで応答でき、全マスタの取得では従来どおり復旧することを保証します。
func TestCache_MasterDataMastersWithoutVersions_古い状態でもバージョンをDBから読まない(t *testing.T) {
	// Given: 接続を使い回さないDBを用意し、閉じられた接続の数をDB読取の回数として数える。
	db, err := sqlx.Open("sqlite", filepath.Join(t.TempDir(), "versions.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	db.SetMaxIdleConns(0)
	_, err = db.Exec(`CREATE TABLE versions (id INTEGER PRIMARY KEY, name TEXT NOT NULL, short_name TEXT NOT NULL, released_at DATETIME NOT NULL)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES (1, 'CHUNITHM VERSE', 'VRS', '2025-01-01 00:00:00')`)
	require.NoError(t, err)
	genres := map[string]master.Genre{"ORIGINAL": {ID: 1, Name: "ORIGINAL"}}
	cache := &Cache{
		db:              db,
		now:             func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		allVersions:     map[string]Version{},
		allVersionsByID: map[int]Version{},
		versionsStale:   true,
		Genres:          genres,
	}
	closedBefore := db.Stats().MaxIdleClosed

	// When
	withoutVersions := cache.MasterDataMastersWithoutVersions()
	closedWithoutVersions := db.Stats().MaxIdleClosed
	withVersions := cache.MasterDataMasters()
	closedWithVersions := db.Stats().MaxIdleClosed

	// Then
	assert.Equal(t, genres, withoutVersions.Genres)
	assert.Empty(t, withoutVersions.Versions)
	assert.Equal(t, closedBefore, closedWithoutVersions)
	assert.Equal(t, genres, withVersions.Genres)
	assert.Contains(t, withVersions.Versions, 1)
	assert.Equal(t, closedBefore+1, closedWithVersions)
}
