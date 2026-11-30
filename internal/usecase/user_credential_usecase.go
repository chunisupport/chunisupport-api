package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/reauthtoken"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// UserCredentialUsecase は認証済みユーザー自身の資格情報・プロフィール設定管理を扱います。
type UserCredentialUsecase interface {
	GetUser(ctx context.Context, id int) (*UserOutput, error)
	UpdatePrivacy(ctx context.Context, userID int, isPrivate bool) error
	UpdateUsername(ctx context.Context, userID int, username string, reauthToken reauthtoken.ReauthToken) (string, error)
	DeleteOwnAccount(ctx context.Context, userID int, reauthToken reauthtoken.ReauthToken) error
	ChangeFirebaseAccount(ctx context.Context, userID int, reauthToken reauthtoken.ReauthToken, newAccountToken reauthtoken.ReauthToken) error
}

type clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now().UTC()
}

type userCredentialUsecaseImpl struct {
	db                   repository.Executor
	tm                   TransactionManager
	userRepo             repository.UserRepository
	playerRecordRepo     repository.PlayerRecordRepository
	goalRepo             repository.GoalRepository
	recentSignInVerifier RecentSignInVerifier
	firebaseDeleter      FirebaseUserDeleter
	masterCache          AccountTypeProvider
	clock                clock
	usernamePolicy       service.UsernamePolicy
}

func NewUserCredentialUsecase(
	db repository.Executor,
	tm TransactionManager,
	userRepo repository.UserRepository,
	playerRecordRepo repository.PlayerRecordRepository,
	goalRepo repository.GoalRepository,
	masterCache AccountTypeProvider,
) UserCredentialUsecase {
	if db == nil {
		panic("executor is nil")
	}
	if tm == nil {
		panic("transaction manager is nil")
	}
	if userRepo == nil {
		panic("user repository is nil")
	}
	if playerRecordRepo == nil {
		panic("player record repository is nil")
	}
	if goalRepo == nil {
		panic("goal repository is nil")
	}
	if masterCache == nil {
		panic("master cache is nil")
	}

	return &userCredentialUsecaseImpl{
		db:                   db,
		tm:                   tm,
		userRepo:             userRepo,
		playerRecordRepo:     playerRecordRepo,
		goalRepo:             goalRepo,
		recentSignInVerifier: nil,
		firebaseDeleter:      noopFirebaseUserDeleter{},
		masterCache:          masterCache,
		clock:                systemClock{},
	}
}

// NewUserCredentialUsecaseWithFirebaseServices は recent sign-in 検証と Firebase 削除連携付きの UserCredentialUsecase を生成します。
func NewUserCredentialUsecaseWithFirebaseServices(
	db repository.Executor,
	tm TransactionManager,
	userRepo repository.UserRepository,
	playerRecordRepo repository.PlayerRecordRepository,
	goalRepo repository.GoalRepository,
	recentSignInVerifier RecentSignInVerifier,
	firebaseDeleter FirebaseUserDeleter,
	masterCache AccountTypeProvider,
) UserCredentialUsecase {
	usecase := NewUserCredentialUsecase(db, tm, userRepo, playerRecordRepo, goalRepo, masterCache)
	impl, ok := usecase.(*userCredentialUsecaseImpl)
	if !ok {
		return usecase
	}
	if recentSignInVerifier != nil {
		impl.recentSignInVerifier = recentSignInVerifier
	}
	if firebaseDeleter != nil {
		impl.firebaseDeleter = firebaseDeleter
	}
	return impl
}

