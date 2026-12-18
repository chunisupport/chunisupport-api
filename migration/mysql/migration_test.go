package mysql

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readNormalizedMigrationSQL(t *testing.T, filename string) string {
	t.Helper()

	sqlBytes, err := os.ReadFile(filename)
	require.NoError(t, err)

	lines := strings.Split(string(sqlBytes), "\n")
	statements := make([]string, 0, len(lines))
	for _, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			statements = append(statements, line)
		}
	}

	return strings.Join(strings.Fields(strings.Join(statements, "\n")), " ")
}

func TestAddExtDevRoleUp_固定IDのEXTDEVを追加する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000027_add_extdev_role.up.sql")

	// Then
	assert.Contains(t, upSQL, "INSERT INTO account_types (id, name) VALUES (4, 'EXTDEV')")
	assert.NotContains(t, upSQL, "ALTER TABLE account_types")
	assert.NotContains(t, upSQL, "ON DUPLICATE KEY UPDATE")
}

func TestAddExtDevRoleDown_EXTDEVユーザーをPLAYERへ移行してからロールを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000027_add_extdev_role.down.sql")
	updateStatement := "UPDATE users SET account_type_id = 1 WHERE account_type_id = 4;"
	deleteStatement := "DELETE FROM account_types WHERE id = 4;"

	// When
	updateIndex := strings.Index(downSQL, updateStatement)
	deleteIndex := strings.Index(downSQL, deleteStatement)

	// Then
	assert.NotEqual(t, -1, updateIndex)
	assert.NotEqual(t, -1, deleteIndex)
	assert.Less(t, updateIndex, deleteIndex)
	assert.NotContains(t, downSQL, "ALTER TABLE account_types")
}

func TestAddSortOrderToGoalsUp_既存の作成順を連番へ移行する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000028_add_sort_order_to_goals.up.sql")

	// Then
	assert.Contains(t, upSQL, "ADD COLUMN sort_order SMALLINT UNSIGNED NULL")
	assert.Contains(t, upSQL, "ROW_NUMBER() OVER ( PARTITION BY user_id ORDER BY created_at ASC, id ASC )")
	assert.Contains(t, upSQL, "MODIFY COLUMN sort_order SMALLINT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "CREATE INDEX idx_goals_user_sort_order_id ON goals(user_id, sort_order, id)")
	assert.NotContains(t, upSQL, "UNIQUE")
	assert.Less(
		t,
		strings.Index(upSQL, "CREATE INDEX idx_goals_user_sort_order_id"),
		strings.Index(upSQL, "DROP INDEX idx_goals_user_created_id"),
	)
}

func TestAddSortOrderToGoalsDown_従来の一覧インデックスへ戻す(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000028_add_sort_order_to_goals.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP INDEX idx_goals_user_sort_order_id ON goals")
	assert.Contains(t, downSQL, "CREATE INDEX idx_goals_user_created_id ON goals(user_id, created_at, id)")
	assert.Contains(t, downSQL, "DROP COLUMN sort_order")
	assert.Less(
		t,
		strings.Index(downSQL, "CREATE INDEX idx_goals_user_created_id"),
		strings.Index(downSQL, "DROP INDEX idx_goals_user_sort_order_id"),
	)
}

func TestAddGoalGroupsUp_グループとグループ内順序を追加する(t *testing.T) {
	// When
	upSQL := readNormalizedMigrationSQL(t, "000037_add_goal_groups.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE goal_groups")
	assert.Contains(t, upSQL, "UNIQUE KEY uq_goal_groups_user_name (user_id, name)")
	assert.Contains(t, upSQL, "ADD COLUMN group_id INT UNSIGNED NULL AFTER user_id")
	assert.Contains(t, upSQL, "FOREIGN KEY (user_id, group_id) REFERENCES goal_groups (user_id, id) ON DELETE RESTRICT")
	assert.Contains(t, upSQL, "CREATE INDEX idx_goals_user_group_sort_order_id ON goals(user_id, group_id, sort_order, id)")
	assert.Less(t,
		strings.Index(upSQL, "CREATE INDEX idx_goals_user_group_sort_order_id"),
		strings.Index(upSQL, "ADD CONSTRAINT fk_goals_group_user"),
	)
	assert.Less(t,
		strings.Index(upSQL, "ADD CONSTRAINT fk_goals_group_user"),
		strings.Index(upSQL, "DROP INDEX idx_goals_user_sort_order_id"),
	)
}

func TestAddGoalGroupsDown_従来の目標順へ戻す(t *testing.T) {
	// When
	downSQL := readNormalizedMigrationSQL(t, "000037_add_goal_groups.down.sql")

	// Then
	assert.Contains(t, downSQL, "CREATE INDEX idx_goals_user_sort_order_id ON goals(user_id, sort_order, id)")
	assert.Contains(t, downSQL, "ROW_NUMBER() OVER ( PARTITION BY current_order.user_id")
	assert.Contains(t, downSQL, "(current_order.group_id IS NULL) ASC")
	assert.Contains(t, downSQL, "current_order.group_sort_order ASC")
	assert.Contains(t, downSQL, "current_order.goal_sort_order ASC")
	assert.Contains(t, downSQL, "SET g.sort_order = reordered.new_sort_order")
	assert.Contains(t, downSQL, "DROP FOREIGN KEY fk_goals_group_user")
	assert.Contains(t, downSQL, "DROP COLUMN group_id")
	assert.Contains(t, downSQL, "DROP TABLE goal_groups")
	assert.Less(t,
		strings.Index(downSQL, "SET g.sort_order = reordered.new_sort_order"),
		strings.Index(downSQL, "DROP FOREIGN KEY fk_goals_group_user"),
	)
	assert.Less(t,
		strings.Index(downSQL, "DROP FOREIGN KEY fk_goals_group_user"),
		strings.Index(downSQL, "DROP INDEX idx_goals_user_group_sort_order_id"),
	)
}

func TestStoreOnlySPHonorImageURLsUp_通常称号をNULL化して重複を統合する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000029_store_only_sp_honor_image_urls.up.sql")

	// Then
	assert.Contains(t, upSQL, "MODIFY COLUMN image_url VARCHAR(255) NULL")
	assert.Contains(t, upSQL, "SET h.image_url = NULL WHERE ht.name <> 'sp'")
	assert.Contains(t, upSQL, "SET h.name = SUBSTRING_INDEX(SUBSTRING_INDEX(SUBSTRING_INDEX(h.image_url, '#', 1), '?', 1), '/', -1)")
	assert.Contains(t, upSQL, "UPDATE player_honors AS ph")
	assert.Contains(t, upSQL, "SET ph.honor_id = duplicated_group.keep_id")
	assert.Contains(t, upSQL, "DELETE duplicated FROM honors AS duplicated")
	assert.Contains(t, upSQL, "ADD UNIQUE KEY unique_honor_name_type (name, honor_type_id)")
	assert.Less(t,
		strings.Index(upSQL, "MODIFY COLUMN image_url VARCHAR(255) NULL"),
		strings.Index(upSQL, "SET h.image_url = NULL"),
	)
}

func TestStoreOnlySPHonorImageURLsDown_NULLを空文字へ戻す(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000029_store_only_sp_honor_image_urls.down.sql")

	// Then
	assert.Contains(t, downSQL, "UPDATE honors SET image_url = '' WHERE image_url IS NULL")
	assert.Contains(t, downSQL, "DROP INDEX unique_honor_name_type")
	assert.Contains(t, downSQL, "MODIFY COLUMN image_url VARCHAR(255) NOT NULL DEFAULT ''")
}

