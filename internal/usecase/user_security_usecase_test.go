package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/reauthtoken/reauthtokentest"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUserCredentialUsecase_UpdateUsername(t *testing.T) {
	currentTime := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	uid := "firebase-uid"
	policy, err := service.NewForbiddenUsernamePolicy(nil, []string{"admin"})
	require.NoError(t, err)

	t.Run("再認証後にユーザー名を変更できる", func(t *testing.T) {
		// Given
		repo := new(MockUserRepository)
		verifier := new(mockRecentSignInVerifier)
		verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: uid, AuthTime: currentTime.Add(-time.Minute)}, nil).Once()
		user := &entity.User{ID: 1, Username: usernametest.New(t, "oldname"), FirebaseUID: &uid, AccountTypeID: 1}
		repo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		repo.On("Save", mock.Anything, mock.Anything, mock.MatchedBy(func(saved *entity.User) bool { return saved.Username.String() == "newname" })).Return(nil).Once()
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, repo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, nil, newMockMasterCache(), policy)
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}

		// When
		got, err := uc.UpdateUsername(context.Background(), 1, "newname", reauthtokentest.New(t, "reauth-token"))

		// Then
		assert.NoError(t, err)
		assert.Equal(t, "newname", got)
		repo.AssertExpectations(t)
		verifier.AssertExpectations(t)
	})

	t.Run("禁止語は永続化せず拒否する", func(t *testing.T) {
		repo := new(MockUserRepository)
		verifier := new(mockRecentSignInVerifier)
		verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: uid, AuthTime: currentTime.Add(-time.Minute)}, nil).Once()
		user := &entity.User{ID: 1, Username: usernametest.New(t, "oldname"), FirebaseUID: &uid, AccountTypeID: 1}
		repo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, repo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, nil, newMockMasterCache(), policy)
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}
		_, err := uc.UpdateUsername(context.Background(), 1, "adminuser", reauthtokentest.New(t, "reauth-token"))
		assert.ErrorIs(t, err, ErrUsernameChangeForbidden)
		repo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("現在名が禁止語になっていても再認証後は冪等に成功する", func(t *testing.T) {
		// Given
		repo := new(MockUserRepository)
		verifier := new(mockRecentSignInVerifier)
		verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: uid, AuthTime: currentTime.Add(-time.Minute)}, nil).Once()
		user := &entity.User{ID: 1, Username: usernametest.New(t, "adminuser"), FirebaseUID: &uid, AccountTypeID: 1}
		repo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, repo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, nil, newMockMasterCache(), policy)
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}

		// When
		got, err := uc.UpdateUsername(context.Background(), 1, "adminuser", reauthtokentest.New(t, "reauth-token"))

		// Then
		assert.NoError(t, err)
		assert.Equal(t, "adminuser", got)
		repo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything, mock.Anything)
		repo.AssertExpectations(t)
		verifier.AssertExpectations(t)
	})

	t.Run("UID不一致をユーザー名変更の認証失敗として記録する", func(t *testing.T) {
		// Given
		repo := new(MockUserRepository)
		verifier := new(mockRecentSignInVerifier)
		verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "other-uid", AuthTime: currentTime.Add(-time.Minute)}, nil).Once()
		user := &entity.User{ID: 1, Username: usernametest.New(t, "oldname"), FirebaseUID: &uid, AccountTypeID: 1}
		repo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, repo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, nil, newMockMasterCache(), policy)
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}
		logBuffer := captureDefaultSlog(t)

		// When
		_, err := uc.UpdateUsername(context.Background(), 1, "newname", reauthtokentest.New(t, "reauth-token"))

		// Then
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Contains(t, logBuffer.String(), "suspicious update_username authentication failure")
		assert.Contains(t, logBuffer.String(), "update_username_reauth_uid_mismatch")
		assert.NotContains(t, logBuffer.String(), "account deletion")
	})

	t.Run("Firebase UID未連携をユーザー名変更の認証失敗として記録する", func(t *testing.T) {
		// Given
		repo := new(MockUserRepository)
		verifier := new(mockRecentSignInVerifier)
		verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: uid, AuthTime: currentTime.Add(-time.Minute)}, nil).Once()
		user := &entity.User{ID: 1, Username: usernametest.New(t, "oldname"), AccountTypeID: 1}
		repo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, repo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, nil, newMockMasterCache(), policy)
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}
		logBuffer := captureDefaultSlog(t)

		// When
		_, err := uc.UpdateUsername(context.Background(), 1, "newname", reauthtokentest.New(t, "reauth-token"))

		// Then
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Contains(t, logBuffer.String(), "suspicious update_username authentication failure")
		assert.Contains(t, logBuffer.String(), "update_username_firebase_uid_not_linked")
		assert.NotContains(t, logBuffer.String(), "account deletion")
	})

	t.Run("重複ユーザー名を競合エラーへ変換する", func(t *testing.T) {
		repo := new(MockUserRepository)
		verifier := new(mockRecentSignInVerifier)
		verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: uid, AuthTime: currentTime.Add(-time.Minute)}, nil).Once()
		user := &entity.User{ID: 1, Username: usernametest.New(t, "oldname"), FirebaseUID: &uid, AccountTypeID: 1}
		repo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		repo.On("Save", mock.Anything, mock.Anything, mock.Anything).Return(repository.ErrDuplicateUsername).Once()
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, repo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, nil, newMockMasterCache(), policy)
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}
		_, err := uc.UpdateUsername(context.Background(), 1, "takenname", reauthtokentest.New(t, "reauth-token"))
		assert.ErrorIs(t, err, ErrUsernameChangeConflict)
	})
}

