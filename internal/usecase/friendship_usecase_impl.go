package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

var (
	ErrInvalidFriendRequest        = errors.New("invalid friend request")
	ErrFriendshipAlreadyExists     = errors.New("friendship already exists")
	ErrFriendRequestNotFound       = errors.New("friend request not found")
	ErrFriendshipLimitExceeded     = errors.New("friendship limit exceeded")
	errFriendshipNilDB             = errors.New("database executor is nil")
	errFriendshipNilTM             = errors.New("transaction manager is nil")
	errFriendshipNilUserRepo       = errors.New("user repository is nil")
	errFriendshipNilFriendshipRepo = errors.New("friendship repository is nil")
)

type friendshipUsecase struct {
	db             repository.Executor
	tm             TransactionManager
	userRepo       repository.UserRepository
	friendshipRepo repository.FriendshipRepository
	now            func() time.Time
}

func NewFriendshipUsecase(
	db repository.Executor,
	tm TransactionManager,
	userRepo repository.UserRepository,
	friendshipRepo repository.FriendshipRepository,
) (FriendshipUsecase, error) {
	if db == nil {
		return nil, errFriendshipNilDB
	}
	if tm == nil {
		return nil, errFriendshipNilTM
	}
	if userRepo == nil {
		return nil, errFriendshipNilUserRepo
	}
	if friendshipRepo == nil {
		return nil, errFriendshipNilFriendshipRepo
	}
	return &friendshipUsecase{
		db:             db,
		tm:             tm,
		userRepo:       userRepo,
		friendshipRepo: friendshipRepo,
		now:            time.Now,
	}, nil
}

// SendRequest は username の完全一致でフレンド申請を送ります。
// 相手を探す唯一の手段なので、枠に空きがある間は未登録の相手を ErrUserNotFound で知らせます。
func (u *friendshipUsecase) SendRequest(ctx context.Context, userID int, username string) error {
	target, err := u.findUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			// 枠が上限のときに未登録の相手だけ結果が変わると、申請を残さずにアカウントの存在を確認できてしまう。
			// 並行する申請で枠が埋まる場合も結果が揃うよう、登録済みの相手と同じく自分の行をロックしてから数える。
			return u.tm.Transactional(ctx, func(tx repository.Executor) error {
				if err := u.lockUser(ctx, tx, userID); err != nil {
					return err
				}
				if err := u.ensureOutgoingSlot(ctx, tx, userID); err != nil {
					return err
				}
				return ErrUserNotFound
			})
		}
		slog.ErrorContext(ctx, "failed to find friend target by username", "username", username, "error", err)
		return err
	}
	if target.ID == userID {
		return ErrInvalidFriendRequest
	}

	return u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.lockUsers(ctx, tx, userID, target.ID); err != nil {
			return err
		}

		outgoing, err := u.friendshipRepo.Find(ctx, tx, userID, target.ID)
		if err != nil {
			return err
		}
		if outgoing != nil {
			return ErrFriendshipAlreadyExists
		}

		if err := u.ensureOutgoingSlot(ctx, tx, userID); err != nil {
			return err
		}

		incoming, err := u.friendshipRepo.Find(ctx, tx, target.ID, userID)
		if err != nil {
			return err
		}
		now := u.now()
		if incoming != nil {
			if incoming.IsPending() {
				return u.acceptMutual(ctx, tx, incoming, userID, target.ID, now)
			}
			return ErrFriendshipAlreadyExists
		}

		request, err := entity.NewFriendRequest(userID, target.ID, now)
		if err != nil {
			return ErrInvalidFriendRequest
		}
		return u.friendshipRepo.Save(ctx, tx, request)
	})
}

func (u *friendshipUsecase) ListFriends(ctx context.Context, userID int) ([]*FriendshipUserOutput, error) {
	rows, err := u.friendshipRepo.ListFriends(ctx, u.db, userID)
	if err != nil {
		return nil, err
	}
	return toFriendshipUserOutputs(rows), nil
}

func (u *friendshipUsecase) ListReceivedRequests(ctx context.Context, userID int) ([]*FriendshipUserOutput, error) {
	rows, err := u.friendshipRepo.ListReceivedRequests(ctx, u.db, userID)
	if err != nil {
		return nil, err
	}
	return toFriendshipUserOutputs(rows), nil
}

