package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/apitokenname"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/apitokenpermission"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

var (
	ErrInvalidAPIToken               = errors.New("invalid API token")
	ErrInvalidAPITokenName           = errors.New("invalid API token name")
	ErrInvalidAPITokenPermission     = errors.New("invalid API token permission")
	ErrInvalidAPITokenID             = errors.New("invalid API token id")
	ErrAPITokenNotFound              = errors.New("API token not found")
	ErrAPITokenLimitExceeded         = errors.New("API token limit exceeded")
	ErrAPITokenNameConflict          = errors.New("API token name conflict")
	ErrAPITokenWritePermissionDenied = errors.New("API token write permission denied")
)

// apiTokenUsecase は APITokenUsecase の実装です。
type apiTokenUsecase struct {
	db            repository.Executor
	tm            TransactionManager
	tokenRepo     repository.APITokenRepository
	userRepo      repository.UserRepository
	now           func() time.Time
	usageMu       sync.Mutex
	usageInFlight map[uint64]struct{}
}

// NewAPITokenUsecase はAPITokenUsecaseを生成します。
func NewAPITokenUsecase(db repository.Executor, tm TransactionManager, tokenRepo repository.APITokenRepository, userRepo repository.UserRepository) APITokenUsecase {
	return newAPITokenUsecaseWithClock(db, tm, tokenRepo, userRepo, time.Now)
}

func newAPITokenUsecaseWithClock(db repository.Executor, tm TransactionManager, tokenRepo repository.APITokenRepository, userRepo repository.UserRepository, now func() time.Time) APITokenUsecase {
	return &apiTokenUsecase{
		db:            db,
		tm:            tm,
		tokenRepo:     tokenRepo,
		userRepo:      userRepo,
		now:           now,
		usageInFlight: make(map[uint64]struct{}),
	}
}

// Generate は既存トークンを維持したまま、権限付きの名前付きAPIトークンを追加発行します。
func (u *apiTokenUsecase) Generate(ctx context.Context, userID int, name string, permission string, publicOnly bool) (*GeneratedAPITokenOutput, error) {
	validatedName, err := apitokenname.NewAPITokenName(name)
	if err != nil {
		return nil, ErrInvalidAPITokenName
	}
	validatedPermission, err := apitokenpermission.NewAPITokenPermission(permission)
	if err != nil {
		return nil, ErrInvalidAPITokenPermission
	}

	plain, err := generateAPIToken()
	if err != nil {
		return nil, err
	}
	displayID, err := displayid.Generate()
	if err != nil {
		return nil, err
	}
	token, err := entity.NewAPIToken(userID, displayID, validatedName.String(), hashToken(plain), plain[:info.APITokenPrefixLength], validatedPermission.String(), publicOnly)
	if err != nil {
		return nil, err
	}

	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		lockedUser, err := u.userRepo.FindByIDForUpdate(ctx, tx, userID)
		if err != nil {
			return err
		}
		if validatedPermission.CanWrite() && !info.HasRole(lockedUser.AccountTypeID, info.AccountTypeEditor) {
			return ErrAPITokenWritePermissionDenied
		}
		count, err := u.tokenRepo.CountByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if count >= info.APITokenMaxPerUser {
			return ErrAPITokenLimitExceeded
		}
		if err := u.tokenRepo.Save(ctx, tx, token); err != nil {
			if errors.Is(err, repository.ErrAPITokenConflict) {
				return ErrAPITokenNameConflict
			}
			return err
		}
		created, err := u.tokenRepo.FindByDisplayIDAndUserID(ctx, tx, token.DisplayID, userID)
		if err != nil {
			return err
		}
		token = created
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &GeneratedAPITokenOutput{Token: plain, Metadata: toAPITokenOutput(token)}, nil
}

// List はユーザーが所有するAPIトークンを返します。
func (u *apiTokenUsecase) List(ctx context.Context, userID int) ([]*APITokenOutput, error) {
	tokens, err := u.tokenRepo.ListByUserID(ctx, u.db, userID)
	if err != nil {
		return nil, err
	}
	outputs := make([]*APITokenOutput, 0, len(tokens))
	for _, token := range tokens {
		outputs = append(outputs, toAPITokenOutput(token))
	}
	return outputs, nil
}

