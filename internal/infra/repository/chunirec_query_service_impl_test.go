package repository

import (
	"context"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupChunirecRecordsQueryDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := setupTestDB(t)
	seedPlayers(t, db, 7)

	_, err := db.Exec(`
		INSERT INTO genres (id, name, short_name, sort_order) VALUES (8, '', 'TEST', 8);
		INSERT INTO songs (id, display_id, title, genre_id, artist, official_idx, is_worldsend, is_deleted) VALUES
			(1, 'SONG1', '曲1', 1, '作者', '1', 0, 0),
			(2, 'SONG2', '曲2', 8, '作者', '2', 0, 0),
			(3, 'DELETED', '削除済み', 7, '作者', '3', 0, 1),
			(4, 'WORLD', 'WORLD''S END', 7, '作者', '4', 1, 0),
			(5, 'ZERO', '更新日時なし', 7, '作者', '5', 0, 0);
		INSERT INTO charts (id, song_id, difficulty_id, const, is_const_unknown) VALUES
			(101, 1, 2, 14.5, 0), (102, 1, 1, 13.7, 1), (103, 2, 4, 15.0, 0),
			(104, 3, 2, 12.0, 0), (105, 4, 2, 13.0, 0), (106, 5, 3, 12.5, 0);
		INSERT INTO clear_lamp_types (id, name, sort_order) VALUES (7, 'NONE', 6), (8, '', 7);
		UPDATE combo_lamp_types SET name = 'none' WHERE id = 1;
		INSERT INTO combo_lamp_types (id, name, sort_order) VALUES (4, '', 3);
		INSERT INTO full_chain_types (id, name, sort_order) VALUES (5, '', 4);
	`)
	require.NoError(t, err)

	// 古いデータに含まれるゼロ日時をこのテストの接続でだけ再現します。
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`SET @original_sql_mode = @@SESSION.sql_mode;
		SET SESSION sql_mode = 'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'`)
	require.NoError(t, err)

	_, err = db.Exec(`
		INSERT INTO player_records (
			player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, updated_at
		) VALUES
			(7, 101, 1009000, 2, 3, 1, 2, ?),
			(7, 102, 0, 7, 1, 5, 2, ?),
			(7, 103, 990000, 8, 4, 2, 2, ?),
			(7, 104, 1000000, 1, 1, 2, 1, ?),
			(7, 105, 1000000, 1, 1, 2, 1, ?),
			(7, 106, 1000000, 1, 1, 2, 1, ?)
	`,
		time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 20, 11, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 20, 13, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 20, 14, 0, 0, 0, time.UTC),
		time.Time{},
	)
	require.NoError(t, err)
	_, err = db.Exec(`SET SESSION sql_mode = @original_sql_mode`)
	require.NoError(t, err)
	return db
}

