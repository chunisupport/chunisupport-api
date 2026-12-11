package repository

import (
	"context"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserUpdatedAtQueryService_FindByUsername(t *testing.T) {
	// Given
	db := setupUserUpdatedAtQueryServiceDB(t)
	service := NewUserUpdatedAtQueryService()

	// When
	result, err := service.FindByUsername(context.Background(), db, "tester")

	// Then
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.User)
	assert.Equal(t, "tester", result.User.Username.String())
	require.NotNil(t, result.PlayerUpdatedAt)
	assert.Equal(t, time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), result.PlayerUpdatedAt.UTC())
	require.NotNil(t, result.RecordsUpdatedAt)
	assert.Equal(t, time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC), result.RecordsUpdatedAt.UTC())
}

func TestUserUpdatedAtQueryService_FindByUsername_プレイヤー未連携の場合は更新日時がnil(t *testing.T) {
	// Given
	db := setupUserUpdatedAtQueryServiceDB(t)
	_, err := db.Exec(`
		INSERT INTO users (
			id, username, firebase_uid, created_at, updated_at, player_id,
			account_type_id, is_suspicious, is_private
		) VALUES (
			2, 'unlinked', NULL, '2026-07-01 09:00:00', '2026-07-01 09:00:00',
			NULL, 1, 0, 0
		)
	`)
	require.NoError(t, err)
	service := NewUserUpdatedAtQueryService()

	// When
	result, err := service.FindByUsername(context.Background(), db, "unlinked")

	// Then
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Nil(t, result.PlayerUpdatedAt)
	assert.Nil(t, result.RecordsUpdatedAt)
}

func TestUserUpdatedAtQueryService_FindByUsername_存在しないユーザーはエラー(t *testing.T) {
	// Given
	db := setupUserUpdatedAtQueryServiceDB(t)
	service := NewUserUpdatedAtQueryService()

	// When
	result, err := service.FindByUsername(context.Background(), db, "missing")

	// Then
	assert.Nil(t, result)
	assert.ErrorIs(t, err, domainrepo.ErrUserNotFound)
}

func TestUserUpdatedAtQueryService_FindByUsername_レコードがない場合はプレイヤー更新日時のみ返す(t *testing.T) {
	// Given
	db := setupUserUpdatedAtQueryServiceDB(t)
	_, err := db.Exec(`
		DELETE FROM player_records;
		DELETE FROM player_worldsend_records;
	`)
	require.NoError(t, err)
	service := NewUserUpdatedAtQueryService()

	// When
	result, err := service.FindByUsername(context.Background(), db, "tester")

	// Then
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.PlayerUpdatedAt)
	assert.Equal(t, time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), result.PlayerUpdatedAt.UTC())
	assert.Nil(t, result.RecordsUpdatedAt)
}

func TestUserUpdatedAtQueryService_FindByUsername_WORLDSENDの更新日時が新しい場合はその日時を返す(t *testing.T) {
	// Given
	db := setupUserUpdatedAtQueryServiceDB(t)
	_, err := db.Exec(`
		INSERT INTO player_worldsend_records (player_id, worldsend_chart_id, score, updated_at)
		VALUES (10, 4, 1000000, '2026-07-01 13:00:00')
	`)
	require.NoError(t, err)
	service := NewUserUpdatedAtQueryService()

	// When
	result, err := service.FindByUsername(context.Background(), db, "tester")

	// Then
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.RecordsUpdatedAt)
	assert.Equal(t, time.Date(2026, 7, 1, 13, 0, 0, 0, time.UTC), result.RecordsUpdatedAt.UTC())
}

func setupUserUpdatedAtQueryServiceDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := mysqltest.NewDatabase(t, "")
	seedCharts(t, db, 1, 2)
	seedWorldsendCharts(t, db, 3, 4)
	_, err := db.Exec(`
		INSERT INTO users (id, username, created_at, updated_at)
		VALUES (1, 'tester', '2026-07-01 09:00:00', '2026-07-01 09:00:00');
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, updated_at)
		VALUES (10, 1, 'テスター', 1, 0, '2026-07-01 10:00:00');
		UPDATE users SET player_id = 10, updated_at = updated_at WHERE id = 1;
		INSERT INTO player_records (player_id, chart_id, score, slot_id, updated_at) VALUES
			(10, 1, 1000000, 1, '2026-07-01 11:00:00'),
			(10, 2, 1000000, 1, '2026-07-01 12:00:00');
		INSERT INTO player_worldsend_records (player_id, worldsend_chart_id, score, updated_at)
		VALUES (10, 3, 1000000, '2026-07-01 11:30:00');
	`)
	require.NoError(t, err)

	return db
}

func TestUserUpdatedAtQueryService_ChunirecDateCorrectionInvalidatesRecords(t *testing.T) {
	db := setupUserUpdatedAtQueryServiceDB(t)
	_, err := db.Exec(`
		INSERT INTO chunirec_date_corrections (player_id, initial_sync_at, applied_at)
		VALUES (10, '2026-07-01 11:00:00', '2026-07-02 12:00:00')
	`)
	require.NoError(t, err)

	result, err := NewUserUpdatedAtQueryService().FindByUsername(context.Background(), db, "tester")

	require.NoError(t, err)
	require.NotNil(t, result.RecordsUpdatedAt)
	assert.Equal(t, time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC), result.RecordsUpdatedAt.UTC())
}