func TestUserSecurityUsecase_GetUser(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	userCredentialUsecase := newTestUserCredentialUsecase(mockUserRepo, nil)

	t.Run("ユーザー取得に成功する", func(t *testing.T) {
		un, _ := username.NewUserName("testuser")
		mockUser := &entity.User{ID: 1, Username: un, IsPrivate: false, AccountTypeID: 1}
		mockUserRepo.On("FindByID", mock.Anything, mock.Anything, 1).Return(mockUser, nil).Once()

		userDTO, err := userCredentialUsecase.GetUser(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, userDTO)
		assert.Equal(t, "testuser", userDTO.Username)
		assert.Equal(t, "PLAYER", userDTO.AccountType)
		assert.False(t, userDTO.IsPrivate)
		mockUserRepo.AssertExpectations(t)
	})

	t.Run("PlayerIDがある場合は最終スコア更新日時を含める", func(t *testing.T) {
		playerID := 10
		lastScoreUpdate := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
		mockUserRepo := new(MockUserRepository)
		playerRecordRepo := &stubPlayerRecordRepository{lastScoreUpdate: &lastScoreUpdate}
		userCredentialUsecase := newTestUserCredentialUsecase(mockUserRepo, playerRecordRepo)

		un, _ := username.NewUserName("playeruser")
		mockUser := &entity.User{ID: 2, Username: un, IsPrivate: true, AccountTypeID: 1, PlayerID: &playerID}
		mockUserRepo.On("FindByID", mock.Anything, mock.Anything, 2).Return(mockUser, nil).Once()

		userDTO, err := userCredentialUsecase.GetUser(context.Background(), 2)
		assert.NoError(t, err)
		assert.NotNil(t, userDTO)
		assert.Equal(t, "playeruser", userDTO.Username)
		assert.True(t, userDTO.IsPrivate)
		if assert.NotNil(t, userDTO.LastScoreUpdate) {
			assert.True(t, userDTO.LastScoreUpdate.Equal(lastScoreUpdate))
		}
		mockUserRepo.AssertExpectations(t)
	})

	t.Run("PlayerIDがある場合に最終スコア更新日時取得が失敗したらエラーを返す", func(t *testing.T) {
		playerID := 11
		mockUserRepo := new(MockUserRepository)
		playerRecordRepo := &stubPlayerRecordRepository{err: errors.New("db error")}
		userCredentialUsecase := newTestUserCredentialUsecase(mockUserRepo, playerRecordRepo)

		un, _ := username.NewUserName("playeruser2")
		mockUser := &entity.User{ID: 3, Username: un, PlayerID: &playerID}
		mockUserRepo.On("FindByID", mock.Anything, mock.Anything, 3).Return(mockUser, nil).Once()

		userDTO, err := userCredentialUsecase.GetUser(context.Background(), 3)
		assert.Error(t, err)
		assert.Nil(t, userDTO)
		mockUserRepo.AssertExpectations(t)
	})
}

