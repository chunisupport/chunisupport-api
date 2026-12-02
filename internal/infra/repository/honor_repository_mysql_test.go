package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureHonorMySQL_同じファイル名を異なるURLで並行登録しても既存行を使う(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	options := &sql.TxOptions{Isolation: sql.LevelRepeatableRead}
	first, err := db.BeginTxx(ctx, options)
	require.NoError(t, err)
	defer first.Rollback()
	second, err := db.BeginTxx(ctx, options)
	require.NoError(t, err)
	defer second.Rollback()

	repo := NewHonorRepository()
	const name = "honor_concurrent.png"
	var honorTypeID int
	require.NoError(t, db.GetContext(ctx, &honorTypeID, "SELECT id FROM honor_types WHERE name = 'sp'"))
	firstURL := "https://first.example.com/" + name
	secondURL := "https://second.example.com/" + name
	firstResult, err := repo.EnsureHonor(ctx, first, name, honorTypeID, &firstURL)
	require.NoError(t, err)
	require.True(t, firstResult.ImageURLRegistered)

	type outcome struct {
		result domainrepo.HonorEnsureResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := repo.EnsureHonor(ctx, second, name, honorTypeID, &secondURL)
		done <- outcome{result: result, err: err}
	}()

	// 先行側が早くコミットすると事前検索で行が見つかり、INSERT が競合しない。
	require.Eventually(t, func() bool {
		var waiting bool
		err := db.GetContext(ctx, &waiting, `SELECT EXISTS (
			SELECT 1 FROM performance_schema.data_lock_waits w
			INNER JOIN performance_schema.data_locks l
				ON l.ENGINE_LOCK_ID = w.REQUESTING_ENGINE_LOCK_ID AND l.ENGINE = w.ENGINE
			WHERE l.OBJECT_SCHEMA = DATABASE() AND l.OBJECT_NAME = 'honors'
		)`)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond, "後続の登録が称号のロック待ちに入ったことを確認できません")

	require.NoError(t, first.Commit())
	secondOutcome := <-done
	require.NoError(t, secondOutcome.err)
	require.NoError(t, second.Commit())

	assert.Equal(t, firstResult.ID, secondOutcome.result.ID)
	assert.False(t, secondOutcome.result.ImageURLRegistered)
	var savedURLs []string
	require.NoError(t, db.SelectContext(ctx, &savedURLs,
		"SELECT image_url FROM honors WHERE name = ? AND honor_type_id = ?", name, honorTypeID))
	assert.Equal(t, []string{firstURL}, savedURLs)
}
