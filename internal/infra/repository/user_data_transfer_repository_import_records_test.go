package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/coursescore"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserDataTransferRepository_移行先の非空条件を独立に拒否する(t *testing.T) {
	for _, tt := range []struct {
		name      string
		seed      string
		wantEmpty bool
	}{
		{"他人のデータだけなら空", "SELECT 1", true},
		{"player_idの関連付け", "UPDATE users SET player_id = 77 WHERE id = 1", false},
		{"関連付け前の所有プレイヤー", "INSERT INTO players (id, user_id, player_name, player_level, official_player_rating) VALUES (88, 1, '既存プレイヤー', 1, 0)", false},
		{"目標だけが存在", "INSERT INTO goals (id, user_id, title, achievement_type_id, achievement_params, attributes, sort_order) VALUES (88, 1, '既存目標', 1, '{}', '{}', 1)", false},
		{"目標グループだけが存在", "INSERT INTO goal_groups (id, user_id, name, sort_order) VALUES (88, 1, '既存グループ', 1)", false},
		{"フィルタだけが存在", "INSERT INTO record_filters (id, user_id, name, filter_value_gzip) VALUES (x'88', 1, '既存フィルタ', x'00')", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 他人のデータは空判定の対象外。各行で本人の条件を1つだけ成立させる。
			db := setupTestDB(t)
			seedUsers(t, db, 1, 2)
			_, err := db.Exec(`
				INSERT INTO players (id, user_id, player_name, player_level, official_player_rating) VALUES (77, 2, '他人のプレイヤー', 1, 0);
				INSERT INTO goals (id, user_id, title, achievement_type_id, achievement_params, attributes, sort_order) VALUES (77, 2, '他人の目標', 1, '{}', '{}', 1);
				INSERT INTO goal_groups (id, user_id, name, sort_order) VALUES (77, 2, '他人のグループ', 1);
				INSERT INTO record_filters (id, user_id, name, filter_value_gzip) VALUES (x'77', 2, '他人のフィルタ', x'00');`)
			require.NoError(t, err)
			_, err = db.Exec(tt.seed)
			require.NoError(t, err)
			const stateQuery = `SELECT CAST(CONCAT('user:', id, ':', COALESCE(CAST(player_id AS CHAR), 'NULL')) AS BINARY) AS state FROM users
				UNION ALL SELECT CAST(CONCAT('player:', id, ':', user_id, ':', player_name) AS BINARY) FROM players
				UNION ALL SELECT CAST(CONCAT('goal:', id, ':', user_id, ':', title) AS BINARY) FROM goals
				UNION ALL SELECT CAST(CONCAT('group:', id, ':', user_id, ':', name) AS BINARY) FROM goal_groups
				UNION ALL SELECT CAST(CONCAT('filter:', HEX(id), ':', user_id, ':', name) AS BINARY) FROM record_filters
				ORDER BY state`
			var before []string
			require.NoError(t, db.Select(&before, stateQuery))
			repo := NewUserDataTransferRepository(db)

			// When
			empty, err := repo.IsDestinationEmpty(context.Background(), 1)
			require.NoError(t, err)
			assert.Equal(t, tt.wantEmpty, empty)
			playerID, err := repo.ImportSnapshot(context.Background(), 1, emptyTransferRepositorySnapshot(t))

			// Then
			if tt.wantEmpty {
				require.NoError(t, err)
				assert.Positive(t, playerID)
				return
			}
			require.ErrorIs(t, err, usecase.ErrDataTransferDestinationNotEmpty)
			assert.Zero(t, playerID)
			var after []string
			require.NoError(t, db.Select(&after, stateQuery))
			assert.Equal(t, before, after, "拒否後も既存の関連付け・所有データを変更しない")
		})
	}
}

func TestUserDataTransferRepository_削除済み譜面を含む本枠は再構築した枠で保存する(t *testing.T) {
	// Given: best枠に削除済み楽曲の譜面、候補枠に有効な譜面がある
	db := setupTestDB(t)
	_, err := db.Exec(`INSERT INTO users (id, username) VALUES (1, 'transferuser');
		INSERT INTO songs (id, official_idx, is_deleted, display_id, title, artist, genre_id, is_worldsend) VALUES (11, '100', 1, '0000000000000011', '楽曲', '作者', 1, 0), (12, '200', 0, '0000000000000012', '楽曲', '作者', 1, 0);
		INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (101, 11, 4, 14.5), (102, 12, 4, 14.0);
		DELETE FROM slots;
		INSERT INTO slots (id, name) VALUES (8, 'best'), (9, 'none'), (10, 'best_candidate');`)
	require.NoError(t, err)
	recordScore, err := score.NewScore(1_000_000)
	require.NoError(t, err)
	updatedAt := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	record := func(officialIdx, slot string, order int) entity.UserDataTransferRecord {
		return entity.UserDataTransferRecord{SongOfficialIdx: officialIdx, Difficulty: "MASTER", Score: recordScore,
			ClearLampName: "HARD", ComboLampName: "FULL COMBO", FullChainName: "NONE", SlotName: slot, SlotOrder: &order, UpdatedAt: updatedAt}
	}
	snapshot := emptyTransferRepositorySnapshot(t)
	snapshot.Records = []entity.UserDataTransferRecord{record("100", "best", 1), record("200", "best_candidate", 1)}
	require.NoError(t, snapshot.Validate())

	// When
	_, err = NewUserDataTransferRepository(db).ImportSnapshot(context.Background(), 1, snapshot)

	// Then: 削除済み譜面は枠外になり、候補譜面がbest枠の1位へ繰り上がる
	require.NoError(t, err)
	type storedSlot struct {
		ChartID   int  `db:"chart_id"`
		SlotID    int  `db:"slot_id"`
		SlotOrder *int `db:"slot_order"`
	}
	var stored []storedSlot
	require.NoError(t, db.Select(&stored, `SELECT chart_id, slot_id, slot_order FROM player_records ORDER BY chart_id`))
	assert.Equal(t, []storedSlot{{101, 9, nil}, {102, 8, new(1)}}, stored)
}