func TestCreateChartStatisticsUp_MySQLへ統計テーブルを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000036_create_chart_statistics.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE rating_bands")
	assert.Contains(t, upSQL, "CREATE TABLE chart_stats_by_rating_band")
	assert.Contains(t, upSQL, "CREATE TABLE worldsend_chart_stats_by_rating_band")
	assert.Contains(t, upSQL, "CREATE TABLE chart_best_slot_stats_by_rating_band")
	assert.Contains(t, upSQL, "FOREIGN KEY (chart_id) REFERENCES charts(id) ON DELETE CASCADE")
	assert.Contains(t, upSQL, "FOREIGN KEY (worldsend_chart_id) REFERENCES worldsend_charts(id) ON DELETE CASCADE")
	assert.Contains(t, upSQL, "(0, 'ALL', NULL, NULL, 0)")
}

func TestCreateChartStatisticsDown_依存順に統計テーブルを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000036_create_chart_statistics.down.sql")

	// Then
	bestSlotIndex := strings.Index(downSQL, "DROP TABLE chart_best_slot_stats_by_rating_band")
	chartIndex := strings.Index(downSQL, "DROP TABLE chart_stats_by_rating_band")
	worldsendIndex := strings.Index(downSQL, "DROP TABLE worldsend_chart_stats_by_rating_band")
	ratingBandIndex := strings.Index(downSQL, "DROP TABLE rating_bands")
	require.NotEqual(t, -1, bestSlotIndex)
	require.NotEqual(t, -1, chartIndex)
	require.NotEqual(t, -1, worldsendIndex)
	require.NotEqual(t, -1, ratingBandIndex)
	assert.Less(t, bestSlotIndex, ratingBandIndex)
	assert.Less(t, chartIndex, ratingBandIndex)
	assert.Less(t, worldsendIndex, ratingBandIndex)
}

func TestSplitTopRatingBandUp_17_6と17_7以上に分割する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000044_split_top_rating_band.up.sql")
	bestSlotDeleteIndex := strings.Index(upSQL, "DELETE FROM chart_best_slot_stats_by_rating_band")
	chartDeleteIndex := strings.Index(upSQL, "DELETE FROM chart_stats_by_rating_band")
	worldsendDeleteIndex := strings.Index(upSQL, "DELETE FROM worldsend_chart_stats_by_rating_band")
	updateIndex := strings.Index(upSQL, "UPDATE rating_bands SET label = '17.6', max_exclusive = 17.7 WHERE id = 28")
	insertIndex := strings.Index(upSQL, "INSERT INTO rating_bands (id, label, min_inclusive, max_exclusive, sort_order) VALUES (29, '17.7+', 17.7, NULL, 29)")

	// Then
	require.NotEqual(t, -1, bestSlotDeleteIndex)
	require.NotEqual(t, -1, chartDeleteIndex)
	require.NotEqual(t, -1, worldsendDeleteIndex)
	require.NotEqual(t, -1, updateIndex)
	require.NotEqual(t, -1, insertIndex)
	for _, deleteIndex := range []int{bestSlotDeleteIndex, chartDeleteIndex, worldsendDeleteIndex} {
		assert.Less(t, deleteIndex, updateIndex)
		assert.Less(t, deleteIndex, insertIndex)
	}
}

func TestSplitTopRatingBandDown_17_6以上の帯へ戻す(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000044_split_top_rating_band.down.sql")
	bestSlotDeleteIndex := strings.Index(downSQL, "DELETE FROM chart_best_slot_stats_by_rating_band")
	chartDeleteIndex := strings.Index(downSQL, "DELETE FROM chart_stats_by_rating_band")
	worldsendDeleteIndex := strings.Index(downSQL, "DELETE FROM worldsend_chart_stats_by_rating_band")
	bandDeleteIndex := strings.Index(downSQL, "DELETE FROM rating_bands WHERE id = 29")
	updateIndex := strings.Index(downSQL, "UPDATE rating_bands SET label = '17.6+', max_exclusive = NULL WHERE id = 28")

	// Then
	require.NotEqual(t, -1, bestSlotDeleteIndex)
	require.NotEqual(t, -1, chartDeleteIndex)
	require.NotEqual(t, -1, worldsendDeleteIndex)
	require.NotEqual(t, -1, bandDeleteIndex)
	require.NotEqual(t, -1, updateIndex)
	for _, deleteIndex := range []int{bestSlotDeleteIndex, chartDeleteIndex, worldsendDeleteIndex} {
		assert.Less(t, deleteIndex, bandDeleteIndex)
	}
	assert.Less(t, bandDeleteIndex, updateIndex)
}

func TestCreatePlayerMetricHistoriesUp_公式指標を必須の組として保存する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000041_create_player_metric_histories.up.sql")

	assert.Contains(t, upSQL, "MODIFY COLUMN official_player_rating DECIMAL(4, 2) NOT NULL")
	assert.Contains(t, upSQL, "MODIFY COLUMN data_collected_at TIMESTAMP(6) NULL")
	assert.Contains(t, upSQL, "CREATE TABLE player_metric_histories")
	assert.Contains(t, upSQL, "official_rating DECIMAL(4, 2) NOT NULL")
	assert.Contains(t, upSQL, "official_overpower DECIMAL(8, 2) NOT NULL")
	assert.Contains(t, upSQL, "data_collected_at TIMESTAMP(6) NOT NULL")
	assert.Contains(t, upSQL, "PRIMARY KEY (player_id, data_collected_at)")
	assert.Contains(t, upSQL, "FOREIGN KEY (player_id) REFERENCES players (id) ON DELETE CASCADE")
}

func TestCreatePlayerMetricHistoriesDown_履歴削除後にRATINGをNULL許可へ戻す(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000041_create_player_metric_histories.down.sql")

	dropIndex := strings.Index(downSQL, "DROP TABLE IF EXISTS player_metric_histories")
	alterIndex := strings.Index(downSQL, "MODIFY COLUMN official_player_rating DECIMAL(4, 2) NULL")
	require.NotEqual(t, -1, dropIndex)
	require.NotEqual(t, -1, alterIndex)
	assert.Less(t, dropIndex, alterIndex)
	assert.Contains(t, downSQL, "MODIFY COLUMN data_collected_at TIMESTAMP NULL")
}

func TestReducePlayerMetricTimestampPrecisionUp_UsesSecondPrecision(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000042_reduce_player_metric_timestamp_precision.up.sql")

	historyNormalize := "UPDATE player_metric_histories SET data_collected_at = TIMESTAMPADD(MICROSECOND, -MICROSECOND(data_collected_at), data_collected_at) WHERE MICROSECOND(data_collected_at) <> 0;"
	historyAlter := "ALTER TABLE player_metric_histories MODIFY COLUMN data_collected_at TIMESTAMP NOT NULL;"
	playerNormalize := "UPDATE players SET data_collected_at = TIMESTAMPADD(MICROSECOND, -MICROSECOND(data_collected_at), data_collected_at) WHERE data_collected_at IS NOT NULL AND MICROSECOND(data_collected_at) <> 0;"
	playerAlter := "ALTER TABLE players MODIFY COLUMN data_collected_at TIMESTAMP NULL;"
	require.Contains(t, upSQL, historyNormalize)
	require.Contains(t, upSQL, historyAlter)
	require.Contains(t, upSQL, playerNormalize)
	require.Contains(t, upSQL, playerAlter)
	assert.Less(t, strings.Index(upSQL, historyNormalize), strings.Index(upSQL, historyAlter))
	assert.Less(t, strings.Index(upSQL, historyAlter), strings.Index(upSQL, playerNormalize))
	assert.Less(t, strings.Index(upSQL, playerNormalize), strings.Index(upSQL, playerAlter))
}

