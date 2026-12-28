package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAPITokenRepositoryDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := mysqltest.NewDatabase(t, "")
	seedUsers(t, db, 10)

	return db
}

func TestAPITokenRepository_SaveListAndUpdate(t *testing.T) {
	db := setupAPITokenRepositoryDB(t)
	repo := &apiTokenRepository{}
	token, err := entity.NewAPIToken(10, "0123456789abcdef", "CLI", strings.Repeat("a", 64), "abcde", "read_write", false)
	require.NoError(t, err)

	require.NoError(t, repo.Save(context.Background(), db, token))
	assert.NotZero(t, token.ID)

	tokens, err := repo.ListByUserID(context.Background(), db, 10)
	require.NoError(t, err)
	require.Len(t, tokens, 1)
	assert.Equal(t, "CLI", tokens[0].Name.String())
	assert.Equal(t, "read_write", tokens[0].Permission.String())
	require.NotNil(t, tokens[0].TokenPrefix)
	assert.Equal(t, "abcde", *tokens[0].TokenPrefix)

	usedAt := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	require.NoError(t, tokens[0].Rename("Batch"))
	tokens[0].RecordUsage(usedAt)
	require.NoError(t, repo.Save(context.Background(), db, tokens[0]))

	updated, err := repo.FindByDisplayIDAndUserID(context.Background(), db, token.DisplayID, 10)
	require.NoError(t, err)
	assert.Equal(t, "Batch", updated.Name.String())
	require.NotNil(t, updated.LastUsedAt)
	assert.Equal(t, usedAt, *updated.LastUsedAt)
}

func TestAPITokenRepository_SaveAndLoad_ReadPermission(t *testing.T) {
	db := setupAPITokenRepositoryDB(t)
	repo := &apiTokenRepository{}
	token, err := entity.NewAPIToken(10, "0123456789abcdef", "Read only", strings.Repeat("d", 64), "abcde", "read", false)
	require.NoError(t, err)

	require.NoError(t, repo.Save(context.Background(), db, token))
	loaded, err := repo.FindByDisplayIDAndUserID(context.Background(), db, token.DisplayID, 10)

	require.NoError(t, err)
	assert.Equal(t, "read", loaded.Permission.String())
}

func TestAPITokenRepository_SaveAndLoad_PublicOnly(t *testing.T) {
	// Given
	db := setupAPITokenRepositoryDB(t)
	repo := &apiTokenRepository{}
	token, err := entity.NewAPIToken(10, "0123456789abcdef", "Public", strings.Repeat("e", 64), "abcde", "read", true)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), db, token))

	// When
	loaded, err := repo.FindByHashedToken(context.Background(), db, strings.Repeat("e", 64))

	// Then
	require.NoError(t, err)
	require.NotNil(t, loaded)
	assert.True(t, loaded.PublicOnly)
}

func TestAPITokenRepository_FindByHashedToken_LegacyPrefixCanBeNull(t *testing.T) {
	db := setupAPITokenRepositoryDB(t)
	repo := &apiTokenRepository{}
	createdAt := time.Date(2026, 4, 16, 12, 34, 56, 0, time.UTC)

	_, err := db.Exec(
		`INSERT INTO api_tokens (id, display_id, user_id, name, hashed_token, token_prefix, created_at) VALUES (?, ?, ?, ?, ?, NULL, ?)`,
		1,
		"fedcba9876543210",
		10,
		"既存のトークン",
		strings.Repeat("b", 64),
		createdAt,
	)
	require.NoError(t, err)

	token, err := repo.FindByHashedToken(context.Background(), db, strings.Repeat("b", 64))
	require.NoError(t, err)
	require.NotNil(t, token)
	assert.Equal(t, uint64(1), token.ID)
	assert.Equal(t, "fedcba9876543210", token.DisplayID.String())
	assert.Nil(t, token.TokenPrefix)
	assert.True(t, token.CreatedAt.Equal(createdAt))
}

func TestAPITokenRepository_DeleteByDisplayIDAndUserID_IsScopedToOwner(t *testing.T) {
	db := setupAPITokenRepositoryDB(t)
	repo := &apiTokenRepository{}
	token, err := entity.NewAPIToken(10, "0123456789abcdef", "CLI", strings.Repeat("c", 64), "abcde", "read_write", false)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), db, token))

	err = repo.DeleteByDisplayIDAndUserID(context.Background(), db, token.DisplayID, 11)
	assert.ErrorIs(t, err, domainrepo.ErrAPITokenNotFound)

	require.NoError(t, repo.DeleteByDisplayIDAndUserID(context.Background(), db, token.DisplayID, 10))
	_, err = repo.FindByDisplayIDAndUserID(context.Background(), db, token.DisplayID, 10)
	assert.ErrorIs(t, err, domainrepo.ErrAPITokenNotFound)
}

func TestAPITokenRepository_所有者を同時に取得し利用日時は期限経過時だけ更新する(t *testing.T) {
	db := setupAPITokenRepositoryDB(t)
	repo := &apiTokenRepository{}
	ctx := t.Context()
	const userID = 10
	hash := strings.Repeat("f", 64)
	token, err := entity.NewAPIToken(userID, "0123456789abcdef", "CLI", hash, "abcde", "read", true)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, db, token))
	_, err = db.ExecContext(ctx, "UPDATE users SET is_private = TRUE WHERE id = ?", userID)
	require.NoError(t, err)

	found, err := repo.FindByHashedTokenWithUser(ctx, db, hash)
	require.NoError(t, err)
	assert.Equal(t, token.ID, found.Token.ID)
	assert.True(t, found.Token.PublicOnly)
	assert.Equal(t, userID, found.User.ID)
	assert.True(t, found.User.IsPrivate)

	now := time.Date(2026, 7, 22, 15, 0, 0, 0, time.UTC)
	updated, err := repo.RecordUsageIfOlder(ctx, db, token.ID, userID, now, now.Add(-time.Hour))
	require.NoError(t, err)
	assert.True(t, updated)

	later := now.Add(30 * time.Minute)
	updated, err = repo.RecordUsageIfOlder(ctx, db, token.ID, userID, later, later.Add(-time.Hour))
	require.NoError(t, err)
	assert.False(t, updated)
	found, err = repo.FindByHashedTokenWithUser(ctx, db, hash)
	require.NoError(t, err)
	assert.Equal(t, new(now), found.Token.LastUsedAt)

	atThreshold := now.Add(time.Hour)
	updated, err = repo.RecordUsageIfOlder(ctx, db, token.ID, userID, atThreshold, now)
	require.NoError(t, err)
	assert.True(t, updated)
}
