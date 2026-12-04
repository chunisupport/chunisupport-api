package repository

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminUserStatisticsQueryService_Get(t *testing.T) {
	// Given
	db := setupAdminUserStatisticsQueryServiceDB(t)
	queryService := NewAdminUserStatisticsQueryService(db)
	cutoff := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)
	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	registeredSince := time.Date(2026, 7, 2, 0, 0, 0, 0, jst)

	// When
	result, err := queryService.Get(context.Background(), cutoff, registeredSince)

	// Then
	require.NoError(t, err)
	assert.Equal(t, 5, result.TotalUsers)
	assert.Equal(t, 4, result.UsersWithPlayerData)
	assert.Equal(t, 3, result.ActivePlayerDataLast30Days)
	// 日本時間の日付で集計し、registeredSince より前の登録は含めません。
	require.Len(t, result.DailyRegistrations, 2)
	assert.Equal(t, "2026-07-02", result.DailyRegistrations[0].Date.Format(time.DateOnly))
	assert.Equal(t, 2, result.DailyRegistrations[0].Count)
	assert.Equal(t, "2026-07-03", result.DailyRegistrations[1].Date.Format(time.DateOnly))
	assert.Equal(t, 1, result.DailyRegistrations[1].Count)
}

func TestAdminUserStatisticsQueryService_Get_データがない場合はすべて0(t *testing.T) {
	// Given
	db := setupAdminUserStatisticsQueryServiceDB(t)
	_, err := db.Exec("DELETE FROM players; DELETE FROM users;")
	require.NoError(t, err)
	queryService := NewAdminUserStatisticsQueryService(db)

	// When
	result, err := queryService.Get(context.Background(), time.Now(), time.Now())

	// Then
	require.NoError(t, err)
	assert.Zero(t, result.TotalUsers)
	assert.Zero(t, result.UsersWithPlayerData)
	assert.Zero(t, result.ActivePlayerDataLast30Days)
	assert.Empty(t, result.DailyRegistrations)
}

func setupAdminUserStatisticsQueryServiceDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := mysqltest.NewDatabase(t, "")

	seedUsers(t, db, 1, 2, 3, 4, 5)
	_, err := db.Exec(
		"INSERT INTO players (id, user_id, data_collected_at, player_name, player_level, official_player_rating) VALUES (?, ?, ?, 'プレイヤー', 1, 0), (?, ?, ?, 'プレイヤー', 1, 0), (?, ?, ?, 'プレイヤー', 1, 0), (?, ?, ?, 'プレイヤー', 1, 0), (?, ?, ?, 'プレイヤー', 1, 0)",
		10, 1, time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC),
		20, 2, time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC),
		30, 3, time.Date(2026, 7, 2, 11, 59, 59, 0, time.UTC),
		40, 5, nil,
		// users.player_id が未設定でも、期間内に更新されたプレイヤーデータなら3つ目の集計対象に含めます。
		50, 4, time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC),
	)
	require.NoError(t, err)

	// 日本時間の日付境界: 2と3は 2026-07-02、4は 2026-07-03（UTCでは 2026-07-02）、1と5は登録期間前
	_, err = db.Exec(
		"UPDATE users SET created_at = CASE id WHEN 2 THEN ? WHEN 3 THEN ? WHEN 4 THEN ? ELSE ? END",
		time.Date(2026, 7, 1, 15, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 2, 14, 59, 59, 0, time.UTC),
		time.Date(2026, 7, 2, 15, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 1, 14, 59, 59, 0, time.UTC),
	)
	require.NoError(t, err)

	_, err = db.Exec(`UPDATE users u JOIN players p ON p.user_id = u.id SET u.player_id = p.id WHERE u.id <> 4`)
	require.NoError(t, err)
	return db
}