func TestReducePlayerMetricTimestampPrecisionDown_RestoresMicrosecondColumnType(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000042_reduce_player_metric_timestamp_precision.down.sql")

	assert.Contains(t, downSQL, "ALTER TABLE players MODIFY COLUMN data_collected_at TIMESTAMP(6) NULL;")
	assert.Contains(t, downSQL, "ALTER TABLE player_metric_histories MODIFY COLUMN data_collected_at TIMESTAMP(6) NOT NULL;")
}

func TestCreateCoursesUp_コースマスタとレコードを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000030_create_courses.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE course_classes")
	assert.Contains(t, upSQL, "('extra', 6)")
	assert.Contains(t, upSQL, "CREATE TABLE courses")
	assert.Contains(t, upSQL, "name VARCHAR(255) NOT NULL")
	assert.Contains(t, upSQL, "is_deleted BOOLEAN NOT NULL DEFAULT FALSE")
	assert.Contains(t, upSQL, "CREATE TABLE player_course_records")
	assert.Contains(t, upSQL, "CHECK (score BETWEEN 0 AND 3030000)")
	assert.Contains(t, upSQL, "PRIMARY KEY (player_id, course_id)")
}

func TestCreateCoursesDown_参照順の逆順で削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000030_create_courses.down.sql")

	// Then
	recordsIndex := strings.Index(downSQL, "DROP TABLE IF EXISTS player_course_records")
	coursesIndex := strings.Index(downSQL, "DROP TABLE IF EXISTS courses")
	classesIndex := strings.Index(downSQL, "DROP TABLE IF EXISTS course_classes")
	assert.Less(t, recordsIndex, coursesIndex)
	assert.Less(t, coursesIndex, classesIndex)
}

func TestRemoveCreatedAtFromCourses_コースマスタの作成日時を削除する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000031_remove_created_at_from_courses.up.sql")
	downSQL := readNormalizedMigrationSQL(t, "000031_remove_created_at_from_courses.down.sql")

	// Then
	assert.Contains(t, upSQL, "ALTER TABLE courses DROP COLUMN created_at")
	assert.Contains(t, downSQL, "ALTER TABLE courses ADD COLUMN created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP AFTER is_deleted")
}

func TestIdentifySPHonorsByImageURLUp_手動で変更した名称を優先して重複を統合する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000032_identify_sp_honors_by_image_url.up.sql")

	// Then
	assert.Contains(t, upSQL, "SET image_url = TRIM(image_url) WHERE image_url IS NOT NULL")
	assert.Contains(t, upSQL, "PARTITION BY image_url")
	assert.Contains(t, upSQL, ") AS honor_rank")
	assert.Contains(t, upSQL, "WHERE ranked.honor_rank = 1")
	assert.NotContains(t, upSQL, "AS row_number")
	assert.Contains(t, upSQL, "CASE WHEN name = SUBSTRING_INDEX(SUBSTRING_INDEX(SUBSTRING_INDEX(image_url, '#', 1), '?', 1), '/', -1) THEN 1 ELSE 0 END")
	assert.Contains(t, upSQL, "UPDATE player_honors AS ph")
	assert.Contains(t, upSQL, "SET ph.honor_id = keepers.keep_id")
	assert.Contains(t, upSQL, "DELETE duplicated FROM honors AS duplicated")
	assert.Contains(t, upSQL, "ADD UNIQUE KEY unique_honor_image_url (image_url)")
	assert.Less(
		t,
		strings.Index(upSQL, "SET image_url = TRIM(image_url)"),
		strings.Index(upSQL, "PARTITION BY image_url"),
	)
	assert.Less(
		t,
		strings.Index(upSQL, "DELETE duplicated FROM honors AS duplicated"),
		strings.Index(upSQL, "ADD UNIQUE KEY unique_honor_image_url (image_url)"),
	)
}

func TestIdentifySPHonorsByImageURLDown_imageURLの一意制約を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000032_identify_sp_honors_by_image_url.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP INDEX unique_honor_image_url")
}

func TestAddDisplayIDToCoursesUp_既存コースへ一意な表示用IDを採番する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000033_add_display_id_to_courses.up.sql")

	// Then
	assert.Contains(t, upSQL, "ADD COLUMN display_id CHAR(16) NULL AFTER id")
	assert.Contains(t, upSQL, "LOWER(HEX(RANDOM_BYTES(8)))")
	assert.Contains(t, upSQL, "MODIFY COLUMN display_id CHAR(16) NOT NULL")
	assert.Contains(t, upSQL, "ADD UNIQUE KEY uq_courses_display_id (display_id)")
	assert.Less(t, strings.Index(upSQL, "LOWER(HEX(RANDOM_BYTES(8)))"), strings.Index(upSQL, "MODIFY COLUMN display_id"))
}

func TestAddDisplayIDToCoursesDown_表示用IDを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000033_add_display_id_to_courses.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP INDEX uq_courses_display_id")
	assert.Contains(t, downSQL, "DROP COLUMN display_id")
}

func TestCreateRecordFiltersUp_保存済みフィルタテーブルを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000034_create_record_filters.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE record_filters")
	assert.Contains(t, upSQL, "id BINARY(16) NOT NULL")
	assert.Contains(t, upSQL, "user_id INT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "name VARCHAR(30) NOT NULL")
	assert.Contains(t, upSQL, "filter_value_gzip BLOB NOT NULL")
	assert.Contains(t, upSQL, "is_worldsend BOOLEAN NOT NULL DEFAULT FALSE")
	assert.Contains(t, upSQL, "created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP")
	assert.Contains(t, upSQL, "updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP")
	assert.Contains(t, upSQL, "PRIMARY KEY (id)")
	assert.Contains(t, upSQL, "FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE")
	assert.Contains(t, upSQL, "INDEX idx_record_filters_user_updated_id (user_id, updated_at DESC, id ASC)")
	assert.NotContains(t, upSQL, "UNIQUE KEY")
}

func TestCreateRecordFiltersDown_保存済みフィルタテーブルを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000034_create_record_filters.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP TABLE IF EXISTS record_filters")
}

func TestSchemaMySQL_保存済みフィルタテーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `record_filters`")
	assert.Contains(t, schemaSQL, "`id` binary(16) NOT NULL")
	assert.Contains(t, schemaSQL, "KEY `idx_record_filters_user_updated_id` (`user_id`,`updated_at` DESC,`id`)")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_record_filters_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE")
}

func TestCreatePlayerLatestUpdatesUp_プレイヤーごとの最新登録結果テーブルを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000035_create_player_latest_updates.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE player_latest_updates")
	assert.Contains(t, upSQL, "player_id MEDIUMINT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "schema_version INT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "result_gzip MEDIUMBLOB NOT NULL")
	assert.Contains(t, upSQL, "source_updated_at DATETIME(6) NOT NULL")
	assert.Contains(t, upSQL, "imported_at DATETIME(6) NOT NULL")
	assert.Contains(t, upSQL, "body_hash CHAR(64) NOT NULL")
	assert.Contains(t, upSQL, "PRIMARY KEY (player_id)")
	assert.Contains(t, upSQL, "FOREIGN KEY (player_id) REFERENCES players(id) ON DELETE CASCADE")
}

