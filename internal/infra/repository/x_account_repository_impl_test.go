package repository

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupXAccountRepositoryDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 10, 20)

	return db
}

func TestXAccountRepository_FindByUserID_未保存ならnilを返す(t *testing.T) {
	// Given
	ctx := context.Background()
	db := setupXAccountRepositoryDB(t)
	repo := NewXAccountRepository()

	// When
	account, err := repo.FindByUserID(ctx, db, 10)

	// Then
	require.NoError(t, err)
	assert.Nil(t, account)
}

func TestXAccountRepository_FindByUserID_指定ユーザーの行を返す(t *testing.T) {
	// Given
	ctx := context.Background()
	db := setupXAccountRepositoryDB(t)
	_, err := db.Exec(`INSERT INTO user_x_accounts (user_id, x_user_id, x_username) VALUES (10, '111', 'chuni'), (20, '222', 'other_user')`)
	require.NoError(t, err)
	repo := NewXAccountRepository()

	// When
	found, err := repo.FindByUserID(ctx, db, 10)

	// Then
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, 10, found.UserID())
	assert.Equal(t, "111", found.XUserID())
	assert.Equal(t, "chuni", found.Username())
}