func (u *friendshipUsecase) ListSentRequests(ctx context.Context, userID int) ([]*FriendshipUserOutput, error) {
	rows, err := u.friendshipRepo.ListSentRequests(ctx, u.db, userID)
	if err != nil {
		return nil, err
	}
	return toFriendshipUserOutputs(rows), nil
}

// AcceptRequest は届いた申請を承認します。
// 申請がない相手には、登録の有無や自分の枠の空きによらず ErrFriendRequestNotFound を返します。
func (u *friendshipUsecase) AcceptRequest(ctx context.Context, userID int, requesterUsername string) error {
	requester, err := u.findUserByUsername(ctx, requesterUsername)
	if err != nil {
		return missingUserAsRequestNotFound(err)
	}
	if userID == requester.ID {
		return ErrInvalidFriendRequest
	}

	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.lockUsers(ctx, tx, userID, requester.ID); err != nil {
			return err
		}

		// 枠の上限を先に調べると、申請のない登録済みの相手だけ上限エラーになり、存在を確認できてしまう。
		incoming, err := u.friendshipRepo.Find(ctx, tx, requester.ID, userID)
		if err != nil {
			return err
		}
		if incoming == nil || !incoming.IsPending() {
			return ErrFriendRequestNotFound
		}

		if err := u.ensureOutgoingSlot(ctx, tx, userID); err != nil {
			return err
		}

		now := u.now()
		return u.acceptMutual(ctx, tx, incoming, userID, requester.ID, now)
	})
	return missingUserAsRequestNotFound(err)
}

// RejectRequest は届いた申請を拒否します。
// 申請がない相手には、登録の有無によらず ErrFriendRequestNotFound を返します。
func (u *friendshipUsecase) RejectRequest(ctx context.Context, userID int, requesterUsername string) error {
	requester, err := u.findUserByUsername(ctx, requesterUsername)
	if err != nil {
		return missingUserAsRequestNotFound(err)
	}
	if userID == requester.ID {
		return ErrInvalidFriendRequest
	}

	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.lockUsers(ctx, tx, userID, requester.ID); err != nil {
			return err
		}

		incoming, err := u.friendshipRepo.Find(ctx, tx, requester.ID, userID)
		if err != nil {
			return err
		}
		if incoming == nil || !incoming.IsPending() {
			return ErrFriendRequestNotFound
		}
		return u.friendshipRepo.DeletePending(ctx, tx, requester.ID, userID)
	})
	return missingUserAsRequestNotFound(err)
}

// CancelRequest は自分が送った申請を取り消します。
// 申請していない相手には、登録の有無によらず ErrFriendRequestNotFound を返します。
func (u *friendshipUsecase) CancelRequest(ctx context.Context, userID int, targetUsername string) error {
	target, err := u.findUserByUsername(ctx, targetUsername)
	if err != nil {
		return missingUserAsRequestNotFound(err)
	}
	if userID == target.ID {
		return ErrInvalidFriendRequest
	}

	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.lockUsers(ctx, tx, userID, target.ID); err != nil {
			return err
		}

		outgoing, err := u.friendshipRepo.Find(ctx, tx, userID, target.ID)
		if err != nil {
			return err
		}
		if outgoing == nil || !outgoing.IsPending() {
			return ErrFriendRequestNotFound
		}
		return u.friendshipRepo.DeletePending(ctx, tx, userID, target.ID)
	})
	return missingUserAsRequestNotFound(err)
}

// Remove は相手とのフレンド関係を双方向とも削除します。
// 関係のない相手への解除は削除0件の成功になるため、未登録の相手も成功として扱い、登録の有無で結果を変えません。
func (u *friendshipUsecase) Remove(ctx context.Context, userID int, friendUsername string) error {
	friend, err := u.findUserByUsername(ctx, friendUsername)
	if err != nil {
		return ignoreMissingUser(err)
	}
	if userID == friend.ID {
		return ErrInvalidFriendRequest
	}
	err = u.tm.Transactional(ctx, func(tx repository.Executor) error {
		if err := u.lockUsers(ctx, tx, userID, friend.ID); err != nil {
			return err
		}
		return u.friendshipRepo.DeletePair(ctx, tx, userID, friend.ID)
	})
	return ignoreMissingUser(err)
}

