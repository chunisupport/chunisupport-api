package repository

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername"
	"github.com/chunisupport/chunisupport-api/internal/utils"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestUserDataTransferRepositoryImportSnapshotCommitsAtomically(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)

	empty, err := repo.IsDestinationEmpty(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, empty)
	playerID, err := repo.ImportSnapshot(context.Background(), 1, snapshot)

	require.NoError(t, err)
	assert.Positive(t, playerID)
	var linkedID int
	require.NoError(t, db.Get(&linkedID, "SELECT player_id FROM users WHERE id = 1"))
	assert.Equal(t, playerID, linkedID)
	var playerCount int
	require.NoError(t, db.Get(&playerCount, "SELECT COUNT(*) FROM players WHERE user_id = 1"))
	assert.Equal(t, 1, playerCount)
}

func TestUserDataTransferRepositoryImportSnapshotPersistsOfficialOverpowerPercent(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	currentPercent := 98.76
	historyPercent := 98.12
	currentCollectedAt := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	snapshot.Player.OfficialOverpowerPercent = &currentPercent
	snapshot.Player.DataCollectedAt = &currentCollectedAt
	snapshot.MetricHistories = []entity.UserDataTransferMetricHistory{{
		OfficialRating:           17.20,
		OfficialOverpower:        12300.00,
		OfficialOverpowerPercent: &historyPercent,
		DataCollectedAt:          time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
	}}

	playerID, err := repo.ImportSnapshot(context.Background(), 1, snapshot)

	require.NoError(t, err)
	var storedCurrent float64
	require.NoError(t, db.Get(&storedCurrent, "SELECT official_overpower_percent FROM players WHERE id = ?", playerID))
	assert.Equal(t, currentPercent, storedCurrent)
	var storedHistory float64
	require.NoError(t, db.Get(&storedHistory, "SELECT official_overpower_percent FROM player_metric_histories WHERE player_id = ?", playerID))
	assert.Equal(t, historyPercent, storedHistory)
}

func TestUserDataTransferRepositoryImportSnapshotPersistsPossession(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	possessionName := "rainbow"
	snapshot.Player.PossessionName = &possessionName

	playerID, err := repo.ImportSnapshot(context.Background(), 1, snapshot)

	require.NoError(t, err)
	var storedPossessionID int
	require.NoError(t, db.Get(&storedPossessionID, "SELECT possession_id FROM players WHERE id = ?", playerID))
	assert.Equal(t, 5, storedPossessionID)
}

func TestUserDataTransferRepositoryImportSnapshotDefaultsMissingPossessionToNormal(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)

	playerID, err := repo.ImportSnapshot(context.Background(), 1, emptyTransferRepositorySnapshot(t))

	require.NoError(t, err)
	var storedPossessionID int
	require.NoError(t, db.Get(&storedPossessionID, "SELECT possession_id FROM players WHERE id = ?", playerID))
	assert.Equal(t, entity.DefaultPossessionID, storedPossessionID)
}

func TestUserDataTransferRepositoryExportSnapshotIncludesPossessionName(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	possessionName := "rainbow"
	snapshot.Player.PossessionName = &possessionName
	_, err = repo.ImportSnapshot(context.Background(), 1, snapshot)
	require.NoError(t, err)

	exported, err := repo.(*userDataTransferRepository).exportSnapshot(context.Background(), db, 1)

	require.NoError(t, err)
	require.NotNil(t, exported.Player.PossessionName)
	assert.Equal(t, "rainbow", *exported.Player.PossessionName)
}

func TestUserDataTransferRepositoryRoundTripsGoalGaugeStart(t *testing.T) {
	// Given: ゲージのスタート位置を持つ目標を含む移行データ
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO achievement_types (id, code) VALUES (8, 'overpower_percent')")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	snapshot.Goals.Ungrouped = []entity.UserDataTransferGoal{{
		Title:                       "OP達成率99.8%",
		AchievementType:             "overpower_percent",
		AchievementParams:           json.RawMessage(`{"total":99.8}`),
		Attributes:                  json.RawMessage(`{}`),
		GaugeStart:                  99.6,
		ApplyGaugeStartToPercentage: true,
		SortOrder:                   1,
		CreatedAt:                   time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
	}}

	// When: 取り込んだ後に書き出す
	_, err = repo.ImportSnapshot(context.Background(), 1, snapshot)
	require.NoError(t, err)
	exported, err := repo.(*userDataTransferRepository).exportSnapshot(context.Background(), db, 1)

	// Then: スタート位置と達成率への適用指定が列の対応を誤らずに保持される
	require.NoError(t, err)
	require.Len(t, exported.Goals.Ungrouped, 1)
	assert.Equal(t, 99.6, exported.Goals.Ungrouped[0].GaugeStart)
	assert.True(t, exported.Goals.Ungrouped[0].ApplyGaugeStartToPercentage)
	assert.Equal(t, uint16(1), exported.Goals.Ungrouped[0].SortOrder)
}