func TestCreatePlayerLatestUpdatesDown_最新登録結果テーブルを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000035_create_player_latest_updates.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP TABLE IF EXISTS player_latest_updates")
}

func TestSchemaMySQL_プレイヤー最新登録結果テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `player_latest_updates`")
	assert.Contains(t, schemaSQL, "`result_gzip` mediumblob NOT NULL")
	assert.Contains(t, schemaSQL, "PRIMARY KEY (`player_id`,`source_updated_at`)")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_player_latest_updates_player` FOREIGN KEY (`player_id`) REFERENCES `players` (`id`) ON DELETE CASCADE")
}

func TestRetainPlayerUpdateHistory_収集日時を世代キーにする(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000050_retain_player_update_history.up.sql")
	downSQL := readNormalizedMigrationSQL(t, "000050_retain_player_update_history.down.sql")

	// Then
	assert.Contains(t, upSQL, "ADD PRIMARY KEY (player_id, source_updated_at)")
	assert.Contains(t, downSQL, "older.source_updated_at < newer.source_updated_at")
	assert.Contains(t, downSQL, "ADD PRIMARY KEY (player_id)")
}

func TestExpandAPITokensUp_既存トークンを保持して複数発行に対応する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000038_expand_api_tokens.up.sql")

	// Then
	assert.Contains(t, upSQL, "ADD COLUMN name VARCHAR(50) NOT NULL DEFAULT '既存のトークン'")
	assert.Contains(t, upSQL, "ADD COLUMN token_prefix CHAR(5) NULL")
	assert.Contains(t, upSQL, "ADD COLUMN last_used_at DATETIME NULL")
	assert.Contains(t, upSQL, "DROP INDEX uq_api_tokens_user_id")
	assert.Contains(t, upSQL, "ADD UNIQUE KEY uq_api_tokens_user_name (user_id, name)")
	assert.NotContains(t, upSQL, "UPDATE api_tokens SET name")
	assert.NotContains(t, upSQL, "UPDATE api_tokens SET hashed_token")
	assert.NotContains(t, upSQL, "DELETE FROM api_tokens")
}

func TestExpandAPITokensDown_1ユーザー1トークンへ戻す(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000038_expand_api_tokens.down.sql")

	// Then
	assert.Contains(t, downSQL, "ROW_NUMBER() OVER ( PARTITION BY user_id ORDER BY created_at DESC, id DESC )")
	assert.Contains(t, downSQL, "ADD UNIQUE KEY uq_api_tokens_user_id (user_id)")
	assert.Contains(t, downSQL, "DROP COLUMN last_used_at")
	assert.Contains(t, downSQL, "DROP COLUMN token_prefix")
	assert.Contains(t, downSQL, "DROP COLUMN name")
}

func TestAddAPITokenPermissionUp_既存トークンをreadWriteへ移行する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000048_add_api_token_permission.up.sql")

	assert.Contains(t, upSQL, "ADD COLUMN permission VARCHAR(10) NOT NULL DEFAULT 'read_write'")
	assert.Contains(t, upSQL, "ADD CONSTRAINT chk_api_tokens_permission CHECK (permission IN ('read', 'read_write'))")
}

func TestAddAPITokenPermissionDown_権限列と制約を削除する(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000048_add_api_token_permission.down.sql")

	assert.Contains(t, downSQL, "DROP CHECK chk_api_tokens_permission")
	assert.Contains(t, downSQL, "DROP COLUMN permission")
}

func TestSchemaMySQL_APIトークンの複数発行用カラムを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "`name` varchar(50)")
	assert.Contains(t, schemaSQL, "NOT NULL DEFAULT '既存のトークン'")
	assert.Contains(t, schemaSQL, "`token_prefix` char(5)")
	assert.Contains(t, schemaSQL, "`last_used_at` datetime DEFAULT NULL")
	assert.Contains(t, schemaSQL, "UNIQUE KEY `uq_api_tokens_user_name` (`user_id`,`name`)")
	assert.NotContains(t, schemaSQL, "UNIQUE KEY `uq_api_tokens_user_id` (`user_id`)")
	assert.Contains(t, schemaSQL, "`permission` varchar(10)")
	assert.Contains(t, schemaSQL, "NOT NULL DEFAULT 'read_write'")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_api_tokens_permission`")
}

func TestCreateSystemMaintenanceUp_単一行のメンテナンス状態を作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000039_create_system_maintenance.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE system_maintenance")
	assert.Contains(t, upSQL, "id TINYINT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "enabled BOOLEAN NOT NULL")
	assert.Contains(t, upSQL, "comment VARCHAR(1000) NOT NULL DEFAULT ''")
	assert.Contains(t, upSQL, "updated_by_user_id INT UNSIGNED NULL")
	assert.Contains(t, upSQL, "updated_at DATETIME(6) NOT NULL")
	assert.Contains(t, upSQL, "PRIMARY KEY (id)")
	assert.Contains(t, upSQL, "FOREIGN KEY (updated_by_user_id) REFERENCES users (id) ON DELETE SET NULL")
	assert.Contains(t, upSQL, "CHECK (id = 1)")
	assert.Contains(
		t,
		upSQL,
		"INSERT INTO system_maintenance (id, enabled, comment, updated_by_user_id, updated_at) VALUES (1, FALSE, '', NULL, UTC_TIMESTAMP(6))",
	)
}

func TestCreateSystemMaintenanceDown_メンテナンス状態を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000039_create_system_maintenance.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP TABLE IF EXISTS system_maintenance")
}