func TestUserSecurityUsecase_DeleteUser(t *testing.T) {
	un, _ := username.NewUserName("testuser")
	currentTime := time.Date(2026, 4, 13, 12, 0, 0, 0, time.UTC)
	recentAuthTime := currentTime.Add(-1 * time.Minute)

	t.Run("アカウント削除に成功する", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		tm := &mockTransactionManager{}
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			tm, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		user := &entity.User{ID: 1, Username: un}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		user.FirebaseUID = new("firebase-uid")
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 1).Return(nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))
		assert.NoError(t, err)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("目標をユーザーより先に削除する", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		operations := make([]string, 0, 2)
		goalRepo := &stubGoalRepo{deleteByUserID: func(_ context.Context, _ repository.Executor, userID int) error {
			assert.Equal(t, 1, userID)
			operations = append(operations, "goals")
			return nil
		}}
		userCredentialUsecase := NewUserCredentialUsecase(
			&MockExecutor{},
			&mockTransactionManager{},
			mockUserRepo,
			&stubPlayerRecordRepository{},
			goalRepo,
			recentSignInVerifier,
			nil,
			newMockMasterCache(),
			allowAllUsernamePolicy{},
		)
		userCredentialUsecase.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}

		user := &entity.User{ID: 1, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 1).Run(func(mock.Arguments) {
			operations = append(operations, "user")
		}).Return(nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))

		assert.NoError(t, err)
		assert.Equal(t, []string{"goals", "user"}, operations)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("目標削除に失敗した場合はユーザーを削除しない", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		goalDeleteErr := errors.New("goal delete error")
		goalRepo := &stubGoalRepo{deleteByUserID: func(context.Context, repository.Executor, int) error {
			return goalDeleteErr
		}}
		userCredentialUsecase := NewUserCredentialUsecase(
			&MockExecutor{},
			&mockTransactionManager{},
			mockUserRepo,
			&stubPlayerRecordRepository{},
			goalRepo,
			recentSignInVerifier,
			nil,
			newMockMasterCache(),
			allowAllUsernamePolicy{},
		)
		userCredentialUsecase.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}

		user := &entity.User{ID: 1, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))

		assert.ErrorIs(t, err, goalDeleteErr)
		mockUserRepo.AssertNotCalled(t, "DeleteByID", mock.Anything, mock.Anything, mock.Anything)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("物理削除時にDBエラーが発生した場合はエラーを返す", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		tm := &mockTransactionManager{}
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			tm, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		user := &entity.User{ID: 2, Username: un}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		user.FirebaseUID = new("firebase-uid")
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 2).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 2).Return(errors.New("db error")).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 2, reauthtokentest.New(t, "reauth-token"))
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("不正な再認証トークンなら recent sign-in required を返す", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "invalid-token").Return(nil, errors.Join(ErrInvalidIDToken, errors.New("invalid token"))).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "invalid-token"))
		assert.ErrorIs(t, err, ErrRecentSignInRequired)
		mockUserRepo.AssertNotCalled(t, "FindByIDForUpdate", mock.Anything, mock.Anything, mock.Anything)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("再認証トークンのauth_timeが欠落しているなら recent sign-in required を返す", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "missing-auth-time-token").Return(nil, errors.Join(ErrRecentSignInAuthTimeMissing, errors.New("firebase token auth_time is empty"))).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "missing-auth-time-token"))
		assert.ErrorIs(t, err, ErrRecentSignInRequired)
		assert.ErrorIs(t, err, ErrRecentSignInAuthTimeMissing)
		mockUserRepo.AssertNotCalled(t, "FindByIDForUpdate", mock.Anything, mock.Anything, mock.Anything)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("recent sign-in が期限切れなら削除しない", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "expired-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: currentTime.Add(-info.RecentSignInMaxAge - time.Second)}, nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "expired-token"))
		assert.ErrorIs(t, err, ErrRecentSignInRequired)
		assert.ErrorIs(t, err, ErrRecentSignInExpired)
		mockUserRepo.AssertNotCalled(t, "FindByIDForUpdate", mock.Anything, mock.Anything, mock.Anything)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("recent sign-in が上限ちょうどなら削除する", func(t *testing.T) {
		// Given: 経過時間が上限ちょうど（5分）の再認証情報は期限切れにしない
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		tm := &mockTransactionManager{}
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			tm, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		user := &entity.User{ID: 4, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "boundary-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: currentTime.Add(-info.RecentSignInMaxAge)}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 4).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 4).Return(nil).Once()

		// When
		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 4, reauthtokentest.New(t, "boundary-token"))

		// Then: 上限ちょうどは受理されて削除が進む
		assert.NoError(t, err)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("recent sign-in の auth_time が許容幅ちょうどの未来なら許容する", func(t *testing.T) {
		// Given: 許容幅ちょうど（1分後）の未来時刻は時計のずれとして受理される
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		tm := &mockTransactionManager{}
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			tm, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		user := &entity.User{ID: 3, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "boundary-future-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: currentTime.Add(info.RecentSignInFutureAllowance)}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 3).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 3).Return(nil).Once()

		// When
		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 3, reauthtokentest.New(t, "boundary-future-token"))

		// Then: 許容幅ちょうどは未来すぎる拒否にならない
		assert.NoError(t, err)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("recent sign-in の auth_time が1分を超えて未来なら削除しない", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "future-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: currentTime.Add(info.RecentSignInFutureAllowance + time.Second)}, nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "future-token"))
		assert.ErrorIs(t, err, ErrRecentSignInRequired)
		mockUserRepo.AssertNotCalled(t, "FindByIDForUpdate", mock.Anything, mock.Anything, mock.Anything)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("ユーザーのFirebase UIDと再認証UIDが不一致なら削除しない", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)
		logBuffer := captureDefaultSlog(t)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid-a", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(&entity.User{ID: 1, Username: un, FirebaseUID: new("firebase-uid-b")}, nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Contains(t, logBuffer.String(), "delete_account_reauth_uid_mismatch")
		assert.Contains(t, logBuffer.String(), "firebase-uid-a")
		assert.Contains(t, logBuffer.String(), "firebase-uid-b")
		mockUserRepo.AssertNotCalled(t, "DeleteByID", mock.Anything, mock.Anything, mock.Anything)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("ユーザーにFirebase UIDがなければ削除しない", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)
		logBuffer := captureDefaultSlog(t)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(&entity.User{ID: 1, Username: un}, nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Contains(t, logBuffer.String(), "delete_account_firebase_uid_not_linked")
		assert.Contains(t, logBuffer.String(), "firebase-uid")
		mockUserRepo.AssertNotCalled(t, "DeleteByID", mock.Anything, mock.Anything, mock.Anything)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("ユーザーのFirebase UIDが空文字列なら削除しない", func(t *testing.T) {
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		userCredentialUsecase := newTestUserCredentialUsecaseWithDeleteDependencies(
			&mockTransactionManager{}, mockUserRepo, nil, recentSignInVerifier, currentTime,
		)
		logBuffer := captureDefaultSlog(t)

		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(&entity.User{ID: 1, Username: un, FirebaseUID: new("   ")}, nil).Once()

		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Contains(t, logBuffer.String(), "delete_account_firebase_uid_not_linked")
		assert.Contains(t, logBuffer.String(), "firebase-uid")
		mockUserRepo.AssertNotCalled(t, "DeleteByID", mock.Anything, mock.Anything, mock.Anything)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})
}

func TestUserSecurityUsecase_DeleteUser_Firebase削除連携(t *testing.T) {
	un, _ := username.NewUserName("testuser")
	currentTime := time.Date(2026, 4, 13, 12, 0, 0, 0, time.UTC)
	recentAuthTime := currentTime.Add(-1 * time.Minute)

	// newUsecaseWithDeleter は Firebase 削除役を差し替えた本人削除のユースケースを作ります。
	newUsecaseWithDeleter := func(userRepo repository.UserRepository, verifier RecentSignInVerifier, deleter FirebaseUserDeleter) UserCredentialUsecase {
		uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, userRepo, &stubPlayerRecordRepository{}, &stubGoalRepo{}, verifier, deleter, newMockMasterCache(), allowAllUsernamePolicy{})
		uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}
		return uc
	}

	t.Run("アプリ削除の成功後にFirebaseユーザーを連携UIDで1回だけ削除する", func(t *testing.T) {
		// Given
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		deleter := &recordingFirebaseUserDeleter{}
		userCredentialUsecase := newUsecaseWithDeleter(mockUserRepo, recentSignInVerifier, deleter)

		user := &entity.User{ID: 1, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 1).Run(func(mock.Arguments) {
			// Firebase 削除はアプリ削除より前に呼ばれない
			assert.Empty(t, deleter.deletedUIDs)
		}).Return(nil).Once()

		// When
		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))

		// Then: 連携UIDでちょうど1回呼ばれる
		assert.NoError(t, err)
		assert.Equal(t, []string{"firebase-uid"}, deleter.deletedUIDs)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("アプリ削除後にリクエストがキャンセルされてもFirebaseユーザーを削除する", func(t *testing.T) {
		// Given
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		deleter := &recordingFirebaseUserDeleter{}
		userCredentialUsecase := newUsecaseWithDeleter(mockUserRepo, recentSignInVerifier, deleter)

		user := &entity.User{ID: 1, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 1).Return(nil).Once()

		// When
		err := userCredentialUsecase.DeleteOwnAccount(canceledContext(), 1, reauthtokentest.New(t, "reauth-token"))

		// Then
		assert.NoError(t, err)
		assert.Equal(t, []string{"firebase-uid"}, deleter.deletedUIDs)
		assert.Equal(t, []error{nil}, deleter.ctxErrs)
	})

	t.Run("Firebase側の削除に失敗してもアカウント削除は成功として扱う", func(t *testing.T) {
		// Given: 仕様どおり失敗は記録して成功を維持する
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		deleter := &recordingFirebaseUserDeleter{err: errors.New("firebase unavailable")}
		userCredentialUsecase := newUsecaseWithDeleter(mockUserRepo, recentSignInVerifier, deleter)

		user := &entity.User{ID: 2, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 2).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 2).Return(nil).Once()
		logBuffer := captureDefaultSlog(t)

		// When
		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 2, reauthtokentest.New(t, "reauth-token"))

		// Then: 削除自体は成功し失敗だけが記録される
		assert.NoError(t, err)
		assert.Equal(t, []string{"firebase-uid"}, deleter.deletedUIDs)
		assert.Contains(t, logBuffer.String(), "failed to delete firebase user after account deletion")
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})

	t.Run("アプリ削除に失敗したらFirebase削除を呼ばない", func(t *testing.T) {
		// Given: アプリ側の削除が先に失敗する
		mockUserRepo := new(MockUserRepository)
		recentSignInVerifier := new(mockRecentSignInVerifier)
		deleter := &recordingFirebaseUserDeleter{}
		userCredentialUsecase := newUsecaseWithDeleter(mockUserRepo, recentSignInVerifier, deleter)
		deleteErr := errors.New("db error")

		user := &entity.User{ID: 3, Username: un, FirebaseUID: new("firebase-uid")}
		recentSignInVerifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
		mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 3).Return(user, nil).Once()
		mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 3).Return(deleteErr).Once()

		// When
		err := userCredentialUsecase.DeleteOwnAccount(context.Background(), 3, reauthtokentest.New(t, "reauth-token"))

		// Then: アプリ削除の失敗が返り Firebase 削除は試行しない
		assert.ErrorIs(t, err, deleteErr)
		assert.Empty(t, deleter.deletedUIDs)
		mockUserRepo.AssertExpectations(t)
		recentSignInVerifier.AssertExpectations(t)
	})
}

