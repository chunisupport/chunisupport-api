package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

// カラム名の列挙であり、認証情報をハードコードしているものではありません。
const apiTokenColumns = "id, display_id, user_id, name, permission, public_only, hashed_token, token_prefix, last_used_at, created_at" // #nosec G101

type apiTokenRepository struct {
	db *sqlx.DB
}
type apiTokenWithUserRow struct {
	TokenID          uint64     `db:"token_id"`
	TokenDisplayID   string     `db:"token_display_id"`
	TokenUserID      int        `db:"token_user_id"`
	TokenName        string     `db:"token_name"`
	TokenPermission  string     `db:"token_permission"`
	TokenPublicOnly  bool       `db:"token_public_only"`
	TokenHashedToken string     `db:"token_hashed_token"`
	TokenPrefix      *string    `db:"token_prefix"`
	TokenLastUsedAt  *time.Time `db:"token_last_used_at"`
	TokenCreatedAt   time.Time  `db:"token_created_at"`
	UserID           int        `db:"user_id"`
	Username         string     `db:"username"`
	FirebaseUID      *string    `db:"firebase_uid"`
	UserCreatedAt    time.Time  `db:"user_created_at"`
	UserUpdatedAt    time.Time  `db:"user_updated_at"`
	PlayerID         *int       `db:"player_id"`
	AccountTypeID    int        `db:"account_type_id"`
	IsSuspicious     bool       `db:"is_suspicious"`
	IsPrivate        bool       `db:"is_private"`
}

// NewAPITokenRepository は新しいAPITokenRepositoryを生成します。
func NewAPITokenRepository(db *sqlx.DB) repository.APITokenRepository {
	return &apiTokenRepository{db: db}
}

// Save はAPIトークンを新規保存または更新します。
func (r *apiTokenRepository) Save(ctx context.Context, exec repository.Executor, token *entity.APIToken) error {
	model := models.FromAPITokenEntity(token)
	if token.ID == 0 {
		result, err := exec.ExecContext(ctx, `
INSERT INTO api_tokens (display_id, user_id, name, permission, public_only, hashed_token, token_prefix)
VALUES (?, ?, ?, ?, ?, ?, ?)
`, model.DisplayID, model.UserID, model.Name, model.Permission, model.PublicOnly, model.HashedToken, model.TokenPrefix)
		if err != nil {
			return wrapAPITokenDuplicateError(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		if id <= 0 {
			return fmt.Errorf("api_tokens.id out of range: %d", id)
		}
		token.ID = uint64(id)
		return nil
	}

	result, err := exec.ExecContext(ctx, `
UPDATE api_tokens
SET name = ?, last_used_at = ?
WHERE id = ? AND user_id = ?
`, model.Name, model.LastUsedAt, model.ID, model.UserID)
	if err != nil {
		return wrapAPITokenDuplicateError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		var exists int
		if err := exec.GetContext(ctx, &exists, `SELECT COUNT(*) FROM api_tokens WHERE id = ? AND user_id = ?`, model.ID, model.UserID); err != nil {
			return err
		}
		if exists == 0 {
			return repository.ErrAPITokenNotFound
		}
	}
	return nil
}

// ListByUserID はユーザーが所有するAPIトークンを新しい順で取得します。
func (r *apiTokenRepository) ListByUserID(ctx context.Context, exec repository.Executor, userID int) ([]*entity.APIToken, error) {
	var rows []*models.APITokenModel
	query := `SELECT ` + apiTokenColumns + ` FROM api_tokens WHERE user_id = ? ORDER BY created_at DESC, id DESC`
	if err := exec.SelectContext(ctx, &rows, query, userID); err != nil {
		return nil, err
	}
	return apiTokenModelsToEntities(rows)
}

// FindByDisplayIDAndUserID は所有者を限定してAPIトークンを表示用IDで取得します。
func (r *apiTokenRepository) FindByDisplayIDAndUserID(ctx context.Context, exec repository.Executor, displayID displayid.DisplayID, userID int) (*entity.APIToken, error) {
	return r.findByDisplayIDAndUserID(ctx, exec, displayID, userID, false)
}

// FindByDisplayIDAndUserIDForUpdate は所有者を限定し、更新用行ロック付きでAPIトークンを表示用IDで取得します。
func (r *apiTokenRepository) FindByDisplayIDAndUserIDForUpdate(ctx context.Context, exec repository.Executor, displayID displayid.DisplayID, userID int) (*entity.APIToken, error) {
	return r.findByDisplayIDAndUserID(ctx, exec, displayID, userID, true)
}

func (r *apiTokenRepository) findByDisplayIDAndUserID(ctx context.Context, exec repository.Executor, displayID displayid.DisplayID, userID int, forUpdate bool) (*entity.APIToken, error) {
	var row models.APITokenModel
	query := `SELECT ` + apiTokenColumns + ` FROM api_tokens WHERE display_id = ? AND user_id = ?`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	if err := exec.GetContext(ctx, &row, query, displayID.String(), userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repository.ErrAPITokenNotFound
		}
		return nil, err
	}
	return row.ToEntity()
}

// FindByHashedToken はハッシュ値からAPIトークンを取得します。
func (r *apiTokenRepository) FindByHashedToken(ctx context.Context, exec repository.Executor, hashedToken string) (*entity.APIToken, error) {
	var row models.APITokenModel
	query := `SELECT ` + apiTokenColumns + ` FROM api_tokens WHERE hashed_token = ?`
	if err := exec.GetContext(ctx, &row, query, hashedToken); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repository.ErrAPITokenNotFound
		}
		return nil, err
	}
	return row.ToEntity()
}