func TestSchemaMySQL_メンテナンス状態テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `system_maintenance`")
	assert.Contains(t, schemaSQL, "`id` tinyint unsigned NOT NULL")
	assert.Contains(t, schemaSQL, "`enabled` tinyint(1) NOT NULL")
	assert.Contains(t, schemaSQL, "`comment` varchar(1000)")
	assert.Contains(t, schemaSQL, "`updated_by_user_id` int unsigned DEFAULT NULL")
	assert.Contains(t, schemaSQL, "`updated_at` datetime(6) NOT NULL")
	assert.Contains(t, schemaSQL, "PRIMARY KEY (`id`)")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_system_maintenance_updated_by_user` FOREIGN KEY (`updated_by_user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_system_maintenance_singleton` CHECK ((`id` = 1))")
}

func TestSplitGoalInvertFlagsUp_既存値を実数値と割合の両方へ引き継ぐ(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000040_split_goal_invert_flags.up.sql")

	// Then
	assert.Contains(t, upSQL, "CHANGE COLUMN invert invert_value BOOLEAN NOT NULL DEFAULT FALSE")
	assert.Contains(t, upSQL, "ADD COLUMN invert_percentage BOOLEAN NOT NULL DEFAULT FALSE AFTER invert_value")
	assert.Contains(t, upSQL, "UPDATE goals SET invert_percentage = invert_value")
	assert.Less(t,
		strings.Index(upSQL, "ADD COLUMN invert_percentage"),
		strings.Index(upSQL, "UPDATE goals SET invert_percentage = invert_value"),
	)
}

func TestSplitGoalInvertFlagsDown_実数値側を旧カラムへ戻す(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000040_split_goal_invert_flags.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP COLUMN invert_percentage")
	assert.Contains(t, downSQL, "CHANGE COLUMN invert_value invert BOOLEAN NOT NULL DEFAULT FALSE")
	assert.Less(t,
		strings.Index(downSQL, "DROP COLUMN invert_percentage"),
		strings.Index(downSQL, "CHANGE COLUMN invert_value invert"),
	)
}

func TestAddGoalGaugeStartUp_既存目標は0から始まり達成率へ適用しない(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000062_add_goal_gauge_start.up.sql")

	// Then
	assert.Contains(t, upSQL, "ADD COLUMN gauge_start DECIMAL(16,3) NOT NULL DEFAULT 0 AFTER invert_percentage")
	assert.Contains(t, upSQL, "ADD COLUMN apply_gauge_start_to_percentage BOOLEAN NOT NULL DEFAULT FALSE AFTER gauge_start")
}

func TestAddGoalGaugeStartDown_追加したカラムを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000062_add_goal_gauge_start.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP COLUMN apply_gauge_start_to_percentage")
	assert.Contains(t, downSQL, "DROP COLUMN gauge_start")
}

func TestSchemaMySQL_目標はゲージのスタート位置と達成率への適用有無を持つ(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "`gauge_start` decimal(16,3) NOT NULL DEFAULT '0.000'")
	assert.Contains(t, schemaSQL, "`apply_gauge_start_to_percentage` tinyint(1) NOT NULL DEFAULT '0'")
}

func TestSchemaMySQL_目標の反転フラグを実数値と割合で分ける(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "`invert_value` tinyint(1) NOT NULL DEFAULT '0'")
	assert.Contains(t, schemaSQL, "`invert_percentage` tinyint(1) NOT NULL DEFAULT '0'")
	assert.NotContains(t, schemaSQL, "`invert` tinyint(1)")
}

func TestAddFullChainCountGoalUp_成果種別を追加する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000045_add_fullchain_count_goal.up.sql")

	// Then
	assert.Equal(t, "INSERT INTO achievement_types (code) VALUES ('fullchain_count');", upSQL)
}

func TestAddFullChainCountGoalDown_目標を暗黙に削除しない(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000045_add_fullchain_count_goal.down.sql")

	// Then
	assert.Equal(t, "DELETE FROM achievement_types WHERE code = 'fullchain_count';", downSQL)
	assert.NotContains(t, downSQL, "DELETE FROM goals")
	assert.NotContains(t, downSQL, "DELETE g FROM goals")
}

func TestAddRatingCountGoalUp_成果種別を追加する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000046_add_rating_count_goal.up.sql")

	assert.Equal(t, "INSERT INTO achievement_types (code) VALUES ('rating_count');", upSQL)
}

func TestAddRatingCountGoalDown_目標を暗黙に削除しない(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000046_add_rating_count_goal.down.sql")

	assert.Equal(t, "DELETE FROM achievement_types WHERE code = 'rating_count';", downSQL)
	assert.NotContains(t, downSQL, "DELETE FROM goals")
	assert.NotContains(t, downSQL, "DELETE g FROM goals")
}

func TestExpandPlayerIDUp_参照先と参照元をINTへ拡張する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000047_expand_player_id.up.sql")

	assert.Contains(t, upSQL, "ALTER TABLE players MODIFY COLUMN id INT UNSIGNED NOT NULL AUTO_INCREMENT")
	assertPlayerIDReferences(t, upSQL, "INT")
}

func TestExpandPlayerIDDown_参照先と参照元をMEDIUMINTへ戻す(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000047_expand_player_id.down.sql")

	assert.Contains(t, downSQL, "ALTER TABLE players MODIFY COLUMN id MEDIUMINT UNSIGNED NOT NULL AUTO_INCREMENT")
	assertPlayerIDReferences(t, downSQL, "MEDIUMINT")
}

func TestExpandPlayerIDDown_StrictSQLModeを型縮小前に検証する(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000047_expand_player_id.down.sql")
	cleanupBeforeCheck := "DROP TEMPORARY TABLE IF EXISTS migration_require_strict_sql_mode;"
	createCheckTable := "CREATE TEMPORARY TABLE migration_require_strict_sql_mode"
	strictCheck := "INSERT INTO migration_require_strict_sql_mode (enabled) SELECT FIND_IN_SET('STRICT_ALL_TABLES', @@SESSION.sql_mode) > 0 OR FIND_IN_SET('STRICT_TRANS_TABLES', @@SESSION.sql_mode) > 0;"
	cleanupAfterCheck := "DROP TEMPORARY TABLE migration_require_strict_sql_mode;"
	firstForeignKeyDrop := "ALTER TABLE users DROP FOREIGN KEY fk_users_player_id;"

	assert.Contains(t, downSQL, "CONSTRAINT chk_migration_require_strict_sql_mode CHECK (enabled = TRUE)")
	assert.Contains(t, downSQL, strictCheck)
	assert.Less(t, strings.Index(downSQL, cleanupBeforeCheck), strings.Index(downSQL, createCheckTable))
	assert.Less(t, strings.Index(downSQL, createCheckTable), strings.Index(downSQL, strictCheck))
	assert.Less(t, strings.Index(downSQL, strictCheck), strings.Index(downSQL, cleanupAfterCheck))
	assert.Less(t, strings.Index(downSQL, strictCheck), strings.Index(downSQL, firstForeignKeyDrop))
}

func TestCreatePossessionsAndAddPlayerPossessionUp_固定IDマスタと外部キーを追加する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000049_create_possessions_and_add_player_possession.up.sql")

	assert.Contains(t, upSQL, "CREATE TABLE possessions ( id TINYINT UNSIGNED NOT NULL, name VARCHAR(10) NOT NULL")
	assert.Contains(t, upSQL, "PRIMARY KEY (id)")
	assert.Contains(t, upSQL, "UNIQUE KEY uq_possessions_name (name)")
	assert.Contains(t, upSQL, "INSERT INTO possessions (id, name) VALUES (1, 'normal'), (2, 'silver'), (3, 'gold'), (4, 'platina'), (5, 'rainbow')")
	assert.NotContains(t, upSQL, "AUTO_INCREMENT")
	assert.Contains(t, upSQL, "ADD COLUMN possession_id TINYINT UNSIGNED NOT NULL DEFAULT 1 AFTER class_emblem_base_id")
	assert.Contains(t, upSQL, "ADD CONSTRAINT fk_players_possession_id FOREIGN KEY (possession_id) REFERENCES possessions(id)")
	assert.Less(t, strings.Index(upSQL, "CREATE TABLE possessions"), strings.Index(upSQL, "ALTER TABLE players"))
}

func TestCreatePossessionsAndAddPlayerPossessionDown_外部キーから順に削除する(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000049_create_possessions_and_add_player_possession.down.sql")

	assert.Contains(t, downSQL, "ALTER TABLE players DROP FOREIGN KEY fk_players_possession_id")
	assert.Contains(t, downSQL, "DROP INDEX idx_players_possession_id")
	assert.Contains(t, downSQL, "DROP COLUMN possession_id")
	assert.Contains(t, downSQL, "DROP TABLE possessions")
	assert.Less(t, strings.Index(downSQL, "DROP COLUMN possession_id"), strings.Index(downSQL, "DROP TABLE possessions"))
}

func TestSchemaMySQL_ポゼッションマスタと参照列を含む(t *testing.T) {
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	assert.Contains(t, schemaSQL, "CREATE TABLE `possessions`")
	assert.Contains(t, schemaSQL, "`id` tinyint unsigned NOT NULL")
	assert.Contains(t, schemaSQL, "`name` varchar(10)")
	assert.Contains(t, schemaSQL, "`possession_id` tinyint unsigned NOT NULL DEFAULT '1'")
	assert.Contains(t, schemaSQL, "KEY `idx_players_possession_id` (`possession_id`)")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_players_possession_id` FOREIGN KEY (`possession_id`) REFERENCES `possessions` (`id`)")
}

