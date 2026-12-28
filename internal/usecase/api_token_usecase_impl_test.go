package usecase

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type apiTokenPassthroughTransactionManager struct{}

func (apiTokenPassthroughTransactionManager) Transactional(ctx context.Context, f func(repository.Executor) error) error {
	return f(nil)
}

type stubAPITokenRepository struct {
	tokens        map[uint64]*entity.APIToken
	nextID        uint64
	saveErr       error
	listErr       error
	findErr       error
	countOverride *int
	deleteErr     error
	saveCalls     int
	usageCalls    int
	usageErr      error
}

func newStubAPITokenRepository() *stubAPITokenRepository {
	return &stubAPITokenRepository{tokens: make(map[uint64]*entity.APIToken), nextID: 1}
}

func (s *stubAPITokenRepository) Save(_ context.Context, _ repository.Executor, token *entity.APIToken) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.saveCalls++
	if token.ID == 0 {
		token.ID = s.nextID
		s.nextID++
		token.CreatedAt = time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	}
	s.tokens[token.ID] = cloneAPITokenForTest(token)
	return nil
}

func (s *stubAPITokenRepository) ListByUserID(_ context.Context, _ repository.Executor, userID int) ([]*entity.APIToken, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	tokens := make([]*entity.APIToken, 0)
	for _, token := range s.tokens {
		if token.UserID == userID {
			tokens = append(tokens, cloneAPITokenForTest(token))
		}
	}
	return tokens, nil
}

func (s *stubAPITokenRepository) FindByDisplayIDAndUserID(_ context.Context, _ repository.Executor, displayID displayid.DisplayID, userID int) (*entity.APIToken, error) {
	if s.findErr != nil {
		return nil, s.findErr
	}
	token := s.tokenByDisplayID(displayID.String())
	if token == nil || token.UserID != userID {
		return nil, repository.ErrAPITokenNotFound
	}
	return cloneAPITokenForTest(token), nil
}

func (s *stubAPITokenRepository) FindByDisplayIDAndUserIDForUpdate(ctx context.Context, exec repository.Executor, displayID displayid.DisplayID, userID int) (*entity.APIToken, error) {
	return s.FindByDisplayIDAndUserID(ctx, exec, displayID, userID)
}

func (s *stubAPITokenRepository) tokenByDisplayID(displayID string) *entity.APIToken {
	for _, token := range s.tokens {
		if token.DisplayID.String() == displayID {
			return token
		}
	}
	return nil
}

func (s *stubAPITokenRepository) FindByHashedToken(_ context.Context, _ repository.Executor, hashedToken string) (*entity.APIToken, error) {
	if s.findErr != nil {
		return nil, s.findErr
	}
	for _, token := range s.tokens {
		if token.HashedToken == hashedToken {
			return cloneAPITokenForTest(token), nil
		}
	}
	return nil, repository.ErrAPITokenNotFound
}
func (s *stubAPITokenRepository) FindByHashedTokenWithUser(ctx context.Context, exec repository.Executor, hashedToken string) (*repository.APITokenWithUser, error) {
	token, err := s.FindByHashedToken(ctx, exec, hashedToken)
	if err != nil {
		return nil, err
	}
	return &repository.APITokenWithUser{Token: token, User: &entity.User{ID: token.UserID}}, nil
}

func (s *stubAPITokenRepository) RecordUsageIfOlder(_ context.Context, _ repository.Executor, tokenID uint64, _ int, usedAt, threshold time.Time) (bool, error) {
	s.usageCalls++
	if s.usageErr != nil {
		return false, s.usageErr
	}
	token, ok := s.tokens[tokenID]
	if !ok || (token.LastUsedAt != nil && token.LastUsedAt.After(threshold)) {
		return false, nil
	}
	token.RecordUsage(usedAt)
	return true, nil
}