func TestUserCredentialUsecase_DeleteOwnAccount_管理者不在の防止(t *testing.T) {
	un := usernametest.New(t, "testuser")
	currentTime := time.Date(2026, 4, 13, 12, 0, 0, 0, time.UTC)
	recentAuthTime := currentTime.Add(-1 * time.Minute)

	tests := []struct {
		name string
		// Given
		accountTypeID int
		adminCount    int
		// Then
		wantErr     error
		wantDeleted bool
	}{
		{
			name:          "最後の管理者は退会できない",
			accountTypeID: info.AccountTypeAdmin,
			adminCount:    1,
			wantErr:       ErrLastAdminCannotDeleteAccount,
		},
		{
			name:          "ほかに管理者がいれば管理者も退会できる",
			accountTypeID: info.AccountTypeAdmin,
			adminCount:    2,
			wantDeleted:   true,
		},
		{
			name:          "一般ユーザーは管理者数を確認せずに退会できる",
			accountTypeID: info.AccountTypePlayer,
			wantDeleted:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockUserRepo := new(MockUserRepository)
			verifier := new(mockRecentSignInVerifier)
			deleter := &recordingFirebaseUserDeleter{}
			goalDeleted := false
			goalRepo := &stubGoalRepo{deleteByUserID: func(context.Context, repository.Executor, int) error {
				goalDeleted = true
				return nil
			}}
			uc := NewUserCredentialUsecase(&MockExecutor{}, &mockTransactionManager{}, mockUserRepo, &stubPlayerRecordRepository{}, goalRepo, verifier, deleter, newMockMasterCache(), allowAllUsernamePolicy{})
			uc.(*userCredentialUsecaseImpl).clock = fixedClock{now: currentTime}

			user := &entity.User{ID: 1, Username: un, FirebaseUID: new("firebase-uid"), AccountTypeID: tt.accountTypeID}
			verifier.On("VerifyRecentSignIn", mock.Anything, "reauth-token").Return(&RecentSignInInfo{UID: "firebase-uid", AuthTime: recentAuthTime}, nil).Once()
			mockUserRepo.On("FindByIDForUpdate", mock.Anything, mock.Anything, 1).Return(user, nil).Once()
			if tt.accountTypeID == info.AccountTypeAdmin {
				mockUserRepo.On("CountAdminsForUpdate", mock.Anything, mock.Anything).Return(tt.adminCount, nil).Once()
			}
			if tt.wantDeleted {
				mockUserRepo.On("DeleteByID", mock.Anything, mock.Anything, 1).Return(nil).Once()
			}

			// When
			err := uc.DeleteOwnAccount(context.Background(), 1, reauthtokentest.New(t, "reauth-token"))

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.False(t, goalDeleted)
				assert.Empty(t, deleter.deletedUIDs)
				mockUserRepo.AssertNotCalled(t, "DeleteByID", mock.Anything, mock.Anything, mock.Anything)
			} else {
				assert.NoError(t, err)
				assert.True(t, goalDeleted)
				assert.Equal(t, []string{"firebase-uid"}, deleter.deletedUIDs)
			}
			if tt.accountTypeID != info.AccountTypeAdmin {
				mockUserRepo.AssertNotCalled(t, "CountAdminsForUpdate", mock.Anything, mock.Anything)
			}
			mockUserRepo.AssertExpectations(t)
			verifier.AssertExpectations(t)
		})
	}
}