func TestAddRecalculatedMasterFingerprintToPlayersUp_NULL許容のASCII列を追加する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000055_add_recalculated_master_fingerprint_to_players.up.sql")

	assert.Contains(t, upSQL, "ALTER TABLE players ADD COLUMN recalculated_master_fingerprint CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL")
	assert.NotContains(t, upSQL, "INDEX")
}

func TestAddRecalculatedMasterFingerprintToPlayersDown_列を削除する(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000055_add_recalculated_master_fingerprint_to_players.down.sql")

	assert.Contains(t, downSQL, "ALTER TABLE players DROP COLUMN recalculated_master_fingerprint")
}

func TestSchemaMySQL_再計算済みフィンガープリント列を含む(t *testing.T) {
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	assert.Contains(t, schemaSQL, "`recalculated_master_fingerprint` char(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL")
}

func assertPlayerIDReferences(t *testing.T, migrationSQL, columnType string) {
	t.Helper()

	references := []struct {
		tableName   string
		constraint  string
		nullability string
		onDelete    string
	}{
		{"users", "fk_users_player_id", "NULL", "SET NULL"},
		{"player_course_records", "fk_player_course_records_player", "NOT NULL", "CASCADE"},
		{"player_favorite_songs", "fk_player_favorite_songs_player_id", "NOT NULL", "CASCADE"},
		{"player_honors", "player_honors_ibfk_1", "NOT NULL", "CASCADE"},
		{"player_latest_updates", "fk_player_latest_updates_player", "NOT NULL", "CASCADE"},
		{"player_locked_songs", "fk_player_locked_songs_player_id", "NOT NULL", "CASCADE"},
		{"player_metric_histories", "fk_player_metric_histories_player", "NOT NULL", "CASCADE"},
		{"player_record_histories", "fk_player_record_histories_player", "NOT NULL", "CASCADE"},
		{"player_records", "player_records_ibfk_1", "NOT NULL", "CASCADE"},
		{"player_worldsend_record_histories", "fk_player_worldsend_record_histories_player", "NOT NULL", "CASCADE"},
		{"player_worldsend_records", "player_worldsend_records_ibfk_1", "NOT NULL", "CASCADE"},
	}

	for _, ref := range references {
		assert.Contains(t, migrationSQL, "ALTER TABLE "+ref.tableName+" DROP FOREIGN KEY "+ref.constraint)
		assert.Contains(t, migrationSQL, "ALTER TABLE "+ref.tableName+" MODIFY COLUMN player_id "+columnType+" UNSIGNED "+ref.nullability)
		assert.Contains(t, migrationSQL, "ALTER TABLE "+ref.tableName+" ADD CONSTRAINT "+ref.constraint+" FOREIGN KEY (player_id) REFERENCES players(id) ON DELETE "+ref.onDelete)
	}
}

func TestAddShortNameToGenresAndVersionsUp_Wiki準拠の超ショート名を投入して必須化する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000057_add_short_name_to_genres_and_versions.up.sql")
	shortNames := []struct {
		tableName string
		name      string
		shortName string
	}{
		{"genres", "POPS & ANIME", "P&A"},
		{"genres", "niconico", "nico"},
		{"genres", "東方Project", "東方"},
		{"genres", "VARIETY", "VAR"},
		{"genres", "イロドリミドリ", "イロ"},
		{"genres", "ゲキマイ", "撃舞"},
		{"genres", "ORIGINAL", "ORI"},
		{"versions", "CHUNITHM", "ORI"},
		{"versions", "CHUNITHM PLUS", "ORI+"},
		{"versions", "CHUNITHM AIR", "AIR"},
		{"versions", "CHUNITHM AIR PLUS", "AIR+"},
		{"versions", "CHUNITHM STAR", "STR"},
		{"versions", "CHUNITHM STAR PLUS", "STR+"},
		{"versions", "CHUNITHM AMAZON", "AMZ"},
		{"versions", "CHUNITHM AMAZON PLUS", "AMZ+"},
		{"versions", "CHUNITHM CRYSTAL", "CRY"},
		{"versions", "CHUNITHM CRYSTAL PLUS", "CRY+"},
		{"versions", "CHUNITHM PARADISE", "PAR"},
		{"versions", "CHUNITHM PARADISE LOST", "PAR×"},
		{"versions", "CHUNITHM NEW", "NEW"},
		{"versions", "CHUNITHM NEW PLUS", "NEW+"},
		{"versions", "CHUNITHM SUN", "SUN"},
		{"versions", "CHUNITHM SUN PLUS", "SUN+"},
		{"versions", "CHUNITHM LUMINOUS", "LMN"},
		{"versions", "CHUNITHM LUMINOUS PLUS", "LMN+"},
		{"versions", "CHUNITHM VERSE", "VRS"},
		{"versions", "CHUNITHM X-VERSE", "XVRS"},
		{"versions", "CHUNITHM X-VERSE-X", "XVSX"},
		{"versions", "CHUNITHM Mate", "MAT"},
	}

	// Then
	for _, tableName := range []string{"genres", "versions"} {
		assert.Contains(t, upSQL, "ALTER TABLE "+tableName+" ADD COLUMN short_name VARCHAR(10) NULL AFTER name")
		assert.Contains(t, upSQL, "ALTER TABLE "+tableName+" MODIFY COLUMN short_name VARCHAR(10) NOT NULL, ADD UNIQUE KEY uq_"+tableName+"_short_name (short_name)")
	}
	for _, sn := range shortNames {
		assert.Contains(t, upSQL, "UPDATE "+sn.tableName+" SET short_name = '"+sn.shortName+"' WHERE name = '"+sn.name+"'")
	}
}

func TestAddShortNameToGenresAndVersionsDown_超ショート名列を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000057_add_short_name_to_genres_and_versions.down.sql")

	// Then
	assert.Contains(t, downSQL, "ALTER TABLE versions DROP INDEX uq_versions_short_name, DROP COLUMN short_name")
	assert.Contains(t, downSQL, "ALTER TABLE genres DROP INDEX uq_genres_short_name, DROP COLUMN short_name")
}

func TestSchemaMySQL_ジャンルとバージョンの超ショート名列を含む(t *testing.T) {
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	for _, tableName := range []string{"genres", "versions"} {
		// 両テーブルの列定義は同一文字列のため、テーブルごとのCREATE TABLE定義内で検証する
		start := strings.Index(schemaSQL, "CREATE TABLE `"+tableName+"` (")
		require.NotEqual(t, -1, start)
		tableSQL, _, found := strings.Cut(schemaSQL[start:], ") ENGINE=")
		require.True(t, found)

		assert.Contains(t, tableSQL, "`short_name` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL")
		assert.Contains(t, tableSQL, "UNIQUE KEY `uq_"+tableName+"_short_name` (`short_name`)")
	}
}

func TestCreatePlayerCourseRecordHistoriesUp_コース記録履歴テーブルを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000065_create_player_course_record_histories.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE player_course_record_histories")
	assert.Contains(t, upSQL, "player_id INT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "PRIMARY KEY (player_id, course_id, updated_at)")
	assert.Contains(t, upSQL, "FOREIGN KEY (player_id) REFERENCES players (id) ON DELETE CASCADE")
	assert.Contains(t, upSQL, "CHECK (score BETWEEN 0 AND 3030000)")
}