func (s *stubAPITokenRepository) CountByUserID(_ context.Context, _ repository.Executor, userID int) (int, error) {
	if s.countOverride != nil {
		return *s.countOverride, nil
	}
	count := 0
	for _, token := range s.tokens {
		if token.UserID == userID {
			count++
		}
	}
	return count, nil
}

func (s *stubAPITokenRepository) DeleteByDisplayIDAndUserID(_ context.Context, _ repository.Executor, displayID displayid.DisplayID, userID int) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	token := s.tokenByDisplayID(displayID.String())
	if token == nil || token.UserID != userID {
		return repository.ErrAPITokenNotFound
	}
	delete(s.tokens, token.ID)
	return nil
}

type tokenStubUserRepository struct {
	user    *entity.User
	findErr error
	locked  bool
}

func (s *tokenStubUserRepository) FindByID(_ context.Context, _ repository.Executor, id int) (*entity.User, error) {
	if s.findErr != nil {
		return nil, s.findErr
	}
	if s.user == nil || s.user.ID != id {
		return nil, repository.ErrUserNotFound
	}
	copyUser := *s.user
	return &copyUser, nil
}

func (s *tokenStubUserRepository) FindByIDForUpdate(ctx context.Context, exec repository.Executor, id int) (*entity.User, error) {
	s.locked = true
	return s.FindByID(ctx, exec, id)
}

func (s *tokenStubUserRepository) FindByUsername(context.Context, repository.Executor, string) (*entity.User, error) {
	return nil, errors.New("not implemented")
}
func (s *tokenStubUserRepository) FindByUsernameForUpdate(ctx context.Context, exec repository.Executor, username string) (*entity.User, error) {
	return s.FindByUsername(ctx, exec, username)
}
func (s *tokenStubUserRepository) FindAllWithPlayerForAdmin(context.Context, repository.Executor, int, int, repository.AdminUserFilter) ([]entity.UserWithPlayer, error) {
	return nil, errors.New("not implemented")
}
func (s *tokenStubUserRepository) Save(context.Context, repository.Executor, *entity.User) error {
	return errors.New("not implemented")
}
func (s *tokenStubUserRepository) LinkFirebaseUID(context.Context, repository.Executor, int, *string, string, time.Time) error {
	return errors.New("not implemented")
}
func (s *tokenStubUserRepository) FindByFirebaseUID(context.Context, repository.Executor, string) (*entity.User, error) {
	return nil, errors.New("not implemented")
}
func (s *tokenStubUserRepository) DeleteByID(context.Context, repository.Executor, int) error {
	return errors.New("not implemented")
}

func (s *tokenStubUserRepository) CountAdminsForUpdate(context.Context, repository.Executor) (int, error) {
	return 0, errors.New("not implemented")
}

func TestAPITokenUsecase_Generate_ExistingTokenRemainsAvailable(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	legacy := newAPITokenForTest(t, 1, 10, "既存のトークン", "legacy-token", nil, nil)
	repo.tokens[legacy.ID] = legacy
	repo.nextID = 2
	users := &tokenStubUserRepository{user: &entity.User{ID: 10, AccountTypeID: info.AccountTypeEditor}}
	uc := newAPITokenUsecaseWithClock(nil, apiTokenPassthroughTransactionManager{}, repo, users, time.Now)

	// When
	generated, err := uc.Generate(context.Background(), 10, "  Discord Bot  ", "read_write", false)

	// Then
	require.NoError(t, err)
	require.NotNil(t, generated)
	assert.NotEmpty(t, generated.Token)
	assert.Equal(t, "Discord Bot", generated.Metadata.Name)
	require.NotNil(t, generated.Metadata.TokenPrefix)
	assert.Equal(t, generated.Token[:info.APITokenPrefixLength], *generated.Metadata.TokenPrefix)
	assert.Equal(t, hashToken(generated.Token), repo.tokenByDisplayID(generated.Metadata.ID).HashedToken)
	assert.Contains(t, repo.tokens, legacy.ID)
	assert.True(t, users.locked)
}