// FindByHashedTokenWithUser はトークンと所有ユーザーを一度の読み取りで取得します。
func (r *apiTokenRepository) FindByHashedTokenWithUser(ctx context.Context, exec repository.Executor, hashedToken string) (*repository.APITokenWithUser, error) {
	var row apiTokenWithUserRow
	err := exec.GetContext(ctx, &row, `
SELECT
	 t.id AS token_id, t.display_id AS token_display_id, t.user_id AS token_user_id,
	 t.name AS token_name, t.permission AS token_permission, t.public_only AS token_public_only,
	 t.hashed_token AS token_hashed_token, t.token_prefix AS token_prefix,
	 t.last_used_at AS token_last_used_at, t.created_at AS token_created_at,
	 u.id AS user_id, u.username, u.firebase_uid, u.created_at AS user_created_at,
	 u.updated_at AS user_updated_at, u.player_id, u.account_type_id,
	 u.is_suspicious, u.is_private
FROM api_tokens t
INNER JOIN users u ON u.id = t.user_id
WHERE t.hashed_token = ?`, hashedToken)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repository.ErrAPITokenNotFound
		}
		return nil, err
	}

	token, err := (&models.APITokenModel{
		ID: row.TokenID, DisplayID: row.TokenDisplayID, UserID: row.TokenUserID,
		Name: row.TokenName, Permission: row.TokenPermission, PublicOnly: row.TokenPublicOnly,
		HashedToken: row.TokenHashedToken, TokenPrefix: row.TokenPrefix,
		LastUsedAt: row.TokenLastUsedAt, CreatedAt: row.TokenCreatedAt,
	}).ToEntity()
	if err != nil {
		return nil, err
	}
	user, err := (&models.UserModel{
		ID: row.UserID, Username: row.Username, FirebaseUID: row.FirebaseUID,
		CreatedAt: row.UserCreatedAt, UpdatedAt: row.UserUpdatedAt, PlayerID: row.PlayerID,
		AccountTypeID: row.AccountTypeID, IsSuspicious: row.IsSuspicious, IsPrivate: row.IsPrivate,
	}).ToEntity()
	if err != nil {
		return nil, err
	}
	return &repository.APITokenWithUser{Token: token, User: user}, nil
}

// RecordUsageIfOlder は最終利用日時が閾値以前の場合だけ更新します。
func (r *apiTokenRepository) RecordUsageIfOlder(ctx context.Context, exec repository.Executor, tokenID uint64, userID int, usedAt, threshold time.Time) (bool, error) {
	result, err := exec.ExecContext(ctx, `
UPDATE api_tokens
SET last_used_at = ?
WHERE id = ? AND user_id = ? AND (last_used_at IS NULL OR last_used_at <= ?)
`, usedAt, tokenID, userID, threshold)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// CountByUserID はユーザーが所有するAPIトークン数を返します。
func (r *apiTokenRepository) CountByUserID(ctx context.Context, exec repository.Executor, userID int) (int, error) {
	var count int
	if err := exec.GetContext(ctx, &count, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ?`, userID); err != nil {
		return 0, err
	}
	return count, nil
}

// DeleteByDisplayIDAndUserID は所有者を限定してAPIトークンを表示用IDで削除します。
func (r *apiTokenRepository) DeleteByDisplayIDAndUserID(ctx context.Context, exec repository.Executor, displayID displayid.DisplayID, userID int) error {
	result, err := exec.ExecContext(ctx, `DELETE FROM api_tokens WHERE display_id = ? AND user_id = ?`, displayID.String(), userID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return repository.ErrAPITokenNotFound
	}
	return nil
}

func apiTokenModelsToEntities(rows []*models.APITokenModel) ([]*entity.APIToken, error) {
	tokens := make([]*entity.APIToken, 0, len(rows))
	for _, row := range rows {
		token, err := row.ToEntity()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	return tokens, nil
}