func TestUserDataTransferRepositoryImportSnapshotCreatesUnregisteredHonor(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO honor_types (id, name) VALUES (1, 'normal'), (2, 'sp')")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	imageURL := "https://example.com/honors/transfer.png"
	snapshot.Honors = []entity.UserDataTransferHonor{
		{
			Slot:       1,
			Name:       "移行元だけにある通常称号",
			TypeName:   "normal",
			EquippedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			Slot:       2,
			ImageURL:   &imageURL,
			Name:       "移行元だけにあるSP称号",
			TypeName:   "sp",
			EquippedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	playerID, err := repo.ImportSnapshot(context.Background(), 1, snapshot)

	require.NoError(t, err)
	var stored []struct {
		PlayerID int     `db:"player_id"`
		Slot     int     `db:"slot"`
		Name     string  `db:"name"`
		TypeName string  `db:"type_name"`
		ImageURL *string `db:"image_url"`
	}
	require.NoError(t, db.Select(&stored, `SELECT ph.player_id, ph.slot, h.name, ht.name AS type_name, h.image_url
		FROM player_honors ph
		INNER JOIN honors h ON h.id = ph.honor_id
		INNER JOIN honor_types ht ON ht.id = h.honor_type_id
		ORDER BY ph.slot`))
	require.Len(t, stored, 2)
	assert.Equal(t, playerID, stored[0].PlayerID)
	assert.Equal(t, 1, stored[0].Slot)
	assert.Equal(t, "移行元だけにある通常称号", stored[0].Name)
	assert.Equal(t, "normal", stored[0].TypeName)
	assert.Nil(t, stored[0].ImageURL)
	assert.Equal(t, playerID, stored[1].PlayerID)
	assert.Equal(t, 2, stored[1].Slot)
	assert.Equal(t, "移行元だけにあるSP称号", stored[1].Name)
	assert.Equal(t, "sp", stored[1].TypeName)
	require.NotNil(t, stored[1].ImageURL)
	assert.Equal(t, imageURL, *stored[1].ImageURL)
}

func TestUserDataTransferRepositoryImportSnapshotReusesExistingHonor(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO honor_types (id, name) VALUES (1, 'normal')")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO honors (id, name, honor_type_id, image_url) VALUES (10, '登録済み称号', 1, NULL)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	snapshot.Honors = []entity.UserDataTransferHonor{{
		Slot:       1,
		Name:       "登録済み称号",
		TypeName:   "normal",
		EquippedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
	}}

	_, err = repo.ImportSnapshot(context.Background(), 1, snapshot)

	require.NoError(t, err)
	var honorCount int
	require.NoError(t, db.Get(&honorCount, "SELECT COUNT(*) FROM honors"))
	assert.Equal(t, 1, honorCount)
	var assignedHonorID int
	require.NoError(t, db.Get(&assignedHonorID, "SELECT honor_id FROM player_honors"))
	assert.Equal(t, 10, assignedHonorID)
}

func TestUserDataTransferRepositoryImportSnapshotRollsBackWhenDestinationUserDisappears(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)

	_, err := repo.ImportSnapshot(context.Background(), 999, snapshot)

	require.Error(t, err)
	var playerCount int
	require.NoError(t, db.Get(&playerCount, "SELECT COUNT(*) FROM players"))
	assert.Zero(t, playerCount)
}