func TestAPITokenUsecase_Generate_RejectsLimitAndDuplicateName(t *testing.T) {
	tests := []struct {
		name    string
		repo    *stubAPITokenRepository
		wantErr error
	}{
		{
			name: "10個発行済み",
			repo: func() *stubAPITokenRepository {
				repo := newStubAPITokenRepository()
				count := info.APITokenMaxPerUser
				repo.countOverride = &count
				return repo
			}(),
			wantErr: ErrAPITokenLimitExceeded,
		},
		{
			name: "同名トークンが存在する",
			repo: func() *stubAPITokenRepository {
				repo := newStubAPITokenRepository()
				repo.saveErr = repository.ErrAPITokenConflict
				return repo
			}(),
			wantErr: ErrAPITokenNameConflict,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, tt.repo, &tokenStubUserRepository{user: &entity.User{ID: 10, AccountTypeID: info.AccountTypeEditor}})

			_, err := uc.Generate(context.Background(), 10, "CLI", "read_write", false)

			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestAPITokenUsecase_Generate_SucceedsAtLimitMinusOne(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	count := info.APITokenMaxPerUser - 1
	repo.countOverride = &count
	users := &tokenStubUserRepository{user: &entity.User{ID: 10, AccountTypeID: info.AccountTypeEditor}}
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, users)

	// When
	generated, err := uc.Generate(context.Background(), 10, "CLI", "read_write", false)

	// Then
	// 上限未満なので発行が保存される。比較が1つずれるとここで上限エラーになる。
	require.NoError(t, err)
	require.NotNil(t, generated)
	assert.Equal(t, 1, repo.saveCalls)
	assert.NotNil(t, repo.tokenByDisplayID(generated.Metadata.ID))
}

func TestAPITokenUsecase_Generate_表示用IDを採番してDBの数値IDを出力しない(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	repo.nextID = 42
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{user: &entity.User{ID: 10}})

	// When
	generated, err := uc.Generate(context.Background(), 10, "CLI", "read", false)

	// Then
	require.NoError(t, err)
	_, displayIDErr := displayid.NewDisplayID(generated.Metadata.ID)
	assert.NoError(t, displayIDErr)
	assert.NotEqual(t, "42", generated.Metadata.ID)
}

func TestAPITokenUsecase_Generate_RejectsInvalidName(t *testing.T) {
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, newStubAPITokenRepository(), &tokenStubUserRepository{user: &entity.User{ID: 10}})

	_, err := uc.Generate(context.Background(), 10, " ", "read_write", false)

	assert.ErrorIs(t, err, ErrInvalidAPITokenName)
}

func TestAPITokenUsecase_Generate_PersistsReadPermission(t *testing.T) {
	repo := newStubAPITokenRepository()
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{user: &entity.User{ID: 10}})

	generated, err := uc.Generate(context.Background(), 10, "Read only tool", "read", false)

	require.NoError(t, err)
	require.NotNil(t, generated)
	assert.Equal(t, "read", generated.Metadata.Permission)
	assert.Equal(t, "read", repo.tokenByDisplayID(generated.Metadata.ID).Permission.String())
}

func TestAPITokenUsecase_Generate_PersistsPublicOnly(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{user: &entity.User{ID: 10}})

	// When
	generated, err := uc.Generate(context.Background(), 10, "Public tool", "read", true)

	// Then
	require.NoError(t, err)
	require.NotNil(t, generated)
	assert.True(t, generated.Metadata.PublicOnly)
	assert.True(t, repo.tokenByDisplayID(generated.Metadata.ID).PublicOnly)
}