// GetSlots はフレンド枠の上限と使用数を返します。
// 上限判定（ensureOutgoingSlot）と同じ件数を返し、画面側で上限の数え方を再実装させないためのものです。
func (u *friendshipUsecase) GetSlots(ctx context.Context, userID int) (*FriendshipSlotsOutput, error) {
	used, err := u.friendshipRepo.CountOutgoingActive(ctx, u.db, userID)
	if err != nil {
		return nil, err
	}
	return &FriendshipSlotsOutput{Limit: info.FriendshipMaxOutgoingActive, Used: used}, nil
}

func (u *friendshipUsecase) findUserByUsername(ctx context.Context, username string) (*entity.User, error) {
	user, err := u.userRepo.FindByUsername(ctx, u.db, username)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	return user, nil
}

// missingUserAsRequestNotFound は未登録ユーザーのエラーを、申請がない場合と同じエラーに置き換えます。
// 両者を区別して返すと、非公開ユーザーの存在を相手に知られずに確認できてしまうためです。
// 元のエラーをラップするとAPIでは user_not_found への変換が優先されるため、意図的に保持しません。
func missingUserAsRequestNotFound(err error) error {
	if errors.Is(err, ErrUserNotFound) {
		return ErrFriendRequestNotFound
	}
	return err
}

// ignoreMissingUser は未登録ユーザーのエラーだけを成功として扱います。
func ignoreMissingUser(err error) error {
	if errors.Is(err, ErrUserNotFound) {
		return nil
	}
	return err
}

func (u *friendshipUsecase) ensureOutgoingSlot(ctx context.Context, exec repository.Executor, userID int) error {
	count, err := u.friendshipRepo.CountOutgoingActive(ctx, exec, userID)
	if err != nil {
		return err
	}
	if count >= info.FriendshipMaxOutgoingActive {
		return ErrFriendshipLimitExceeded
	}
	return nil
}

func (u *friendshipUsecase) lockUser(ctx context.Context, exec repository.Executor, userID int) error {
	user, err := u.userRepo.FindByIDForUpdate(ctx, exec, userID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return ErrUserNotFound
		}
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}
	return nil
}

// lockUsers はフレンド関係の両端を固定順でロックし、相互申請や承認・拒否の競合を防ぎます。
func (u *friendshipUsecase) lockUsers(ctx context.Context, exec repository.Executor, userID int, otherUserID int) error {
	firstID := min(userID, otherUserID)
	secondID := max(userID, otherUserID)
	if err := u.lockUser(ctx, exec, firstID); err != nil {
		return err
	}
	if secondID == firstID {
		return nil
	}
	return u.lockUser(ctx, exec, secondID)
}

func (u *friendshipUsecase) acceptMutual(ctx context.Context, exec repository.Executor, incoming *entity.Friendship, accepterID int, requesterID int, acceptedAt time.Time) error {
	if err := incoming.Accept(acceptedAt); err != nil {
		return ErrInvalidFriendRequest
	}
	if err := u.friendshipRepo.Save(ctx, exec, incoming); err != nil {
		return err
	}
	outgoing, err := entity.NewAcceptedFriendship(accepterID, requesterID, incoming.RequestedAt, acceptedAt)
	if err != nil {
		return ErrInvalidFriendRequest
	}
	return u.friendshipRepo.Save(ctx, exec, outgoing)
}

func toFriendshipUserOutputs(rows []*repository.FriendshipWithUserSummary) []*FriendshipUserOutput {
	items := make([]*FriendshipUserOutput, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.Friendship == nil || row.User == nil {
			continue
		}
		items = append(items, &FriendshipUserOutput{
			Username:       row.User.Username,
			PlayerLevel:    row.User.PlayerLevel,
			PlayerName:     row.User.PlayerName,
			Rating:         row.User.Rating,
			OverpowerValue: row.User.OverpowerValue,
			Possession:     row.User.Possession,
			IsPrivate:      row.User.IsPrivate,
			RequestedAt:    row.Friendship.RequestedAt,
			AcceptedAt:     row.Friendship.AcceptedAt,
		})
	}
	return items
}