// Rename は所有するAPIトークンの名前を変更します。
func (u *apiTokenUsecase) Rename(ctx context.Context, userID int, id string, name string) (*APITokenOutput, error) {
	tokenID, err := parseAPITokenID(id)
	if err != nil {
		return nil, err
	}
	var token *entity.APIToken
	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		found, err := u.tokenRepo.FindByDisplayIDAndUserIDForUpdate(ctx, tx, tokenID, userID)
		if errors.Is(err, repository.ErrAPITokenNotFound) {
			return ErrAPITokenNotFound
		}
		if err != nil {
			return err
		}
		if err := found.Rename(name); err != nil {
			return ErrInvalidAPITokenName
		}
		if err := u.tokenRepo.Save(ctx, tx, found); err != nil {
			if errors.Is(err, repository.ErrAPITokenConflict) {
				return ErrAPITokenNameConflict
			}
			if errors.Is(err, repository.ErrAPITokenNotFound) {
				return ErrAPITokenNotFound
			}
			return err
		}
		token = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toAPITokenOutput(token), nil
}

// Validate はAPIトークンを検証し、有効な場合はユーザーとトークン情報を返します。
func (u *apiTokenUsecase) Validate(ctx context.Context, rawToken string) (*entity.User, *entity.APIToken, error) {
	if rawToken == "" {
		return nil, nil, ErrInvalidAPIToken
	}

	hashedToken := hashToken(rawToken)
	validated, err := u.tokenRepo.FindByHashedTokenWithUser(ctx, u.db, hashedToken)
	if err != nil {
		if errors.Is(err, repository.ErrAPITokenNotFound) {
			return nil, nil, ErrInvalidAPIToken
		}
		return nil, nil, err
	}
	token, user := validated.Token, validated.User

	now := u.now().UTC()
	if token.ShouldRecordUsage(now, info.APITokenLastUsedUpdateInterval) && u.startUsageUpdate(token.ID) {
		defer u.finishUsageUpdate(token.ID)
		updated, err := u.tokenRepo.RecordUsageIfOlder(ctx, u.db, token.ID, token.UserID, now, now.Add(-info.APITokenLastUsedUpdateInterval))
		if err != nil {
			// 利用日時は監査用の補助情報であり、認証成功をDB更新失敗で拒否しない。
			slog.WarnContext(ctx, "failed to update API token last used at", "token_id", token.ID, "user_id", token.UserID, "error", err)
		} else if updated {
			token.RecordUsage(now)
		}
	}

	return user, token, nil
}

// Delete は所有するAPIトークンをID指定で削除します。
func (u *apiTokenUsecase) Delete(ctx context.Context, userID int, id string) error {
	tokenID, err := parseAPITokenID(id)
	if err != nil {
		return err
	}
	err = u.tokenRepo.DeleteByDisplayIDAndUserID(ctx, u.db, tokenID, userID)
	if errors.Is(err, repository.ErrAPITokenNotFound) {
		return ErrAPITokenNotFound
	}
	return err
}

func generateAPIToken() (string, error) {
	buf := make([]byte, info.APITokenRandomByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func parseAPITokenID(id string) (displayid.DisplayID, error) {
	parsed, err := displayid.NewDisplayID(id)
	if err != nil {
		return "", ErrInvalidAPITokenID
	}
	return parsed, nil
}

func toAPITokenOutput(token *entity.APIToken) *APITokenOutput {
	return &APITokenOutput{
		ID:          token.DisplayID.String(),
		Name:        token.Name.String(),
		Permission:  token.Permission.String(),
		PublicOnly:  token.PublicOnly,
		TokenPrefix: token.TokenPrefix,
		LastUsedAt:  token.LastUsedAt,
		CreatedAt:   token.CreatedAt,
	}
}

// hashToken は生のトークン文字列をSHA-256でハッシュ化します。
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (u *apiTokenUsecase) startUsageUpdate(tokenID uint64) bool {
	u.usageMu.Lock()
	defer u.usageMu.Unlock()
	if u.usageInFlight == nil {
		u.usageInFlight = make(map[uint64]struct{})
	}
	if _, ok := u.usageInFlight[tokenID]; ok {
		return false
	}
	u.usageInFlight[tokenID] = struct{}{}
	return true
}

func (u *apiTokenUsecase) finishUsageUpdate(tokenID uint64) {
	u.usageMu.Lock()
	defer u.usageMu.Unlock()
	delete(u.usageInFlight, tokenID)
}