func captureDefaultSlog(t *testing.T) *strings.Builder {
	t.Helper()

	var buffer strings.Builder
	original := slog.Default()
	logger := slog.New(slog.NewTextHandler(&buffer, nil))
	slog.SetDefault(logger)
	t.Cleanup(func() {
		slog.SetDefault(original)
	})

	return &buffer
}

func TestNewUserCredentialUsecase_必須依存がnilの場合はpanicする(t *testing.T) {
	userRepo := new(MockUserRepository)
	playerRecordRepo := &stubPlayerRecordRepository{}
	goalRepo := &stubGoalRepo{}
	masterCache := newMockMasterCache()
	exec := &MockExecutor{}

	tests := []struct {
		name    string
		build   func()
		message string
	}{
		{
			name: "executorがnil",
			build: func() {
				NewUserCredentialUsecase(nil, &mockTransactionManager{}, userRepo, playerRecordRepo, goalRepo, nil, nil, masterCache, allowAllUsernamePolicy{})
			},
			message: "executor is nil",
		},
		{
			name: "transaction managerがnil",
			build: func() {
				NewUserCredentialUsecase(exec, nil, userRepo, playerRecordRepo, goalRepo, nil, nil, masterCache, allowAllUsernamePolicy{})
			},
			message: "transaction manager is nil",
		},
		{
			name: "user repositoryがnil",
			build: func() {
				NewUserCredentialUsecase(exec, &mockTransactionManager{}, nil, playerRecordRepo, goalRepo, nil, nil, masterCache, allowAllUsernamePolicy{})
			},
			message: "user repository is nil",
		},
		{
			name: "player record repositoryがnil",
			build: func() {
				NewUserCredentialUsecase(exec, &mockTransactionManager{}, userRepo, nil, goalRepo, nil, nil, masterCache, allowAllUsernamePolicy{})
			},
			message: "player record repository is nil",
		},
		{
			name: "goal repositoryがnil",
			build: func() {
				NewUserCredentialUsecase(exec, &mockTransactionManager{}, userRepo, playerRecordRepo, nil, nil, nil, masterCache, allowAllUsernamePolicy{})
			},
			message: "goal repository is nil",
		},
		{
			name: "master cacheがnil",
			build: func() {
				NewUserCredentialUsecase(exec, &mockTransactionManager{}, userRepo, playerRecordRepo, goalRepo, nil, nil, nil, allowAllUsernamePolicy{})
			},
			message: "master cache is nil",
		},
		{
			name: "username policyがnil",
			build: func() {
				NewUserCredentialUsecase(exec, &mockTransactionManager{}, userRepo, playerRecordRepo, goalRepo, nil, nil, masterCache, nil)
			},
			message: "username policy is nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.PanicsWithValue(t, tt.message, tt.build)
		})
	}
}