// NewUserCredentialUsecaseWithUsernamePolicy は再認証を伴うユーザー名変更を利用可能なユースケースを生成します。
func NewUserCredentialUsecaseWithUsernamePolicy(
	db repository.Executor,
	tm TransactionManager,
	userRepo repository.UserRepository,
	playerRecordRepo repository.PlayerRecordRepository,
	goalRepo repository.GoalRepository,
	recentSignInVerifier RecentSignInVerifier,
	firebaseDeleter FirebaseUserDeleter,
	masterCache AccountTypeProvider,
	usernamePolicy service.UsernamePolicy,
) UserCredentialUsecase {
	if usernamePolicy == nil {
		panic("username policy is nil")
	}
	usecase := NewUserCredentialUsecaseWithFirebaseServices(db, tm, userRepo, playerRecordRepo, goalRepo, recentSignInVerifier, firebaseDeleter, masterCache)
	usecase.(*userCredentialUsecaseImpl).usernamePolicy = usernamePolicy
	return usecase
}

func (s *userCredentialUsecaseImpl) GetUser(ctx context.Context, id int) (*UserOutput, error) {
	user, err := s.userRepo.FindByID(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	var lastScoreUpdate *time.Time
	if user.PlayerID != nil {
		lastScoreUpdate, err = s.playerRecordRepo.GetLastScoreUpdate(ctx, s.db, *user.PlayerID)
		if err != nil {
			return nil, err
		}
	}
	accountTypeName := s.masterCache.GetAccountTypeNameByID(user.AccountTypeID)
	return &UserOutput{Username: user.Username.String(), AccountType: accountTypeName, IsPrivate: user.IsPrivate, LastScoreUpdate: lastScoreUpdate}, nil
}

func (s *userCredentialUsecaseImpl) UpdatePrivacy(ctx context.Context, userID int, isPrivate bool) error {
	return s.tm.Transactional(ctx, func(tx repository.Executor) error {
		user, err := s.userRepo.FindByIDForUpdate(ctx, tx, userID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotFound) {
				return ErrUserNotFound
			}
			return err
		}
		user.ChangePrivacy(isPrivate)
		return s.userRepo.Save(ctx, tx, user)
	})
}

func (s *userCredentialUsecaseImpl) UpdateUsername(ctx context.Context, userID int, usernameString string, reauthToken reauthtoken.ReauthToken) (string, error) {
	newUsername, err := username.NewUserName(usernameString)
	if err != nil {
		return "", convertUsernameError(err)
	}
	reauthInfo, err := s.verifyRecentSignIn(ctx, reauthToken)
	if err != nil {
		return "", err
	}

	err = s.tm.Transactional(ctx, func(tx repository.Executor) error {
		user, err := s.userRepo.FindByIDForUpdate(ctx, tx, userID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotFound) {
				return ErrUserNotFound
			}
			return err
		}
		if _, err := s.validateReauthenticatedUser(ctx, user, reauthInfo, "update_username"); err != nil {
			return err
		}
		if user.Username == newUsername {
			return nil
		}
		if s.usernamePolicy == nil {
			return errors.Join(ErrInternalError, errors.New("username policy is nil"))
		}
		if err := s.usernamePolicy.Validate(newUsername); err != nil {
			if errors.Is(err, service.ErrUsernameForbidden) {
				return ErrUsernameChangeForbidden
			}
			return errors.Join(ErrInternalError, err)
		}
		user.ChangeUsername(newUsername)
		if err := s.userRepo.Save(ctx, tx, user); err != nil {
			if errors.Is(err, repository.ErrDuplicateUsername) {
				return ErrUsernameChangeConflict
			}
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return newUsername.String(), nil
}

func (s *userCredentialUsecaseImpl) DeleteOwnAccount(ctx context.Context, userID int, reauthToken reauthtoken.ReauthToken) error {
	reauthInfo, err := s.verifyRecentSignIn(ctx, reauthToken)
	if err != nil {
		return err
	}

	var deletedUserID int
	var deletedUsername string
	var deletedFirebaseUID string

	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		user, err := s.userRepo.FindByIDForUpdate(ctx, tx, userID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotFound) {
				return ErrUserNotFound
			}
			return err
		}

		firebaseUID, err := s.validateReauthenticatedUser(ctx, user, reauthInfo, "delete_account")
		if err != nil {
			return err
		}
		if err := s.ensureAdminRemainsAfterDeletion(ctx, tx, user); err != nil {
			return err
		}

		deletedUserID = user.ID
		deletedUsername = user.Username.String()
		deletedFirebaseUID = firebaseUID

		if err := s.goalRepo.DeleteByUserID(ctx, tx, userID); err != nil {
			return err
		}
		return s.userRepo.DeleteByID(ctx, tx, userID)
	}); err != nil {
		return err
	}

	if deletedFirebaseUID != "" {
		if err := s.firebaseDeleter.DeleteUser(ctx, deletedFirebaseUID); err != nil {
			slog.ErrorContext(ctx, "failed to delete firebase user after account deletion", "user_id", deletedUserID, "username", deletedUsername, "firebase_uid", deletedFirebaseUID, "error", err)
		}
	}

	return nil
}