func TestAPITokenUsecase_Generate_RejectsReadWriteForNonEditor(t *testing.T) {
	tests := []struct {
		name          string
		accountTypeID int
	}{
		{name: "PLAYER", accountTypeID: info.AccountTypePlayer},
		{name: "EXTDEV", accountTypeID: info.AccountTypeExtDev},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newStubAPITokenRepository()
			users := &tokenStubUserRepository{user: &entity.User{ID: 10, AccountTypeID: tt.accountTypeID}}
			uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, users)

			_, err := uc.Generate(context.Background(), 10, "CLI", "read_write", false)

			assert.ErrorIs(t, err, ErrAPITokenWritePermissionDenied)
			assert.Zero(t, repo.saveCalls)
		})
	}
}

func TestAPITokenUsecase_Generate_AllowsReadWriteForEditorAndAdmin(t *testing.T) {
	for _, tt := range []struct {
		name          string
		accountTypeID int
	}{
		{name: "EDITOR", accountTypeID: info.AccountTypeEditor},
		{name: "ADMIN", accountTypeID: info.AccountTypeAdmin},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := newStubAPITokenRepository()
			users := &tokenStubUserRepository{user: &entity.User{ID: 10, AccountTypeID: tt.accountTypeID}}
			uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, users)

			generated, err := uc.Generate(context.Background(), 10, "CLI", "read_write", false)

			require.NoError(t, err)
			require.NotNil(t, generated)
			assert.Equal(t, "read_write", generated.Metadata.Permission)
		})
	}
}

func TestAPITokenUsecase_Generate_RejectsInvalidPermission(t *testing.T) {
	repo := newStubAPITokenRepository()
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{user: &entity.User{ID: 10}})

	_, err := uc.Generate(context.Background(), 10, "CLI", "write", false)

	assert.ErrorIs(t, err, ErrInvalidAPITokenPermission)
	assert.Zero(t, repo.saveCalls)
}

func TestAPITokenUsecase_ListAndRename(t *testing.T) {
	repo := newStubAPITokenRepository()
	token := newAPITokenForTest(t, 5, 10, "CLI", "plain-token", new("plain"), nil)
	repo.tokens[token.ID] = token
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{})

	tokens, err := uc.List(context.Background(), 10)
	require.NoError(t, err)
	require.Len(t, tokens, 1)
	assert.Equal(t, "CLI", tokens[0].Name)
	assert.Equal(t, "read_write", tokens[0].Permission)

	renamed, err := uc.Rename(context.Background(), 10, apiTokenDisplayIDForTest(5), "  Batch  ")
	require.NoError(t, err)
	assert.Equal(t, "Batch", renamed.Name)
	assert.Equal(t, "Batch", repo.tokens[5].Name.String())
}

func TestAPITokenUsecase_Validate_UpdatesLastUsedAtWithoutDerivingLegacyPrefix(t *testing.T) {
	now := time.Date(2026, 7, 22, 15, 0, 0, 0, time.UTC)
	repo := newStubAPITokenRepository()
	legacy := newAPITokenForTest(t, 1, 10, "既存のトークン", "legacy-token", nil, nil)
	repo.tokens[legacy.ID] = legacy
	uc := newAPITokenUsecaseWithClock(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{user: &entity.User{ID: 10}}, func() time.Time { return now })

	user, token, err := uc.Validate(context.Background(), "legacy-token")

	require.NoError(t, err)
	assert.Equal(t, 10, user.ID)
	assert.Nil(t, token.TokenPrefix)
	require.NotNil(t, token.LastUsedAt)
	assert.Equal(t, now, *token.LastUsedAt)
	assert.Equal(t, 0, repo.saveCalls)
	assert.Equal(t, 1, repo.usageCalls)
}

func TestAPITokenUsecase_Validate_DoesNotUpdateRecentLastUsedAt(t *testing.T) {
	now := time.Date(2026, 7, 22, 15, 0, 0, 0, time.UTC)
	lastUsedAt := now.Add(-30 * time.Minute)
	repo := newStubAPITokenRepository()
	token := newAPITokenForTest(t, 1, 10, "CLI", "plain-token", new("plain"), &lastUsedAt)
	repo.tokens[token.ID] = token
	uc := newAPITokenUsecaseWithClock(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{user: &entity.User{ID: 10}}, func() time.Time { return now })

	_, _, err := uc.Validate(context.Background(), "plain-token")

	require.NoError(t, err)
	assert.Zero(t, repo.saveCalls)
	assert.Zero(t, repo.usageCalls)
}