func TestUserDataTransferRepositoryImportSnapshotRollsBackAfterChildSaveFailure(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO honor_types (id, name) VALUES (1, 'normal')")
	require.NoError(t, err)
	// フィルタ保存だけを失敗させ、先に入ったプレイヤー行がロールバックされることを検証する。
	_, err = db.Exec("DROP TABLE record_filters")
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE record_filters (id BLOB PRIMARY KEY, user_id INTEGER)")
	require.NoError(t, err)
	repo := NewUserDataTransferRepository(db)
	snapshot := emptyTransferRepositorySnapshot(t)
	snapshot.Honors = []entity.UserDataTransferHonor{{
		Slot:       1,
		Name:       "ロールバック対象称号",
		TypeName:   "normal",
		EquippedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
	}}
	snapshot.RecordFilters = []entity.UserDataTransferRecordFilter{{
		Name:          "失敗確認",
		FilterType:    "normal",
		SchemaVersion: 1,
		Filter:        json.RawMessage(`{}`),
		CreatedAt:     time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
	}}

	_, err = repo.ImportSnapshot(context.Background(), 1, snapshot)

	require.Error(t, err)
	var playerCount int
	require.NoError(t, db.Get(&playerCount, "SELECT COUNT(*) FROM players"))
	assert.Zero(t, playerCount)
	var linkedCount int
	require.NoError(t, db.Get(&linkedCount, "SELECT COUNT(player_id) FROM users WHERE id = 1"))
	assert.Zero(t, linkedCount)
	var honorCount int
	require.NoError(t, db.Get(&honorCount, "SELECT COUNT(*) FROM honors"))
	assert.Zero(t, honorCount)
}

func TestUserDataTransferRepositoryExportAuxiliaryPlayerDataTreatsEmptyHonorImageURLAsUnset(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec(`INSERT INTO honor_types (id, name) VALUES (1, 'normal')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO honors (id, name, honor_type_id, image_url) VALUES (1, '称号', 1, '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_honors (player_id, honor_id, slot, created_at) VALUES (10, 1, 1, '2026-08-01 00:00:00')`)
	require.NoError(t, err)
	snapshot := emptyTransferRepositorySnapshot(t)
	repo := &userDataTransferRepository{db: db}

	err = repo.exportAuxiliaryPlayerData(context.Background(), db, 10, snapshot)

	require.NoError(t, err)
	require.Len(t, snapshot.Honors, 1)
	assert.Nil(t, snapshot.Honors[0].ImageURL)
	assert.NoError(t, snapshot.Validate())
}

func TestUserDataTransferRepositoryExportAuxiliaryPlayerDataPreservesOfficialOverpowerPercent(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	_, err := db.Exec(`INSERT INTO player_metric_histories
		(player_id, official_rating, official_overpower, official_overpower_percent, data_collected_at)
		VALUES (10, 17.20, 12300.00, 98.12, '2026-07-01 00:00:00')`)
	require.NoError(t, err)
	snapshot := emptyTransferRepositorySnapshot(t)
	repo := &userDataTransferRepository{db: db}

	err = repo.exportAuxiliaryPlayerData(context.Background(), db, 10, snapshot)

	require.NoError(t, err)
	require.Len(t, snapshot.MetricHistories, 1)
	require.NotNil(t, snapshot.MetricHistories[0].OfficialOverpowerPercent)
	assert.Equal(t, 98.12, *snapshot.MetricHistories[0].OfficialOverpowerPercent)
}