// ensureAdminRemainsAfterDeletion は、本人退会で管理者が0人になる場合に退会を拒否します。
// 本人の行をロック済みのため権限は判定中に変わりません。さらにADMIN行をロックしてから数えるので、
// ADMIN同士が同時に退会しても、後続側は先行側の削除後の人数で判定されるか、デッドロック検出で失敗します。
// どちらの場合も管理者は0人になりません。
// 引き継ぐときは、別ユーザーをADMINにしてから退会します（ADMINは自分を降格できません）。
func (s *userCredentialUsecaseImpl) ensureAdminRemainsAfterDeletion(ctx context.Context, tx repository.Executor, user *entity.User) error {
	if !info.HasRole(user.AccountTypeID, info.AccountTypeAdmin) {
		return nil
	}
	adminCount, err := s.userRepo.CountAdminsForUpdate(ctx, tx)
	if err != nil {
		return err
	}
	if adminCount <= 1 {
		return ErrLastAdminCannotDeleteAccount
	}
	return nil
}

// ChangeFirebaseAccount はログインに使う Firebase アカウントを差し替えます。
// 乗っ取りを防ぐため、現在のアカウントと変更先アカウントの両方で recent sign-in を要求します。
// 差し替え後は旧 Firebase ユーザーを削除し、ほかの端末に残った旧アカウントのセッションを失効させます。
// 削除しても旧アカウントで再度サインインすれば新しい UID の Firebase ユーザーが作られるため、旧アカウントでの新規登録は防げません。
func (s *userCredentialUsecaseImpl) ChangeFirebaseAccount(ctx context.Context, userID int, reauthToken reauthtoken.ReauthToken, newAccountToken reauthtoken.ReauthToken) error {
	reauthInfo, err := s.verifyRecentSignIn(ctx, reauthToken)
	if err != nil {
		return err
	}
	newAccountInfo, err := s.verifyRecentSignIn(ctx, newAccountToken)
	if err != nil {
		return err
	}

	var previousFirebaseUID string
	if err := s.tm.Transactional(ctx, func(tx repository.Executor) error {
		user, err := s.userRepo.FindByIDForUpdate(ctx, tx, userID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotFound) {
				return ErrUserNotFound
			}
			return err
		}
		firebaseUID, err := s.validateReauthenticatedUser(ctx, user, reauthInfo, "change_firebase_account")
		if err != nil {
			return err
		}
		if newAccountInfo.UID == firebaseUID {
			return ErrFirebaseAccountUnchanged
		}

		// 変更先 UID が他ユーザーに連携済みかどうかは UNIQUE 制約で判定します。
		user.LinkFirebaseUID(newAccountInfo.UID)
		if err := s.userRepo.LinkFirebaseUID(ctx, tx, user.ID, &firebaseUID, newAccountInfo.UID, user.UpdatedAt); err != nil {
			if errors.Is(err, repository.ErrFirebaseUIDAlreadyLinked) {
				return ErrFirebaseUIDAlreadyLinked
			}
			return err
		}
		previousFirebaseUID = firebaseUID
		return nil
	}); err != nil {
		return err
	}

	slog.InfoContext(ctx, "firebase account changed", "user_id", userID, "previous_firebase_uid", previousFirebaseUID, "new_firebase_uid", newAccountInfo.UID)
	// コミットから削除までの間に旧 UID が別ユーザーへ連携されると、削除によってそのユーザーがログインできなくなります。
	// ただし連携には旧アカウントでの直近のサインインが必要で、影響を受けるのは同時に操作した旧アカウントの持ち主本人に限られます。
	// 偶然には起こり得ないため、UID の再利用禁止などの排他は設けずに許容します。
	if err := s.firebaseDeleter.DeleteUser(ctx, previousFirebaseUID); err != nil {
		slog.ErrorContext(ctx, "failed to delete previous firebase user after firebase account change", "user_id", userID, "firebase_uid", previousFirebaseUID, "error", err)
	}
	return nil
}

