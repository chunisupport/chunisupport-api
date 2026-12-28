package repository

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
)

// APITokenWithUser はAPIトークンと所有ユーザーを同じ読み取りで取得した結果です。
type APITokenWithUser struct {
	Token *entity.APIToken
	User  *entity.User
}

// APITokenRepository はAPIトークン集約の永続化を扱います。
type APITokenRepository interface {
	// Save はAPIトークンを新規保存または更新します。
	Save(ctx context.Context, exec Executor, token *entity.APIToken) error
	// ListByUserID はユーザーが所有するトークンを新しい順で返します。
	ListByUserID(ctx context.Context, exec Executor, userID int) ([]*entity.APIToken, error)
	// FindByDisplayIDAndUserID は所有者を限定してAPIトークンを表示用IDで検索します。
	FindByDisplayIDAndUserID(ctx context.Context, exec Executor, displayID displayid.DisplayID, userID int) (*entity.APIToken, error)
	// FindByDisplayIDAndUserIDForUpdate は所有者を限定してAPIトークンを表示用IDで検索し、更新用に行ロックします。
	FindByDisplayIDAndUserIDForUpdate(ctx context.Context, exec Executor, displayID displayid.DisplayID, userID int) (*entity.APIToken, error)
	// FindByHashedToken はハッシュ化トークンで検索します。
	FindByHashedToken(ctx context.Context, exec Executor, hashedToken string) (*entity.APIToken, error)
	// FindByHashedTokenWithUser はトークンと所有ユーザーを一度の読み取りで取得します。
	FindByHashedTokenWithUser(ctx context.Context, exec Executor, hashedToken string) (*APITokenWithUser, error)
	// RecordUsageIfOlder は最終利用日時が閾値以前の場合だけ更新します。
	RecordUsageIfOlder(ctx context.Context, exec Executor, tokenID uint64, userID int, usedAt, threshold time.Time) (bool, error)
	// CountByUserID はユーザーが所有するトークン数を返します。
	CountByUserID(ctx context.Context, exec Executor, userID int) (int, error)
	// DeleteByDisplayIDAndUserID は所有者を限定してAPIトークンを表示用IDで削除します。
	DeleteByDisplayIDAndUserID(ctx context.Context, exec Executor, displayID displayid.DisplayID, userID int) error
}