func TestUserDataTransferRepositoryExportExcludesDeletedSongsAndCourses(t *testing.T) {
	db := newTransferRepositoryTestDB(t)
	ctx := context.Background()
	repo := &userDataTransferRepository{db: db}

	// Given: 有効と削除済みの楽曲・コースが混在するプレイヤーデータ
	_, err := db.Exec(`INSERT INTO songs (id, official_idx, is_deleted) VALUES
		(1, '100', 0), (2, '200', 1), (3, '300', 0), (4, '400', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO difficulties (id, name, sort_order) VALUES (1, 'MASTER', 4)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (10, 1, 1, 14.0), (20, 2, 1, 14.0)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO worldsend_charts (id, song_id) VALUES (30, 3), (40, 4)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO courses (id, official_idx, is_deleted) VALUES (50, '500', 0), (60, '600', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO clear_lamp_types (id, name) VALUES (1, 'CLEAR')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO combo_lamp_types (id, name) VALUES (1, 'NONE')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO full_chain_types (id, name) VALUES (1, 'NONE')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO slots (id, name) VALUES (1, 'none')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_records (player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, slot_order, updated_at) VALUES
		(10, 10, 1000000, 1, 1, 1, 1, NULL, '2026-08-01 00:00:00'),
		(10, 20, 1000000, 1, 1, 1, 1, NULL, '2026-08-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_record_histories (player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES
		(10, 10, 990000, 1, 1, 1, '2026-07-01 00:00:00'),
		(10, 20, 990000, 1, 1, 1, '2026-07-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_worldsend_records (player_id, worldsend_chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES
		(10, 30, 1000000, 1, 1, 1, '2026-08-01 00:00:00'),
		(10, 40, 1000000, 1, 1, 1, '2026-08-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_worldsend_record_histories (player_id, worldsend_chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at) VALUES
		(10, 30, 990000, 1, 1, 1, '2026-07-01 00:00:00'),
		(10, 40, 990000, 1, 1, 1, '2026-07-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_course_records (player_id, course_id, score, is_clear, combo_lamp_id, updated_at) VALUES
		(10, 50, 1000000, 1, 1, '2026-08-01 00:00:00'),
		(10, 60, 1000000, 1, 1, '2026-08-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_course_record_histories (player_id, course_id, score, is_clear, combo_lamp_id, updated_at) VALUES
		(10, 50, 990000, 0, 1, '2026-07-01 00:00:00'),
		(10, 60, 990000, 0, 1, '2026-07-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_favorite_songs (player_id, song_id, created_at) VALUES
		(10, 1, '2026-08-01 00:00:00'), (10, 2, '2026-08-01 00:00:00')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO player_locked_songs (player_id, song_id, is_ultima) VALUES
		(10, 1, 0), (10, 2, 0)`)
	require.NoError(t, err)
	snapshot := emptyTransferRepositorySnapshot(t)

	// When: エクスポートを実行する
	require.NoError(t, repo.exportRecords(ctx, db, 10, snapshot))
	require.NoError(t, repo.exportAuxiliaryPlayerData(ctx, db, 10, snapshot))

	// Then: 削除済み楽曲・コースのレコードと履歴は含まれない
	require.Len(t, snapshot.Records, 1)
	assert.Equal(t, "100", snapshot.Records[0].SongOfficialIdx)
	require.Len(t, snapshot.RecordHistories, 1)
	assert.Equal(t, "100", snapshot.RecordHistories[0].SongOfficialIdx)
	require.Len(t, snapshot.WorldsendRecords, 1)
	assert.Equal(t, "300", snapshot.WorldsendRecords[0].SongOfficialIdx)
	require.Len(t, snapshot.WorldsendRecordHistories, 1)
	assert.Equal(t, "300", snapshot.WorldsendRecordHistories[0].SongOfficialIdx)
	require.Len(t, snapshot.CourseRecords, 1)
	assert.Equal(t, "500", snapshot.CourseRecords[0].CourseOfficialIdx)
	require.Len(t, snapshot.CourseRecordHistories, 1)
	assert.Equal(t, "500", snapshot.CourseRecordHistories[0].CourseOfficialIdx)
	assert.Equal(t, uint32(990000), snapshot.CourseRecordHistories[0].Score.Uint32())
	assert.False(t, snapshot.CourseRecordHistories[0].IsClear)
	assert.Equal(t, "NONE", snapshot.CourseRecordHistories[0].ComboLampName)
	assert.Equal(t, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), snapshot.CourseRecordHistories[0].UpdatedAt)
	require.Len(t, snapshot.FavoriteSongs, 1)
	assert.Equal(t, "100", snapshot.FavoriteSongs[0].SongOfficialIdx)
	require.Len(t, snapshot.LockedSongs, 1)
	assert.Equal(t, "100", snapshot.LockedSongs[0].SongOfficialIdx)
	assert.NoError(t, snapshot.Validate())
}

