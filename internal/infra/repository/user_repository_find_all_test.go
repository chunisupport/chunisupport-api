package repository

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

func TestUserRepository_FindAllWithPlayer_公開範囲(t *testing.T) {
	tests := []struct {
		name string
		// Given
		find func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error)
		// Then
		expectedUsernames []string
	}{
		{
			name: "管理者向け一覧は非公開ユーザーとプレイヤー未連携ユーザーを含む",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 10, 0, domainrepo.AdminUserFilter{})
			},
			expectedUsernames: []string{"publicuser", "privateuser", "unlinked", "publicuser2"},
		},
		{
			name: "管理者向け一覧はユーザー名とプレイヤー名を前方一致で検索する",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 10, 0, domainrepo.AdminUserFilter{Name: "priv"})
			},
			expectedUsernames: []string{"privateuser"},
		},
		{
			name: "名前・不審・非公開・権限の条件を組み合わせてからページングする",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 1, 0, domainrepo.AdminUserFilter{
					Name: "ひこう", IsSuspicious: new(true), IsPrivate: new(true), AccountTypeID: new(constants.AccountTypeAdmin),
				})
			},
			expectedUsernames: []string{"privateuser"},
		},
		{
			name: "ユーザー名が一致しても不審フラグが異なれば除外する",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 10, 0, domainrepo.AdminUserFilter{
					Name: "priv", IsSuspicious: new(false),
				})
			},
			expectedUsernames: []string{},
		},
		{
			name: "権限が一致するユーザーだけを取得する",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 10, 0, domainrepo.AdminUserFilter{
					AccountTypeID: new(constants.AccountTypeAdmin),
				})
			},
			expectedUsernames: []string{"privateuser"},
		},
		{
			name: "公開アカウントに絞ってからページングする",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 2, 1, domainrepo.AdminUserFilter{
					IsPrivate: new(false),
				})
			},
			expectedUsernames: []string{"unlinked", "publicuser2"},
		},
		{
			name: "LIMITとOFFSETでページングする",
			find: func(repo *userRepository, db *sqlx.DB) ([]entity.UserWithPlayer, error) {
				return repo.FindAllWithPlayerForAdmin(context.Background(), db, 2, 1, domainrepo.AdminUserFilter{})
			},
			expectedUsernames: []string{"privateuser", "unlinked"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			db := setupUserWithPlayerTestDB(t)
			repo := &userRepository{db: db}

			// When
			results, err := tt.find(repo, db)

			// Then
			require.NoError(t, err)
			usernames := make([]string, 0, len(results))
			for _, result := range results {
				usernames = append(usernames, result.User.Username.String())
			}
			assert.Equal(t, tt.expectedUsernames, usernames)
		})
	}
}

func TestUserRepository_FindAllWithPlayer_ユーザーとプレイヤーを組み立てる(t *testing.T) {
	// Given
	db := setupUserWithPlayerTestDB(t)
	repo := &userRepository{db: db}

	// When
	results, err := repo.FindAllWithPlayerForAdmin(context.Background(), db, 10, 0, domainrepo.AdminUserFilter{})

	// Then
	require.NoError(t, err)
	require.Len(t, results, 4)

	private := results[1]
	assert.Equal(t, 2, private.User.ID)
	assert.Equal(t, 3, private.User.AccountTypeID)
	assert.True(t, private.User.IsPrivate)
	assert.True(t, private.User.IsSuspicious)
	assert.Equal(t, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), private.User.CreatedAt.UTC())
	require.NotNil(t, private.User.FirebaseUID)
	assert.Equal(t, "uid-2", *private.User.FirebaseUID)
	require.NotNil(t, private.Player)
	assert.Equal(t, 102, private.Player.ID)
	assert.Equal(t, "ひこうかい", private.Player.Name.String())
	require.NotNil(t, private.Player.CalculatedRating)
	assert.InDelta(t, 17.25, *private.Player.CalculatedRating, 0.0001)
	require.NotNil(t, private.Player.OverpowerValue)
	assert.InDelta(t, 12345.5, *private.Player.OverpowerValue, 0.0001)

	unlinked := results[2]
	assert.Nil(t, unlinked.User.PlayerID)
	assert.Nil(t, unlinked.Player)
}

func setupUserWithPlayerTestDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db := setupTestDB(t)
	_, err := db.Exec(`
		INSERT INTO users (id, username, firebase_uid, created_at, updated_at, account_type_id, is_private, is_suspicious) VALUES
			(1, 'publicuser', 'uid-1', '2026-01-01 00:00:00', '2026-01-01 00:00:00', 1, 0, 0),
			(2, 'privateuser', 'uid-2', '2026-01-02 03:04:05', '2026-01-02 03:04:05', 3, 1, 1),
			(3, 'unlinked', NULL, '2026-01-03 00:00:00', '2026-01-03 00:00:00', 1, 0, 0),
			(4, 'publicuser2', 'uid-4', '2026-01-04 00:00:00', '2026-01-04 00:00:00', 1, 0, 0);
		INSERT INTO players (id, user_id, player_name, player_level, official_player_rating, calculated_player_rating, overpower_value) VALUES
			(101, 1, 'こうかい', 1, 0, 16.5, 10000.0),
			(102, 2, 'ひこうかい', 1, 0, 17.25, 12345.5),
			(104, 4, 'べつのひと', 1, 0, 15.0, 9000.0);
		UPDATE users u JOIN players p ON p.user_id = u.id SET u.player_id = p.id, u.updated_at = u.updated_at;
	`)
	require.NoError(t, err)
	return db
}