func TestUserDataTransferRepository_記録と履歴を内部IDへ解決して全件インポートする(t *testing.T) {
	for _, count := range []int{3000, 3001} {
		t.Run(fmt.Sprintf("履歴%d件", count), func(t *testing.T) {
			// Given: 外向きの識別子とDB内のID、各マスターのIDを意図的に異ならせる。
			db := setupTestDB(t)
			_, err := db.Exec(`INSERT INTO users (id, username) VALUES (1, 'transferuser');
				INSERT INTO songs (id, official_idx, is_deleted, display_id, title, artist, genre_id, is_worldsend) VALUES (11, '100', 0, '0000000000000011', '楽曲', '作者', 1, 0), (12, '200', 0, '0000000000000012', '楽曲', '作者', 1, 0), (13, '300', 0, '0000000000000013', '楽曲', '作者', 1, 1), (14, '400', 0, '0000000000000014', '楽曲', '作者', 1, 1);
				INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (101, 11, 4, 14.5), (102, 12, 3, 13.0);
				INSERT INTO worldsend_charts (id, song_id) VALUES (201, 13), (202, 14);
				DELETE FROM slots;
				INSERT INTO slots (id, name) VALUES (8, 'best'), (9, 'none');
				INSERT INTO courses (id, official_idx, is_deleted, display_id, name, course_class_id) VALUES (301, 'course-a', 0, '0000000000000301', 'コース', 1);`)
			require.NoError(t, err)
			// 各譜面50件の履歴上限を守ったスナップショットでチャンク末尾を踏む。
			for group := range (count + 49) / 50 {
				seedSongs(t, db, 1000+group, 2000+group)
				_, err := db.Exec(`UPDATE songs SET official_idx = id * 10 - ?, is_worldsend = (id >= 2000) WHERE id IN (?, ?)`, group*9, 1000+group, 2000+group)
				require.NoError(t, err)
				_, err = db.Exec(`INSERT INTO charts (id, song_id, difficulty_id, const) VALUES (?, ?, 3, 13.0)`, 1000+group, 1000+group)
				require.NoError(t, err)
				_, err = db.Exec(`INSERT INTO worldsend_charts (id, song_id) VALUES (?, ?)`, 2000+group, 2000+group)
				require.NoError(t, err)
			}
			snapshot := emptyTransferRepositorySnapshot(t)
			currentAt := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
			historyAt := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
			order := 7
			currentScore, err := score.NewScore(1001234)
			require.NoError(t, err)
			worldsendScore, err := score.NewScore(987654)
			require.NoError(t, err)
			snapshot.Records = []entity.UserDataTransferRecord{{SongOfficialIdx: "100", Difficulty: "MASTER", Score: currentScore,
				ClearLampName: "ABSOLUTE", ComboLampName: "ALL JUSTICE", FullChainName: "FULL CHAIN GOLD", SlotName: "best", SlotOrder: &order, UpdatedAt: currentAt},
				{SongOfficialIdx: "200", Difficulty: "EXPERT", Score: worldsendScore,
					ClearLampName: "HARD", ComboLampName: "FULL COMBO", FullChainName: "NONE", SlotName: "none", UpdatedAt: currentAt.Add(time.Hour)}}
			snapshot.WorldsendRecords = []entity.UserDataTransferWorldsendRecord{{SongOfficialIdx: "300", Score: worldsendScore,
				ClearLampName: "HARD", ComboLampName: "FULL COMBO", FullChainName: "NONE", UpdatedAt: currentAt.Add(2 * time.Hour)}}
			for i := range count {
				historyScore, err := score.NewScore(uint32(900000 + i))
				require.NoError(t, err)
				worldsendHistoryScore, err := score.NewScore(uint32(1000000 + i))
				require.NoError(t, err)
				snapshot.RecordHistories = append(snapshot.RecordHistories, entity.UserDataTransferRecordHistory{
					SongOfficialIdx: fmt.Sprint(10000 + i/50), Difficulty: "EXPERT", Score: historyScore, ClearLampName: "HARD", ComboLampName: "FULL COMBO", FullChainName: "NONE", UpdatedAt: historyAt.Add(time.Duration(i) * time.Second)})
				snapshot.WorldsendRecordHistories = append(snapshot.WorldsendRecordHistories, entity.UserDataTransferWorldsendRecordHistory{
					SongOfficialIdx: fmt.Sprint(20000 + i/50), Score: worldsendHistoryScore, ClearLampName: "ABSOLUTE", ComboLampName: "ALL JUSTICE", FullChainName: "FULL CHAIN GOLD", UpdatedAt: historyAt.Add(time.Duration(i) * time.Minute)})
			}

			courseScore, err := coursescore.New(3_010_000)
			require.NoError(t, err)
			courseHistoryScore, err := coursescore.New(2_900_000)
			require.NoError(t, err)
			snapshot.CourseRecords = []entity.UserDataTransferCourseRecord{{CourseOfficialIdx: "course-a", Score: courseScore, IsClear: true, ComboLampName: "ALL JUSTICE", UpdatedAt: currentAt}}
			snapshot.CourseRecordHistories = []entity.UserDataTransferCourseRecordHistory{{CourseOfficialIdx: "course-a", Score: courseHistoryScore, IsClear: false, ComboLampName: "FULL COMBO", UpdatedAt: historyAt}}

			require.NoError(t, snapshot.Validate())

			// When: 非公開の保存部品ではなく、トランザクションを開始する公開メソッドを呼ぶ。
			playerID, err := NewUserDataTransferRepository(db).ImportSnapshot(context.Background(), 1, snapshot)

			// Then: Exportによる往復比較には頼らず、保存列を直接確認する。
			require.NoError(t, err)
			require.Positive(t, playerID)
			var linkedID int
			require.NoError(t, db.Get(&linkedID, `SELECT player_id FROM users WHERE id = 1`))
			assert.Equal(t, playerID, linkedID)
			type storedRecord struct {
				PlayerID    int       `db:"player_id"`
				ChartID     int       `db:"chart_id"`
				Score       int       `db:"score"`
				ClearLampID int       `db:"clear_lamp_id"`
				ComboLampID int       `db:"combo_lamp_id"`
				FullChainID int       `db:"full_chain_id"`
				SlotID      int       `db:"slot_id"`
				SlotOrder   *int      `db:"slot_order"`
				UpdatedAt   time.Time `db:"updated_at"`
			}
			var current []storedRecord
			require.NoError(t, db.Select(&current, `SELECT player_id, chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, slot_id, slot_order, updated_at FROM player_records ORDER BY chart_id`))
			assert.Equal(t, []storedRecord{
				{playerID, 101, 1001234, 5, 3, 2, 8, &order, currentAt},
				{playerID, 102, 987654, 3, 2, 1, 9, nil, currentAt.Add(time.Hour)},
			}, current)
			var worldsend []storedRecord
			require.NoError(t, db.Select(&worldsend, `SELECT player_id, worldsend_chart_id AS chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at FROM player_worldsend_records`))
			assert.Equal(t, []storedRecord{{PlayerID: playerID, ChartID: 201, Score: 987654, ClearLampID: 3, ComboLampID: 2, FullChainID: 1, UpdatedAt: currentAt.Add(2 * time.Hour)}}, worldsend)
			type storedCourse struct {
				PlayerID    int       `db:"player_id"`
				CourseID    int       `db:"course_id"`
				Score       int       `db:"score"`
				IsClear     bool      `db:"is_clear"`
				ComboLampID int       `db:"combo_lamp_id"`
				UpdatedAt   time.Time `db:"updated_at"`
			}
			var courseHistories []storedCourse
			require.NoError(t, db.Select(&courseHistories, `SELECT player_id, course_id, score, is_clear, combo_lamp_id, updated_at FROM player_course_record_histories`))
			assert.Equal(t, []storedCourse{{playerID, 301, 2_900_000, false, 2, historyAt}}, courseHistories)
			for _, tt := range []struct {
				table  string
				column string
				want   storedRecord
			}{
				{"player_record_histories", "chart_id", storedRecord{PlayerID: playerID, ChartID: 1000 + (count-1)/50, Score: 899999 + count, ClearLampID: 3, ComboLampID: 2, FullChainID: 1, UpdatedAt: historyAt.Add(time.Duration(count-1) * time.Second)}},
				{"player_worldsend_record_histories", "worldsend_chart_id", storedRecord{PlayerID: playerID, ChartID: 2000 + (count-1)/50, Score: 999999 + count, ClearLampID: 5, ComboLampID: 3, FullChainID: 2, UpdatedAt: historyAt.Add(time.Duration(count-1) * time.Minute)}},
			} {
				t.Run(tt.table, func(t *testing.T) {
					var actualCount int
					require.NoError(t, db.Get(&actualCount, "SELECT COUNT(*) FROM "+tt.table))
					assert.Equal(t, count, actualCount)
					var last storedRecord
					require.NoError(t, db.Get(&last, "SELECT player_id, "+tt.column+" AS chart_id, score, clear_lamp_id, combo_lamp_id, full_chain_id, updated_at FROM "+tt.table+" ORDER BY updated_at DESC LIMIT 1"))
					assert.Equal(t, tt.want, last)
				})
			}
		})
	}
}