func TestUserDataTransferRepositoryExportSnapshotRecordFilterPayload(t *testing.T) {
	// 仕様11章の保存済みフィルタ8KiB制限（8192バイト）は展開後のバイト数で判定する。
	// 固定部は前後あわせて38バイトなので、文字列の値の長さだけで境界に合わせる。
	const prefix = `{"schema_version":1,"filter":{"v":"`
	const suffix = `"}}`
	tests := []struct {
		name string
		// Given: 圧縮前の本文と、圧縮後に残すバイト数（0は切り詰めない）
		raw          string
		truncateGzip int
		// Then: 期待する結果
		wantRawLength int
		check         func(t *testing.T, err error)
	}{
		{
			name:          "展開後8192バイトは受理される",
			raw:           prefix + strings.Repeat("a", 8154) + suffix,
			wantRawLength: 8192,
			check: func(t *testing.T, err error) {
				assert.NoError(t, err)
			},
		},
		{
			name:          "展開後8193バイトは拒否される",
			raw:           prefix + strings.Repeat("a", 8155) + suffix,
			wantRawLength: 8193,
			check: func(t *testing.T, err error) {
				assert.ErrorIs(t, err, utils.ErrGunzipSizeExceeded)
				assert.EqualError(t, err, "record filter exceeds size limit: gunzip size limit exceeded")
			},
		},
		{
			name:          "gzipとして壊れた入力は展開の失敗を返す",
			raw:           `{"schema_version":1,"filter":{}}`,
			truncateGzip:  5,
			wantRawLength: 32,
			check: func(t *testing.T, err error) {
				assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
			},
		},
		{
			name:          "展開できてもJSONとして壊れた入力は構文エラーを返す",
			raw:           `not-json`,
			wantRawLength: 8,
			check: func(t *testing.T, err error) {
				var syntaxErr *json.SyntaxError
				assert.ErrorAs(t, err, &syntaxErr)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 本文を圧縮して保存済みフィルタとして保存する
			require.Len(t, tt.raw, tt.wantRawLength)
			db := newTransferRepositoryTestDB(t)
			_, err := db.Exec("INSERT INTO users (id, player_id) VALUES (1, NULL)")
			require.NoError(t, err)
			_, err = db.Exec(`INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, official_overpower, created_at) VALUES (10, 1, 'テスト', 1, 0, 0, '2026-08-01 00:00:00')`)
			require.NoError(t, err)
			_, err = db.Exec(`UPDATE users SET player_id = 10 WHERE id = 1`)
			require.NoError(t, err)
			var buf bytes.Buffer
			writer := gzip.NewWriter(&buf)
			_, err = writer.Write([]byte(tt.raw))
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			stored := buf.Bytes()
			if tt.truncateGzip > 0 {
				stored = stored[:tt.truncateGzip]
			}
			_, err = db.Exec(`INSERT INTO record_filters (id, user_id, name, filter_value_gzip, is_worldsend, created_at, updated_at) VALUES (x'01', 1, 'フィルタ', ?, 0, '2026-08-01 00:00:00', '2026-08-01 00:00:00')`, stored)
			require.NoError(t, err)

			// When: 公開メソッドの書き出し経路で圧縮データを展開する
			exported, err := NewUserDataTransferRepository(db).ExportSnapshot(context.Background(), 1)

			// Then
			tt.check(t, err)
			if err != nil {
				return
			}
			require.Len(t, exported.RecordFilters, 1)
			assert.Equal(t, 1, exported.RecordFilters[0].SchemaVersion)
			assert.JSONEq(t, `{"v":"`+strings.Repeat("a", 8154)+`"}`, string(exported.RecordFilters[0].Filter))
		})
	}
}

func newTransferRepositoryTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	statements := []string{
		"CREATE TABLE users (id INTEGER PRIMARY KEY, player_id INTEGER NULL, updated_at DATETIME)",
		"CREATE TABLE players (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER UNIQUE, player_name TEXT, player_level INTEGER, official_player_rating REAL, calculated_player_rating REAL, new_average_rating REAL, best_average_rating REAL, class_emblem_id INTEGER NULL, class_emblem_base_id INTEGER NULL, possession_id INTEGER NOT NULL DEFAULT 1, last_played_at DATETIME NULL, overpower_value REAL, official_overpower REAL, official_overpower_percent REAL NULL, data_collected_at DATETIME NULL, created_at DATETIME, updated_at DATETIME)",
		"CREATE TABLE goals (id INTEGER PRIMARY KEY, user_id INTEGER, group_id INTEGER, title TEXT, achievement_type_id INTEGER, achievement_params BLOB, attributes BLOB, invert_value INTEGER, invert_percentage INTEGER, gauge_start REAL NOT NULL DEFAULT 0, apply_gauge_start_to_percentage INTEGER NOT NULL DEFAULT 0, sort_order INTEGER, created_at DATETIME)",
		"CREATE TABLE goal_groups (id INTEGER PRIMARY KEY, user_id INTEGER, name TEXT, sort_order INTEGER, created_at DATETIME)",
		"CREATE TABLE record_filters (id BLOB PRIMARY KEY, user_id INTEGER, name TEXT, filter_value_gzip BLOB, is_worldsend INTEGER, created_at DATETIME, updated_at DATETIME)",
		"CREATE TABLE songs (id INTEGER PRIMARY KEY, official_idx TEXT, is_deleted INTEGER)",
		"CREATE TABLE difficulties (id INTEGER PRIMARY KEY, name TEXT, sort_order INTEGER)",
		"CREATE TABLE charts (id INTEGER PRIMARY KEY, song_id INTEGER, difficulty_id INTEGER, const REAL)",
		"CREATE TABLE worldsend_charts (id INTEGER PRIMARY KEY, song_id INTEGER)",
		"CREATE TABLE player_records (player_id INTEGER, chart_id INTEGER, score INTEGER, clear_lamp_id INTEGER, combo_lamp_id INTEGER, full_chain_id INTEGER, slot_id INTEGER, slot_order INTEGER, updated_at DATETIME)",
		"CREATE TABLE player_record_histories (player_id INTEGER, chart_id INTEGER, score INTEGER, clear_lamp_id INTEGER, combo_lamp_id INTEGER, full_chain_id INTEGER, updated_at DATETIME)",
		"CREATE TABLE player_worldsend_records (player_id INTEGER, worldsend_chart_id INTEGER, score INTEGER, clear_lamp_id INTEGER, combo_lamp_id INTEGER, full_chain_id INTEGER, updated_at DATETIME)",
		"CREATE TABLE player_worldsend_record_histories (player_id INTEGER, worldsend_chart_id INTEGER, score INTEGER, clear_lamp_id INTEGER, combo_lamp_id INTEGER, full_chain_id INTEGER, updated_at DATETIME)",
		"CREATE TABLE courses (id INTEGER PRIMARY KEY, official_idx TEXT, is_deleted INTEGER NOT NULL DEFAULT 0)",
		"CREATE TABLE clear_lamp_types (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE combo_lamp_types (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE full_chain_types (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE slots (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE class_emblems (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE class_emblem_bases (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE possessions (id INTEGER PRIMARY KEY, name TEXT)",
		"INSERT INTO possessions (id, name) VALUES (1, 'normal'), (2, 'silver'), (3, 'gold'), (4, 'platina'), (5, 'rainbow')",
		"CREATE TABLE achievement_types (id INTEGER PRIMARY KEY, code TEXT)",
		"CREATE TABLE genres (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE versions (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE honor_types (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE honors (id INTEGER PRIMARY KEY, name TEXT, honor_type_id INTEGER, image_url TEXT NULL, UNIQUE(name, honor_type_id), UNIQUE(image_url))",
		"CREATE TABLE player_metric_histories (player_id INTEGER, official_rating REAL, official_overpower REAL, official_overpower_percent REAL NULL, data_collected_at DATETIME)",
		"CREATE TABLE player_course_records (player_id INTEGER, course_id INTEGER, score INTEGER, is_clear INTEGER, combo_lamp_id INTEGER, updated_at DATETIME)",
		"CREATE TABLE player_course_record_histories (player_id INTEGER, course_id INTEGER, score INTEGER, is_clear INTEGER, combo_lamp_id INTEGER, updated_at DATETIME)",
		"CREATE TABLE player_honors (player_id INTEGER, honor_id INTEGER, slot INTEGER, created_at DATETIME)",
		"CREATE TABLE player_favorite_songs (player_id INTEGER, song_id INTEGER, created_at DATETIME)",
		"CREATE TABLE player_locked_songs (player_id INTEGER, song_id INTEGER, is_ultima INTEGER)",
	}
	for _, statement := range statements {
		_, err := db.Exec(statement)
		require.NoError(t, err, statement)
	}
	return db
}

func emptyTransferRepositorySnapshot(t *testing.T) *entity.UserDataTransferSnapshot {
	t.Helper()
	name, err := playername.NewPlayerName("テスト")
	require.NoError(t, err)
	return &entity.UserDataTransferSnapshot{
		Player:                   entity.UserDataTransferPlayer{Name: name, Level: 1, CreatedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)},
		Records:                  []entity.UserDataTransferRecord{},
		RecordHistories:          []entity.UserDataTransferRecordHistory{},
		WorldsendRecords:         []entity.UserDataTransferWorldsendRecord{},
		WorldsendRecordHistories: []entity.UserDataTransferWorldsendRecordHistory{},
		MetricHistories:          []entity.UserDataTransferMetricHistory{},
		CourseRecords:            []entity.UserDataTransferCourseRecord{},
		CourseRecordHistories:    []entity.UserDataTransferCourseRecordHistory{},
		Honors:                   []entity.UserDataTransferHonor{},
		FavoriteSongs:            []entity.UserDataTransferFavoriteSong{},
		LockedSongs:              []entity.UserDataTransferLockedSong{},
		Goals:                    entity.UserDataTransferGoals{Groups: []entity.UserDataTransferGoalGroup{}, Ungrouped: []entity.UserDataTransferGoal{}},
		RecordFilters:            []entity.UserDataTransferRecordFilter{},
	}
}