func TestCreatePlayerCourseRecordHistoriesDown_コース記録履歴テーブルを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000065_create_player_course_record_histories.down.sql")

	// Then
	assert.Equal(t, "DROP TABLE IF EXISTS player_course_record_histories;", downSQL)
}

func TestSchemaMySQL_コース記録履歴テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `player_course_record_histories`")
	assert.Contains(t, schemaSQL, "PRIMARY KEY (`player_id`,`course_id`,`updated_at`)")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_player_course_record_histories_score` CHECK ((`score` between 0 and 3030000))")
}

func TestCreateCourseStatsByRatingBandUp_コース統計テーブルを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000066_create_course_stats_by_rating_band.up.sql")

	// Then: コースには公式のランク区分がないため、ランク分布の列は持たない。
	assert.Contains(t, upSQL, "CREATE TABLE course_stats_by_rating_band")
	assert.Contains(t, upSQL, "PRIMARY KEY (course_id, rating_band_id)")
	assert.Contains(t, upSQL, "average_score DOUBLE NULL")
	assert.Contains(t, upSQL, "median_score DOUBLE NULL")
	assert.Contains(t, upSQL, "FOREIGN KEY (rating_band_id) REFERENCES rating_bands (id)")
	assert.NotContains(t, upSQL, "rank_")
}

func TestCreateCourseStatsByRatingBandDown_コース統計テーブルを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000066_create_course_stats_by_rating_band.down.sql")

	// Then
	assert.Equal(t, "DROP TABLE IF EXISTS course_stats_by_rating_band;", downSQL)
}

func TestSchemaMySQL_コース統計テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `course_stats_by_rating_band`")
	assert.Contains(t, schemaSQL, "PRIMARY KEY (`course_id`,`rating_band_id`)")
}

func TestCreateChartConstantResearchSettingUp_無効状態の単一行を作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000081_create_chart_constant_research_setting.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE chart_constant_research_setting")
	assert.Contains(t, upSQL, "enabled BOOLEAN NOT NULL")
	assert.Contains(t, upSQL, "FOREIGN KEY (updated_by_user_id) REFERENCES users (id) ON DELETE SET NULL")
	assert.Contains(t, upSQL, "CHECK (id = 1)")
	assert.Contains(
		t,
		upSQL,
		"INSERT INTO chart_constant_research_setting (id, enabled, updated_by_user_id, updated_at) VALUES (1, FALSE, NULL, UTC_TIMESTAMP(6))",
	)
}

func TestCreateChartConstantResearchSettingDown_設定を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000081_create_chart_constant_research_setting.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP TABLE IF EXISTS chart_constant_research_setting")
}

func TestSchemaMySQL_譜面定数調査の送信設定テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `chart_constant_research_setting`")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_chart_constant_research_setting_updated_by_user` FOREIGN KEY (`updated_by_user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_chart_constant_research_setting_singleton` CHECK ((`id` = 1))")
}

func TestCreateSongBatchScheduleSettingUp_停止していない単一行を作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000083_create_song_batch_schedule_setting.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE song_batch_schedule_setting")
	assert.Contains(t, upSQL, "paused BOOLEAN NOT NULL")
	assert.Contains(t, upSQL, "FOREIGN KEY (updated_by_user_id) REFERENCES users (id) ON DELETE SET NULL")
	assert.Contains(t, upSQL, "CHECK (id = 1)")
	assert.Contains(
		t,
		upSQL,
		"INSERT INTO song_batch_schedule_setting (id, paused, updated_by_user_id, updated_at) VALUES (1, FALSE, NULL, UTC_TIMESTAMP(6))",
	)
}

func TestCreateSongBatchScheduleSettingDown_設定を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000083_create_song_batch_schedule_setting.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP TABLE IF EXISTS song_batch_schedule_setting")
}

func TestSchemaMySQL_楽曲バッチの定期実行設定テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `song_batch_schedule_setting`")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_song_batch_schedule_setting_updated_by_user` FOREIGN KEY (`updated_by_user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_song_batch_schedule_setting_singleton` CHECK ((`id` = 1))")
}

func TestCreateSongBatchDatasourcesUp_取得先が未設定の全データソースを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000084_create_song_batch_datasources.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE song_batch_datasources")
	assert.Contains(t, upSQL, "location VARCHAR(500) NULL")
	assert.Contains(t, upSQL, "FOREIGN KEY (updated_by_user_id) REFERENCES users (id) ON DELETE SET NULL")
	assert.Contains(t, upSQL, "CHECK (enabled OR source_type NOT IN ('official', 'additional_songs'))")
	for _, sourceType := range []string{"official", "additional_songs", "st1027", "mainframe", "otoge_db"} {
		assert.Contains(t, upSQL, "('"+sourceType+"', TRUE, NULL, NULL, UTC_TIMESTAMP(6))")
	}
}

func TestCreateSongBatchDatasourcesDown_設定を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000084_create_song_batch_datasources.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP TABLE IF EXISTS song_batch_datasources")
}

func TestSchemaMySQL_楽曲バッチのデータソース設定テーブルを含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "CREATE TABLE `song_batch_datasources`")
	assert.Contains(t, schemaSQL, "PRIMARY KEY (`source_type`)")
	assert.Contains(t, schemaSQL, "CONSTRAINT `fk_song_batch_datasources_updated_by_user` FOREIGN KEY (`updated_by_user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_song_batch_datasources_enabled` CHECK ((`enabled` in (0,1)))")
	assert.Contains(t, schemaSQL, "CONSTRAINT `chk_song_batch_datasources_source_type` CHECK (((`source_type` collate utf8mb4_0900_bin) in (_utf8mb4'official',_utf8mb4'additional_songs',_utf8mb4'st1027',_utf8mb4'mainframe',_utf8mb4'otoge_db')))")
}

func TestAddScheduledStartToSystemMaintenanceUp_開始予約日時を追加する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000086_add_scheduled_start_to_system_maintenance.up.sql")

	// Then
	assert.Contains(t, upSQL, "ALTER TABLE system_maintenance ADD COLUMN scheduled_start_at DATETIME(6) NULL AFTER comment")
}

func TestAddScheduledStartToSystemMaintenanceDown_予約を旧仕様の状態へ畳み込んでから列を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000086_add_scheduled_start_to_system_maintenance.down.sql")
	startedStatement := "UPDATE system_maintenance SET enabled = TRUE WHERE scheduled_start_at IS NOT NULL AND scheduled_start_at <= UTC_TIMESTAMP(6);"
	clearStatement := "UPDATE system_maintenance SET comment = '' WHERE enabled = FALSE;"
	dropStatement := "ALTER TABLE system_maintenance DROP COLUMN scheduled_start_at;"

	// When
	startedIndex := strings.Index(downSQL, startedStatement)
	clearIndex := strings.Index(downSQL, clearStatement)
	dropIndex := strings.Index(downSQL, dropStatement)

	// Then
	require.NotEqual(t, -1, startedIndex)
	require.NotEqual(t, -1, clearIndex)
	require.NotEqual(t, -1, dropIndex)
	assert.Less(t, startedIndex, clearIndex)
	assert.Less(t, clearIndex, dropIndex)
}

func TestSchemaMySQL_メンテナンスの開始予約日時を含む(t *testing.T) {
	// Given
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Contains(t, schemaSQL, "`comment` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', `scheduled_start_at` datetime(6) DEFAULT NULL, `updated_by_user_id` int unsigned DEFAULT NULL")
}

