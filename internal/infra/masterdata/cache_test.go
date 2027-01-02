package masterdata

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/gamedate"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestCache_GetAccountTypeNameByID(t *testing.T) {
	tests := []struct {
		name     string
		cache    *Cache
		id       int
		expected string
	}{
		{
			name: "正常系: 存在するIDの場合は名前を返す",
			cache: &Cache{
				AccountTypes: map[string]master.AccountType{
					"PLAYER": {ID: 1, Name: "PLAYER"},
					"EDITOR": {ID: 2, Name: "EDITOR"},
					"ADMIN":  {ID: 3, Name: "ADMIN"},
				},
			},
			id:       1,
			expected: "PLAYER",
		},
		{
			name: "異常系: 存在しないIDの場合はUNKNOWNを返す",
			cache: &Cache{
				AccountTypes: map[string]master.AccountType{
					"PLAYER": {ID: 1, Name: "PLAYER"},
				},
			},
			id:       999,
			expected: "UNKNOWN",
		},
		{
			name:     "異常系: キャッシュがnilの場合はUNKNOWNを返す",
			cache:    nil,
			id:       1,
			expected: "UNKNOWN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.cache.GetAccountTypeNameByID(tt.id)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCache_GetClassEmblemNameByID(t *testing.T) {
	tests := []struct {
		name     string
		cache    *Cache
		id       int
		expected string
	}{
		{
			name: "正常系: 存在するIDの場合は名前を返す",
			cache: &Cache{
				ClassEmblems: map[string]master.ClassEmblem{
					"Bronze": {ID: 1, Name: "Bronze"},
					"Silver": {ID: 2, Name: "Silver"},
				},
			},
			id:       1,
			expected: "Bronze",
		},
		{
			name: "異常系: 存在しないIDの場合は空文字を返す",
			cache: &Cache{
				ClassEmblems: map[string]master.ClassEmblem{
					"Bronze": {ID: 1, Name: "Bronze"},
				},
			},
			id:       999,
			expected: "",
		},
		{
			name:     "異常系: キャッシュがnilの場合は空文字を返す",
			cache:    nil,
			id:       1,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.cache.GetClassEmblemNameByID(tt.id)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCache_GetClassEmblemBaseNameByID(t *testing.T) {
	tests := []struct {
		name     string
		cache    *Cache
		id       int
		expected string
	}{
		{
			name: "正常系: 存在するIDの場合は名前を返す",
			cache: &Cache{
				ClassEmblemBases: map[string]master.ClassEmblemBase{
					"I":   {ID: 1, Name: "I"},
					"II":  {ID: 2, Name: "II"},
					"III": {ID: 3, Name: "III"},
				},
			},
			id:       2,
			expected: "II",
		},
		{
			name: "異常系: 存在しないIDの場合は空文字を返す",
			cache: &Cache{
				ClassEmblemBases: map[string]master.ClassEmblemBase{
					"I": {ID: 1, Name: "I"},
				},
			},
			id:       999,
			expected: "",
		},
		{
			name:     "異常系: キャッシュがnilの場合は空文字を返す",
			cache:    nil,
			id:       1,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.cache.GetClassEmblemBaseNameByID(tt.id)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCache_GetPossessionNameByID(t *testing.T) {
	tests := []struct {
		name     string
		cache    *Cache
		id       int
		expected string
	}{
		{
			name: "正常系: 存在するIDの場合は名前を返す",
			cache: &Cache{
				Possessions: map[string]master.Possession{
					"normal":  {ID: 1, Name: "normal"},
					"rainbow": {ID: 5, Name: "rainbow"},
				},
			},
			id:       5,
			expected: "rainbow",
		},
		{
			name:     "異常系: 存在しないIDの場合はnormalを返す",
			cache:    &Cache{Possessions: map[string]master.Possession{"normal": {ID: 1, Name: "normal"}}},
			id:       999,
			expected: "normal",
		},
		{
			name:     "異常系: キャッシュがnilの場合はnormalを返す",
			cache:    nil,
			id:       1,
			expected: "normal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.cache.GetPossessionNameByID(tt.id)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPreload_AchievementTypesUsesCodeColumn(t *testing.T) {
	const achievementTypeID = 8
	const achievementCode = "overpower_percent"
	db := mysqltest.NewDatabase(t, "")

	cache, err := Preload(context.Background(), db)

	require.NoError(t, err)
	require.NotNil(t, cache)
	achievementType, ok := cache.AchievementTypes[achievementCode]
	require.True(t, ok)
	assert.Equal(t, achievementTypeID, achievementType.ID)
	assert.Equal(t, achievementCode, achievementType.Name)
	assert.Equal(t, achievementCode, cache.AchievementTypesByID[achievementTypeID])
	possession, ok := cache.Possessions["normal"]
	require.True(t, ok)
	assert.Equal(t, 1, possession.ID)

	goalMasters := cache.GoalMasters()
	require.NotNil(t, goalMasters)
	assert.Equal(t, achievementCode, goalMasters.AchievementTypesByID[achievementTypeID])
}

func TestPreload_ジャンルとバージョンの超ショート名を読み込む(t *testing.T) {
	// Given
	db := mysqltest.NewDatabase(t, "")

	// When
	cache, err := Preload(context.Background(), db)

	// Then
	require.NoError(t, err)
	assert.Equal(t, "P&A", cache.Genres["POPS & ANIME"].ShortName)
	masterDataMasters := cache.MasterDataMasters()
	require.NotNil(t, masterDataMasters)
	assert.Equal(t, "P&A", masterDataMasters.Genres["POPS & ANIME"].ShortName)
	assert.Equal(t, "VRS", masterDataMasters.Versions[19].ShortName)
	goalMasters := cache.GoalMasters()
	require.NotNil(t, goalMasters)
	assert.Equal(t, "VRS", goalMasters.VersionsByID[19].ShortName)
}

func TestPreload_ExcludesFutureVersions(t *testing.T) {
	// Given: 3種類のバージョン（過去バージョン・当日リリースのバージョン・未リリースのバージョン）を投入
	// 当日はCHUNITHM日付（日本時間7時切り替え）に合わせる。暦日の0時を基準にすると、7時前の実行で当日リリースのバージョンが未公開になる。
	today := gamedate.Today(time.Now())
	pastDate := today.AddDate(0, 0, -1)
	futureDate := today.AddDate(0, 0, 1)

	db := mysqltest.NewDatabase(t, "")
	insertVersionRows(t, db, pastDate, today, futureDate)

	// When
	cache, err := Preload(context.Background(), db)

	// Then: 未リリースのバージョンがキャッシュに含まれていないことを確認
	require.NoError(t, err)
	require.NotNil(t, cache)

	_, pastByIDOK := cache.VersionsByID[101]
	assert.True(t, pastByIDOK, "過去バージョンは VersionsByID に含まれるべき")
	_, todayByIDOK := cache.VersionsByID[102]
	assert.True(t, todayByIDOK, "当日リリースのバージョンは VersionsByID に含まれるべき")
	_, futureByIDOK := cache.VersionsByID[103]
	assert.False(t, futureByIDOK, "未リリースのバージョンは VersionsByID に含まれるべき")

	// MasterDataMasters でも未リリースのバージョンが除外されていることを確認
	masterDataMasters := cache.MasterDataMasters()
	require.NotNil(t, masterDataMasters)
	_, masterPastOK := masterDataMasters.Versions[101]
	assert.True(t, masterPastOK, "過去バージョンは MasterDataMasters.Versions に含まれるべき")
	_, masterTodayOK := masterDataMasters.Versions[102]
	assert.True(t, masterTodayOK, "当日リリースのバージョンは MasterDataMasters.Versions に含まれるべき")
	_, masterFutureOK := masterDataMasters.Versions[103]
	assert.False(t, masterFutureOK, "未リリースのバージョンは MasterDataMasters.Versions に含まれるべき")

	// GoalMasters でも未リリースのバージョンが除外されていることを確認
	goalMasters := cache.GoalMasters()
	require.NotNil(t, goalMasters)
	_, goalPastOK := goalMasters.VersionsByID[101]
	assert.True(t, goalPastOK, "過去バージョンは GoalMasters.VersionsByID に含まれるべき")
	_, goalTodayOK := goalMasters.VersionsByID[102]
	assert.True(t, goalTodayOK, "当日リリースのバージョンは GoalMasters.VersionsByID に含まれるべき")
	_, goalFutureOK := goalMasters.VersionsByID[103]
	assert.False(t, goalFutureOK, "未リリースのバージョンは GoalMasters.VersionsByID に含まれるべき")
}

func TestCache_PublicVersionsByID_稼働日のJST7時で未公開バージョンを切り替える(t *testing.T) {
	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	future := Version{ID: 2, Name: "CHUNITHM FUTURE", ReleasedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}
	tests := []struct {
		name    string
		now     time.Time
		wantPub bool
	}{
		{
			name:    "稼働日の06時59分59秒は未公開",
			now:     time.Date(2026, 1, 2, 6, 59, 59, 0, jst),
			wantPub: false,
		},
		{
			name:    "稼働日の07時00分00秒から公開",
			now:     time.Date(2026, 1, 2, 7, 0, 0, 0, jst),
			wantPub: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := &Cache{
				now: func() time.Time { return tt.now },
				allVersions: map[string]Version{
					future.Name: future,
				},
				allVersionsByID: map[int]Version{int(future.ID): future},
			}

			_, published := cache.PublicVersionsByID()[2]
			assert.Equal(t, tt.wantPub, published)
			assert.Contains(t, cache.AdminVersions(), 2)
		})
	}
}

func TestCache_PublicVersionsByID_古い状態ならDBから再読込する(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	cache := &Cache{db: db, now: time.Now, allVersions: map[string]Version{}, allVersionsByID: map[int]Version{}, versionsStale: true}

	versions := cache.PublicVersionsByID()

	require.Contains(t, versions, 19)
	assert.Equal(t, "CHUNITHM VERSE", versions[19].Name)
	assert.Equal(t, "VRS", versions[19].ShortName)
	assert.False(t, cache.versionsStale)
}

// TestCache_PublicVersionsByID_stale再読込失敗時は旧値を保持し回復後に新バージョンが見える は、
// 再読込失敗時に旧スナップショットを維持し、staleを保持したまま次回回復できることを公開メソッドの返却値で保証します。
// 失敗時の空値上書き（旧バージョンが見えなくなる不具合）と失敗時のstale解除（回復後に新バージョンが見えなくなる不具合）をどちらも検知します。
func TestCache_PublicVersionsByID_stale再読込失敗時は旧値を保持し回復後に新バージョンが見える(t *testing.T) {
	// Given: 公開済みの旧バージョンID1だけを持つDBと、そのスナップショットを持つキャッシュを用意する。
	// 時刻は固定し、実時計やsleepは使わない。判定は返却値で行う。
	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	fixedNow := time.Date(2026, 1, 2, 7, 0, 0, 0, jst)
	releasedOld := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	releasedNew := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec(`DELETE FROM versions`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES (?, ?, ?, ?)`, 1, "CHUNITHM VERSE", "VRS", releasedOld)
	require.NoError(t, err)
	oldVersion := Version{ID: 1, Name: "CHUNITHM VERSE", ShortName: "VRS", ReleasedAt: releasedOld}
	cache := &Cache{
		db:              db,
		now:             func() time.Time { return fixedNow },
		allVersions:     map[string]Version{oldVersion.Name: oldVersion},
		allVersionsByID: map[int]Version{int(oldVersion.ID): oldVersion},
		VersionsByID:    map[int]Version{int(oldVersion.ID): oldVersion},
	}
	got := cache.PublicVersionsByID()
	require.Contains(t, got, 1)
	require.Equal(t, "CHUNITHM VERSE", got[1].Name)

	// When: DB障害を起こしてstale化し、公開メソッドから再読込させる。
	// 基点にMarkVersionsStale相当の公開メソッドは無いため、既存成功テストと同様にstale化を直接表す。
	_, err = db.Exec(`RENAME TABLE versions TO unavailable_versions`)
	require.NoError(t, err)
	cache.versionsStale = true
	failed := cache.PublicVersionsByID()

	// Then: 再読込に失敗しても旧スナップショットが維持される。空値上書きの不具合ではここが空になる。
	require.Contains(t, failed, 1)
	assert.Equal(t, "CHUNITHM VERSE", failed[1].Name)
	assert.Equal(t, "VRS", failed[1].ShortName)
	assert.NotContains(t, failed, 2)
	assert.Len(t, failed, 1)

	// When: DBを復旧して新バージョンID2を追加し、次回参照で再読込させる。
	_, err = db.Exec(`RENAME TABLE unavailable_versions TO versions`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES (?, ?, ?, ?)`, 2, "CHUNITHM NEW", "NEW", releasedNew)
	require.NoError(t, err)
	recovered := cache.PublicVersionsByID()

	// Then: staleが保持されていたため再読込され、新旧両バージョンが見える。失敗時にstale解除する不具合ではID2が見えない。
	require.Contains(t, recovered, 1)
	require.Contains(t, recovered, 2)
	assert.Equal(t, "CHUNITHM VERSE", recovered[1].Name)
	assert.Equal(t, "VRS", recovered[1].ShortName)
	assert.Equal(t, "CHUNITHM NEW", recovered[2].Name)
	assert.Equal(t, "NEW", recovered[2].ShortName)
}

// TestCache_PublicVersionsByID_並行参照が重なっても復旧時のDB読取は1回で済む は、
// 再読込の完了待ちだった参照が、復旧後に同じ内容を読み直さないことを保証します。
func TestCache_PublicVersionsByID_並行参照が重なっても復旧時のDB読取は1回で済む(t *testing.T) {
	// Given: 接続を使い回さないDBを用意し、閉じられた接続の数をDB読取の回数として数える。
	const readers = 10
	db, err := sqlx.Open("sqlite", filepath.Join(t.TempDir(), "versions.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	db.SetMaxIdleConns(0)
	_, err = db.Exec(`CREATE TABLE versions (id INTEGER PRIMARY KEY, name TEXT NOT NULL, short_name TEXT NOT NULL, released_at DATETIME NOT NULL)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES (1, 'CHUNITHM VERSE', 'VRS', '2025-01-01 00:00:00')`)
	require.NoError(t, err)
	cache := &Cache{
		db:              db,
		now:             func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		allVersions:     map[string]Version{},
		allVersionsByID: map[int]Version{},
		versionsStale:   true,
	}
	closedBefore := db.Stats().MaxIdleClosed

	// When: 再読込用ロックを保持したまま参照を始め、全員を待機させてから解放する。
	results := make([]map[int]Version, readers)
	var wg sync.WaitGroup
	cache.versionsReloadMu.Lock()
	for i := range readers {
		wg.Go(func() { results[i] = cache.PublicVersionsByID() })
	}
	time.Sleep(50 * time.Millisecond)
	cache.versionsReloadMu.Unlock()
	wg.Wait()

	// Then
	assert.Equal(t, int64(1), db.Stats().MaxIdleClosed-closedBefore)
	for _, versions := range results {
		assert.Contains(t, versions, 1)
	}
}

// TestCache_ReloadVersions_古い状態でなくてもDBから読み直す は、管理APIによる変更の反映が省略されないことを保証します。
func TestCache_ReloadVersions_古い状態でなくてもDBから読み直す(t *testing.T) {
	// Given
	db, err := sqlx.Open("sqlite", filepath.Join(t.TempDir(), "versions.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	_, err = db.Exec(`CREATE TABLE versions (id INTEGER PRIMARY KEY, name TEXT NOT NULL, short_name TEXT NOT NULL, released_at DATETIME NOT NULL)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES (1, 'CHUNITHM VERSE', 'VRS', '2025-01-01 00:00:00')`)
	require.NoError(t, err)
	cache := &Cache{db: db, now: time.Now, allVersions: map[string]Version{}, allVersionsByID: map[int]Version{}}

	// When
	err = cache.ReloadVersions(context.Background())

	// Then
	require.NoError(t, err)
	assert.Contains(t, cache.PublicVersionsByID(), 1)
}

func insertVersionRows(t *testing.T, db *sqlx.DB, pastDate, today, futureDate time.Time) {
	t.Helper()

	// 過去バージョン・当日リリースのバージョン・未リリースのバージョンのバージョンを投入
	versionStatements := []struct {
		id         int
		name       string
		releasedAt string
	}{
		{id: 101, name: "PAST_VER", releasedAt: pastDate.Format(time.DateOnly)},
		{id: 102, name: "TODAY_VER", releasedAt: today.Format(time.DateOnly)},
		{id: 103, name: "FUTURE_VER", releasedAt: futureDate.Format(time.DateOnly)},
	}

	for _, v := range versionStatements {
		_, err := db.Exec(`INSERT INTO versions (id, name, short_name, released_at) VALUES (?, ?, ?, ?)`, v.id, v.name, v.name, v.releasedAt)
		require.NoError(t, err)
	}
}