func TestAPITokenUsecase_Validate_InvalidCases(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		repo  *stubAPITokenRepository
		users *tokenStubUserRepository
	}{
		{name: "空トークン", raw: "", repo: newStubAPITokenRepository(), users: &tokenStubUserRepository{}},
		{name: "トークン不明", raw: "unknown", repo: newStubAPITokenRepository(), users: &tokenStubUserRepository{}},
		{name: "ユーザー不明", raw: "valid", repo: func() *stubAPITokenRepository {
			repo := newStubAPITokenRepository()
			repo.findErr = repository.ErrAPITokenNotFound
			repo.tokens[1] = newAPITokenForTest(t, 1, 10, "CLI", "valid", new("valid"), nil)
			return repo
		}(), users: &tokenStubUserRepository{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, tt.repo, tt.users)
			_, _, err := uc.Validate(context.Background(), tt.raw)
			assert.ErrorIs(t, err, ErrInvalidAPIToken)
		})
	}
}

func TestAPITokenUsecase_Delete_IsScopedToOwner(t *testing.T) {
	repo := newStubAPITokenRepository()
	repo.tokens[1] = newAPITokenForTest(t, 1, 10, "CLI", "plain-token", new("plain"), nil)
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{})

	err := uc.Delete(context.Background(), 11, apiTokenDisplayIDForTest(1))
	assert.ErrorIs(t, err, ErrAPITokenNotFound)
	assert.Contains(t, repo.tokens, uint64(1))

	require.NoError(t, uc.Delete(context.Background(), 10, apiTokenDisplayIDForTest(1)))
	assert.NotContains(t, repo.tokens, uint64(1))
}

func TestAPITokenUsecase_Rename_RejectsOtherOwnersToken(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	repo.tokens[5] = newAPITokenForTest(t, 5, 10, "CLI", "plain-token", new("plain"), nil)
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{})

	// When
	_, err := uc.Rename(context.Background(), 11, apiTokenDisplayIDForTest(5), "Renamed")

	// Then
	// 所有者で絞って検索するため、他人のトークンは見つからない扱いになり、保存もしない。
	require.ErrorIs(t, err, ErrAPITokenNotFound)
	assert.Zero(t, repo.saveCalls)
	assert.Equal(t, "CLI", repo.tokens[5].Name.String())
}

func TestAPITokenUsecase_Rename_RejectsBlankName(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	repo.tokens[5] = newAPITokenForTest(t, 5, 10, "CLI", "plain-token", new("plain"), nil)
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{})

	// When
	_, err := uc.Rename(context.Background(), 10, apiTokenDisplayIDForTest(5), "   ")

	// Then
	// 空白だけの名前は値オブジェクトの検証で弾き、保存もしない。
	require.ErrorIs(t, err, ErrInvalidAPITokenName)
	assert.Zero(t, repo.saveCalls)
	assert.Equal(t, "CLI", repo.tokens[5].Name.String())
}

func TestAPITokenUsecase_Rename_RejectsNameConflict(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	repo.tokens[5] = newAPITokenForTest(t, 5, 10, "CLI", "plain-token", new("plain"), nil)
	repo.saveErr = repository.ErrAPITokenConflict
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{})

	// When
	_, err := uc.Rename(context.Background(), 10, apiTokenDisplayIDForTest(5), "Renamed")

	// Then
	// 同名保存の競合は名前重複エラーに読み替える。
	require.ErrorIs(t, err, ErrAPITokenNameConflict)
}

func TestAPITokenUsecase_Delete_RejectsInvalidID(t *testing.T) {
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, newStubAPITokenRepository(), &tokenStubUserRepository{})

	err := uc.Delete(context.Background(), 10, "invalid")

	assert.ErrorIs(t, err, ErrInvalidAPITokenID)
}