func TestChunirecQueryService_FindProfileByPlayerID_プロフィールとスロット1の称号だけを返す(t *testing.T) {
	db := setupTestDB(t)
	seedUsers(t, db, 1)
	updatedAt := time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)
	_, err := db.Exec(`
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, calculated_player_rating, class_emblem_id, class_emblem_base_id, updated_at)
		VALUES (1, 1, 'プレイヤー', 100, 0, 16.25, 2, 3, ?)
	`, updatedAt)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO honors (id, name, honor_type_id) VALUES (10, '先頭称号', 5), (20, '2番目', 3);
		INSERT INTO player_honors (player_id, honor_id, slot) VALUES (1, 10, 1), (1, 20, 2);
	`)
	require.NoError(t, err)

	profile, err := NewChunirecQueryService(db, preloadRecordMasters(t, db)).FindProfileByPlayerID(context.Background(), 1)

	require.NoError(t, err)
	require.NotNil(t, profile)
	assert.Equal(t, "プレイヤー", profile.Name)
	assert.Equal(t, 100, profile.Level)
	require.NotNil(t, profile.Rating)
	assert.InDelta(t, 16.25, *profile.Rating, 0.0001)
	require.NotNil(t, profile.ClassEmblemID)
	assert.Equal(t, 2, *profile.ClassEmblemID)
	require.NotNil(t, profile.ClassEmblemBaseID)
	assert.Equal(t, 3, *profile.ClassEmblemBaseID)
	require.NotNil(t, profile.Title)
	assert.Equal(t, "先頭称号", *profile.Title)
	require.NotNil(t, profile.TitleRarity)
	assert.Equal(t, "platina", *profile.TitleRarity)
	assert.True(t, updatedAt.Equal(profile.UpdatedAt))
}

func TestChunirecQueryService_FindProfileByPlayerID_未連携ならnilで任意情報もnilを保つ(t *testing.T) {
	db := setupTestDB(t)
	seedUsers(t, db, 2, 3)
	// 旧データで称号マスタが欠落している場合の互換レスポンスを確認します。
	_, err := db.Exec(`
		ALTER TABLE honors DROP FOREIGN KEY honors_ibfk_1;
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, updated_at) VALUES
			(2, 2, '称号なし', 1, 0, '2026-09-20 10:00:00'),
			(3, 3, '称号不整合', 1, 0, '2026-09-20 10:00:00');
		INSERT INTO honors (id, name, honor_type_id) VALUES (30, 'typeなし', 99);
		INSERT INTO player_honors (player_id, honor_id, slot) VALUES (3, 30, 1);
	`)
	require.NoError(t, err)
	query := NewChunirecQueryService(db, preloadRecordMasters(t, db))

	missing, err := query.FindProfileByPlayerID(context.Background(), 999)
	require.NoError(t, err)
	assert.Nil(t, missing)

	profile, err := query.FindProfileByPlayerID(context.Background(), 2)
	require.NoError(t, err)
	require.NotNil(t, profile)
	assert.Nil(t, profile.Rating)
	assert.Nil(t, profile.ClassEmblemID)
	assert.Nil(t, profile.ClassEmblemBaseID)
	assert.Nil(t, profile.Title)
	assert.Nil(t, profile.TitleRarity)

	profile, err = query.FindProfileByPlayerID(context.Background(), 3)
	require.NoError(t, err)
	require.NotNil(t, profile)
	assert.Nil(t, profile.Title)
	assert.Nil(t, profile.TitleRarity)
}

func TestChunirecQueryService_ListRecordsByPlayerID_プレイ済みの通常譜面を並び順と互換lampで返す(t *testing.T) {
	db := setupChunirecRecordsQueryDB(t)

	records, err := NewChunirecQueryService(db, preloadRecordMasters(t, db)).ListRecordsByPlayerID(context.Background(), 7)

	require.NoError(t, err)
	require.Len(t, records, 3)
	assert.Equal(t, []string{"SONG1", "SONG1", "SONG2"}, []string{records[0].ID, records[1].ID, records[2].ID})
	assert.Equal(t, []string{"BASIC", "ADVANCED", "MASTER"}, []string{records[0].Difficulty, records[1].Difficulty, records[2].Difficulty})
	assert.Equal(t, "曲1", records[0].Title)
	assert.Equal(t, "POPS & ANIME", records[0].Genre)
	assert.InDelta(t, 13.7, records[0].Const.Float64(), 0.0001)
	assert.True(t, records[0].IsConstUnknown)
	assert.Zero(t, records[0].Score)
	assert.Nil(t, records[0].ClearLamp)
	assert.Nil(t, records[0].ComboLamp)
	assert.Nil(t, records[0].FullChain)
	require.NotNil(t, records[1].ClearLamp)
	assert.Equal(t, "CLEAR", *records[1].ClearLamp)
	require.NotNil(t, records[1].ComboLamp)
	assert.Equal(t, "ALL JUSTICE", *records[1].ComboLamp)
	assert.Nil(t, records[1].FullChain)
	assert.Equal(t, "", records[2].Genre)
	assert.Nil(t, records[2].ClearLamp)
	assert.Nil(t, records[2].ComboLamp)
	require.NotNil(t, records[2].FullChain)
	assert.Equal(t, "FULL CHAIN GOLD", *records[2].FullChain)
	assert.True(t, records[2].UpdatedAt.After(records[1].UpdatedAt))
}

func TestChunirecQueryService_ListRecordsByPlayerID_対象外と更新日時ゼロを除外する(t *testing.T) {
	db := setupChunirecRecordsQueryDB(t)
	query := NewChunirecQueryService(db, preloadRecordMasters(t, db))

	records, err := query.ListRecordsByPlayerID(context.Background(), 7)

	require.NoError(t, err)
	for _, record := range records {
		assert.NotContains(t, []string{"DELETED", "WORLD", "ZERO"}, record.ID)
	}

	missing, err := query.ListRecordsByPlayerID(context.Background(), 999)
	require.NoError(t, err)
	assert.Empty(t, missing)
}

func TestChunirecQueryService_操作をキャンセルすると原因エラーを保持する(t *testing.T) {
	db := setupChunirecRecordsQueryDB(t)
	query := NewChunirecQueryService(db, preloadRecordMasters(t, db))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := query.ListRecordsByPlayerID(ctx, 7)

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorIs(t, err, domainrepo.ErrRepositoryOperationFailed)
}