func TestCreatePlayerDataBatchJobsUp_実行履歴テーブルを作成する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000082_create_player_data_batch_jobs.up.sql")

	// Then
	assert.Contains(t, upSQL, "CREATE TABLE player_data_batch_jobs")
	assert.Contains(t, upSQL, "id BINARY(16) NOT NULL")
	assert.Contains(t, upSQL, "error_message VARCHAR(1000) NULL")
	assert.Contains(t, upSQL, "FOREIGN KEY (requested_by_user_id) REFERENCES users (id) ON DELETE SET NULL")
	assert.Contains(t, upSQL, "INDEX idx_player_data_batch_jobs_started_at (started_at)")
	assert.Contains(t, upSQL, "INDEX idx_player_data_batch_jobs_status (status)")
}

func TestCreatePlayerDataBatchJobsDown_実行履歴テーブルを削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000082_create_player_data_batch_jobs.down.sql")

	// Then
	assert.Equal(t, "DROP TABLE IF EXISTS player_data_batch_jobs;", downSQL)
}

func TestAllowDisablingAdditionalSongsUp_公式データだけを止められなくする(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000085_allow_disabling_additional_songs.up.sql")

	// Then
	assert.Contains(t, upSQL, "DROP CHECK chk_song_batch_datasources_required_enabled")
	assert.Contains(t, upSQL, "ADD CONSTRAINT chk_song_batch_datasources_official_enabled CHECK (enabled OR source_type <> 'official')")
}

func TestAllowDisablingAdditionalSongsDown_止めた追加楽曲を有効へ戻してから旧制約を付け直す(t *testing.T) {
	// Given: 旧制約は止めた追加楽曲を許さないため、先に有効へ戻さないと制約の追加に失敗する
	downSQL := readNormalizedMigrationSQL(t, "000085_allow_disabling_additional_songs.down.sql")
	updateStatement := "UPDATE song_batch_datasources SET enabled = TRUE WHERE source_type = 'additional_songs' AND NOT enabled;"
	addConstraint := "ADD CONSTRAINT chk_song_batch_datasources_required_enabled CHECK (enabled OR source_type NOT IN ('official', 'additional_songs'))"

	// When
	updateIndex := strings.Index(downSQL, updateStatement)
	addIndex := strings.Index(downSQL, addConstraint)

	// Then
	assert.NotEqual(t, -1, updateIndex)
	assert.NotEqual(t, -1, addIndex)
	assert.Less(t, updateIndex, addIndex)
	assert.Contains(t, downSQL, "DROP CHECK chk_song_batch_datasources_official_enabled")
}

func TestRestrictSongBatchDatasourceValuesUp_既存値を正規化してから厳密な制約を付ける(t *testing.T) {
	// Given: 旧制約は大文字・小文字や末尾の空白、全角文字の違いを区別しない照合順序で比較するため、
	// MAINFRAME や 'mainframe ' などアプリが復元できない値を許していた。
	// 旧制約と同じ照合順序で正規値と比較すれば、旧制約を通ったどの値も正規値へ写せる。
	upSQL := readNormalizedMigrationSQL(t, "000088_restrict_song_batch_datasource_values.up.sql")
	normalizeSourceType := "UPDATE song_batch_datasources SET source_type = CASE source_type WHEN 'official' THEN 'official' WHEN 'additional_songs' THEN 'additional_songs' WHEN 'st1027' THEN 'st1027' WHEN 'mainframe' THEN 'mainframe' WHEN 'otoge_db' THEN 'otoge_db' END WHERE source_type COLLATE utf8mb4_0900_bin NOT IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db');"
	normalizeEnabled := "UPDATE song_batch_datasources SET enabled = TRUE WHERE enabled NOT IN (0, 1);"
	alterTable := "ALTER TABLE song_batch_datasources"

	// When
	sourceTypeIndex := strings.Index(upSQL, normalizeSourceType)
	enabledIndex := strings.Index(upSQL, normalizeEnabled)
	alterIndex := strings.Index(upSQL, alterTable)

	// Then
	assert.NotEqual(t, -1, sourceTypeIndex)
	assert.NotEqual(t, -1, enabledIndex)
	assert.Less(t, sourceTypeIndex, alterIndex)
	assert.Less(t, enabledIndex, alterIndex)
	assert.Contains(t, upSQL, "DROP CHECK chk_song_batch_datasources_source_type")
	assert.Contains(t, upSQL, "ADD CONSTRAINT chk_song_batch_datasources_source_type CHECK (source_type COLLATE utf8mb4_0900_bin IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db'))")
	assert.Contains(t, upSQL, "ADD CONSTRAINT chk_song_batch_datasources_enabled CHECK (enabled IN (0, 1))")
}

func TestRestrictSongBatchDatasourceValuesDown_元の制約へ戻す(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000088_restrict_song_batch_datasource_values.down.sql")

	// Then
	assert.Contains(t, downSQL, "DROP CHECK chk_song_batch_datasources_enabled")
	assert.Contains(t, downSQL, "DROP CHECK chk_song_batch_datasources_source_type")
	assert.Contains(t, downSQL, "ADD CONSTRAINT chk_song_batch_datasources_source_type CHECK (source_type IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db'))")
}

func TestAddKiwamiPossessionUp_固定IDの極ポゼッションを追加する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000087_add_kiwami_possession.up.sql")

	// Then
	assert.Equal(t, "INSERT INTO possessions (id, name) VALUES (6, 'kiwami');", upSQL)
}

func TestAddKiwamiPossessionDown_極のプレイヤーを虹へ戻してからポゼッションを削除する(t *testing.T) {
	// Given: 外部キーで参照されている間は削除できないため、先にプレイヤーを虹へ戻す
	downSQL := readNormalizedMigrationSQL(t, "000087_add_kiwami_possession.down.sql")
	updateStatement := "UPDATE players SET possession_id = 5 WHERE possession_id = 6;"
	deleteStatement := "DELETE FROM possessions WHERE id = 6 AND name = 'kiwami';"

	// When
	updateIndex := strings.Index(downSQL, updateStatement)
	deleteIndex := strings.Index(downSQL, deleteStatement)

	// Then
	assert.NotEqual(t, -1, updateIndex)
	assert.NotEqual(t, -1, deleteIndex)
	assert.Less(t, updateIndex, deleteIndex)
	assert.True(t, strings.HasPrefix(downSQL, "START TRANSACTION;"))
	assert.True(t, strings.HasSuffix(downSQL, "COMMIT;"))
}

func TestAddFriendCodeHashToPlayersUp_一意制約なしのハッシュ列を追加する(t *testing.T) {
	// Given
	upSQL := readNormalizedMigrationSQL(t, "000090_add_friend_code_hash_to_players.up.sql")
	schemaSQL := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// Then
	assert.Equal(t, "ALTER TABLE players ADD COLUMN friend_code_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL;", upSQL)
	assert.Contains(t, schemaSQL, "`friend_code_hash` char(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,")
	assert.NotContains(t, schemaSQL, "KEY `uq_players_friend_code_hash`")
}

func TestAddFriendCodeHashToPlayersDown_ハッシュ列を削除する(t *testing.T) {
	// Given
	downSQL := readNormalizedMigrationSQL(t, "000090_add_friend_code_hash_to_players.down.sql")

	// Then
	assert.Equal(t, "ALTER TABLE players DROP COLUMN friend_code_hash;", downSQL)
}