func TestAPITokenUsecase_Delete_RejectsZeroID(t *testing.T) {
	// Given
	repo := newStubAPITokenRepository()
	repo.tokens[1] = newAPITokenForTest(t, 1, 10, "CLI", "plain-token", new("plain"), nil)
	uc := NewAPITokenUsecase(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{})

	// When
	err := uc.Delete(context.Background(), 10, "0")

	// Then
	// 数値として解釈できても0はトークンIDとして無効であり、削除もしない。
	require.ErrorIs(t, err, ErrInvalidAPITokenID)
	assert.Contains(t, repo.tokens, uint64(1))
}

func newAPITokenForTest(t *testing.T, id uint64, userID int, name string, raw string, prefix *string, lastUsedAt *time.Time) *entity.APIToken {
	t.Helper()
	token, err := entity.RestoreAPIToken(id, apiTokenDisplayIDForTest(id), userID, name, hashToken(raw), prefix, lastUsedAt, time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC), "read_write", false)
	require.NoError(t, err)
	return token
}

func cloneAPITokenForTest(token *entity.APIToken) *entity.APIToken {
	cloned, err := entity.RestoreAPIToken(token.ID, token.DisplayID.String(), token.UserID, token.Name.String(), token.HashedToken, token.TokenPrefix, token.LastUsedAt, token.CreatedAt, token.Permission.String(), token.PublicOnly)
	if err != nil {
		panic(err)
	}
	return cloned
}

// apiTokenDisplayIDForTest はテスト用に数値IDから決定的な表示用IDを作ります。
func apiTokenDisplayIDForTest(id uint64) string {
	return fmt.Sprintf("%016x", id)
}

func TestAPITokenUsecase_Validate_UsageUpdateFailureDoesNotRejectRequestAndRetries(t *testing.T) {
	// Given: 利用日時の補助更新だけが失敗する状態
	now := time.Date(2026, 7, 22, 15, 0, 0, 0, time.UTC)
	repo := newStubAPITokenRepository()
	token := newAPITokenForTest(t, 1, 10, "CLI", "plain-token", new("plain"), nil)
	repo.tokens[token.ID] = token
	repo.usageErr = errors.New("database unavailable")
	uc := newAPITokenUsecaseWithClock(nil, apiTokenPassthroughTransactionManager{}, repo, &tokenStubUserRepository{}, func() time.Time { return now })

	// When
	user, _, err := uc.Validate(context.Background(), "plain-token")
	secondUser, _, secondErr := uc.Validate(context.Background(), "plain-token")

	// Then: 認証は継続し、失敗した更新の in-flight 状態は次の試行を妨げない。
	require.NoError(t, err)
	require.NoError(t, secondErr)
	assert.Equal(t, 10, user.ID)
	assert.Equal(t, 10, secondUser.ID)
	assert.Equal(t, 2, repo.usageCalls)
}

func TestAPITokenUsecase_UsageUpdateSuppressesSameTokenWithoutWaiting(t *testing.T) {
	// Given
	uc := newAPITokenUsecaseWithClock(nil, apiTokenPassthroughTransactionManager{}, newStubAPITokenRepository(), &tokenStubUserRepository{}, time.Now)
	require.True(t, uc.(*apiTokenUsecase).startUsageUpdate(1))

	// When: 同一トークンの更新中に別リクエストが到着する。
	started := make(chan bool, 1)
	go func() { started <- uc.(*apiTokenUsecase).startUsageUpdate(1) }()

	// Then: 待機せず抑制し、in-flight を解放すれば再試行できる。
	assert.False(t, <-started)
	uc.(*apiTokenUsecase).finishUsageUpdate(1)
	assert.True(t, uc.(*apiTokenUsecase).startUsageUpdate(1))
	uc.(*apiTokenUsecase).finishUsageUpdate(1)
}