func (s *userCredentialUsecaseImpl) validateReauthenticatedUser(ctx context.Context, user *entity.User, reauthInfo *RecentSignInInfo, operation string) (string, error) {
	firebaseUID := normalizeFirebaseUID(user.FirebaseUID)
	if firebaseUID == "" {
		slog.WarnContext(ctx,
			reauthenticationFailureMessage(operation),
			"reason",
			operation+"_firebase_uid_not_linked",
			"user_id",
			user.ID,
			"reauth_uid",
			reauthInfo.UID,
		)
		return "", ErrInvalidCredentials
	}
	if firebaseUID != reauthInfo.UID {
		slog.WarnContext(ctx,
			reauthenticationFailureMessage(operation),
			"reason",
			operation+"_reauth_uid_mismatch",
			"user_id",
			user.ID,
			"reauth_uid",
			reauthInfo.UID,
			"linked_firebase_uid",
			firebaseUID,
		)
		return "", ErrInvalidCredentials
	}

	return firebaseUID, nil
}

func reauthenticationFailureMessage(operation string) string {
	if operation == "delete_account" {
		return "suspicious account deletion authentication failure"
	}
	return "suspicious " + operation + " authentication failure"
}

func normalizeFirebaseUID(firebaseUID *string) string {
	if firebaseUID == nil {
		return ""
	}

	return strings.TrimSpace(*firebaseUID)
}

func (s *userCredentialUsecaseImpl) verifyRecentSignIn(ctx context.Context, reauthToken reauthtoken.ReauthToken) (*RecentSignInInfo, error) {
	if s.recentSignInVerifier == nil {
		return nil, errors.Join(ErrInternalError, errors.New("recent sign-in verifier is nil"))
	}
	if s.clock == nil {
		return nil, errors.Join(ErrInternalError, errors.New("clock is nil"))
	}

	reauthInfo, err := s.recentSignInVerifier.VerifyRecentSignIn(ctx, reauthToken.String())
	if err != nil {
		switch {
		case errors.Is(err, ErrRecentSignInAuthTimeMissing):
			return nil, errors.Join(ErrRecentSignInRequired, err)
		case errors.Is(err, ErrInvalidIDToken):
			return nil, errors.Join(ErrRecentSignInRequired, err)
		case errors.Is(err, ErrInternalError):
			return nil, err
		default:
			return nil, errors.Join(ErrInternalError, err)
		}
	}
	if reauthInfo == nil {
		return nil, errors.Join(ErrInternalError, errors.New("recent sign-in verifier returned nil info"))
	}

	currentTime := s.clock.Now()
	if reauthInfo.AuthTime.After(currentTime.Add(info.RecentSignInFutureAllowance)) {
		return nil, errors.Join(ErrRecentSignInRequired, errors.New("reauth token auth_time is in the future"))
	}
	if currentTime.Sub(reauthInfo.AuthTime) > info.RecentSignInMaxAge {
		return nil, errors.Join(ErrRecentSignInRequired, ErrRecentSignInExpired)
	}

	return reauthInfo, nil
}
