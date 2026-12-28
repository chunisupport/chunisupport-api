package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type stubFriendshipRepo struct {
	relations map[[2]int]*entity.Friendship
	counts    map[int]int
	exists    map[[2]int]bool
	saved     []*entity.Friendship
	deleted   [][2]int
	friends   []*repository.FriendshipWithUserSummary
}

type stubUserRepoForFriendship struct {
	target  *entity.User
	locked  *entity.User
	lockIDs []int
	// err は username での検索を失敗させます。
	err error
	// lockErr は行ロックの取得を失敗させます。検索後に相手が退会した場合などを再現します。
	lockErr error
}

func (s *stubUserRepoForFriendship) FindByUsername(ctx context.Context, exec repository.Executor, username string) (*entity.User, error) {
	return s.target, s.err
}
func (s *stubUserRepoForFriendship) FindByUsernameForUpdate(ctx context.Context, exec repository.Executor, username string) (*entity.User, error) {
	return s.FindByUsername(ctx, exec, username)
}

func (s *stubUserRepoForFriendship) FindByID(ctx context.Context, exec repository.Executor, id int) (*entity.User, error) {
	return nil, errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) FindByIDForUpdate(ctx context.Context, exec repository.Executor, id int) (*entity.User, error) {
	s.lockIDs = append(s.lockIDs, id)
	if s.lockErr != nil {
		return nil, s.lockErr
	}
	if s.locked != nil {
		return s.locked, nil
	}
	return &entity.User{ID: id}, nil
}

func (s *stubUserRepoForFriendship) FindAllWithPlayer(ctx context.Context, exec repository.Executor, limit int, offset int, filter repository.AdminUserFilter) ([]entity.UserWithPlayer, error) {
	return nil, errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) FindAllWithPlayerForAdmin(ctx context.Context, exec repository.Executor, limit int, offset int, filter repository.AdminUserFilter) ([]entity.UserWithPlayer, error) {
	return nil, errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) FindByFirebaseUID(ctx context.Context, exec repository.Executor, uid string) (*entity.User, error) {
	return nil, errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) LinkFirebaseUID(ctx context.Context, exec repository.Executor, userID int, currentUID *string, newUID string, updatedAt time.Time) error {
	return errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) DeleteByID(ctx context.Context, exec repository.Executor, id int) error {
	return errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) CountAdminsForUpdate(ctx context.Context, exec repository.Executor) (int, error) {
	return 0, errors.New("not implemented")
}

func (s *stubUserRepoForFriendship) Save(ctx context.Context, exec repository.Executor, user *entity.User) error {
	return errors.New("not implemented")
}

func newStubFriendshipRepo() *stubFriendshipRepo {
	return &stubFriendshipRepo{
		relations: map[[2]int]*entity.Friendship{},
		counts:    map[int]int{},
		exists:    map[[2]int]bool{},
	}
}

func (s *stubFriendshipRepo) Find(ctx context.Context, exec repository.Executor, userID int, friendUserID int) (*entity.Friendship, error) {
	return s.relations[[2]int{userID, friendUserID}], nil
}

func (s *stubFriendshipRepo) Save(ctx context.Context, exec repository.Executor, friendship *entity.Friendship) error {
	key := [2]int{friendship.UserID, friendship.FriendUserID}
	copied := *friendship
	s.relations[key] = &copied
	s.saved = append(s.saved, &copied)
	return nil
}

func (s *stubFriendshipRepo) DeletePending(ctx context.Context, exec repository.Executor, userID int, friendUserID int) error {
	key := [2]int{userID, friendUserID}
	if s.relations[key] != nil && s.relations[key].StatusID == entity.FriendshipStatusPending {
		delete(s.relations, key)
		s.deleted = append(s.deleted, key)
	}
	return nil
}

func (s *stubFriendshipRepo) DeletePair(ctx context.Context, exec repository.Executor, userID int, friendUserID int) error {
	delete(s.relations, [2]int{userID, friendUserID})
	delete(s.relations, [2]int{friendUserID, userID})
	s.deleted = append(s.deleted, [2]int{userID, friendUserID}, [2]int{friendUserID, userID})
	return nil
}

func (s *stubFriendshipRepo) CountOutgoingActive(ctx context.Context, exec repository.Executor, userID int) (int, error) {
	if count, ok := s.counts[userID]; ok {
		return count, nil
	}
	count := 0
	for key, relation := range s.relations {
		if key[0] == userID && (relation.StatusID == entity.FriendshipStatusPending || relation.StatusID == entity.FriendshipStatusAccepted) {
			count++
		}
	}
	return count, nil
}

func (s *stubFriendshipRepo) ListFriends(ctx context.Context, exec repository.Executor, userID int) ([]*repository.FriendshipWithUserSummary, error) {
	return s.friends, nil
}

func (s *stubFriendshipRepo) ListReceivedRequests(ctx context.Context, exec repository.Executor, userID int) ([]*repository.FriendshipWithUserSummary, error) {
	return nil, nil
}

func (s *stubFriendshipRepo) ListSentRequests(ctx context.Context, exec repository.Executor, userID int) ([]*repository.FriendshipWithUserSummary, error) {
	return nil, nil
}

func (s *stubFriendshipRepo) ExistsMutualAccepted(ctx context.Context, exec repository.Executor, userID int, friendUserID int) (bool, error) {
	return s.exists[[2]int{userID, friendUserID}], nil
}

func testUser(t *testing.T, id int, name string) *entity.User {
	t.Helper()
	uname, err := username.NewUserName(name)
	require.NoError(t, err)
	return &entity.User{ID: id, Username: uname}
}

func TestFriendshipUsecase_SendRequest(t *testing.T) {
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	t.Run("username完全一致で申請を作成する", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err := u.SendRequest(context.Background(), 1, "targetuser")

		// Then
		require.NoError(t, err)
		got := repo.relations[[2]int{1, 2}]
		require.NotNil(t, got)
		assert.Equal(t, entity.FriendshipStatusPending, got.StatusID)
		assert.Equal(t, now, got.RequestedAt)
		assert.Nil(t, got.AcceptedAt)
	})

	t.Run("相手から申請中なら即時に双方向承認する", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		incoming, err := entity.NewFriendRequest(2, 1, now.Add(-time.Hour))
		require.NoError(t, err)
		repo.relations[[2]int{2, 1}] = incoming
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err = u.SendRequest(context.Background(), 1, "targetuser")

		// Then
		require.NoError(t, err)
		assert.Equal(t, entity.FriendshipStatusAccepted, repo.relations[[2]int{2, 1}].StatusID)
		assert.Equal(t, entity.FriendshipStatusAccepted, repo.relations[[2]int{1, 2}].StatusID)
		assert.Equal(t, now, *repo.relations[[2]int{1, 2}].AcceptedAt)
	})

	t.Run("申請時は双方ユーザーをID昇順でロックする", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		userRepo := &stubUserRepoForFriendship{target: testUser(t, 1, "targetuser")}
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       userRepo,
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err := u.SendRequest(context.Background(), 2, "targetuser")

		// Then
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2}, userRepo.lockIDs)
	})

	t.Run("外向きpendingとacceptedが100件なら上限エラー", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		repo.counts[1] = info.FriendshipMaxOutgoingActive
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err := u.SendRequest(context.Background(), 1, "targetuser")

		// Then
		require.ErrorIs(t, err, ErrFriendshipLimitExceeded)
	})

	t.Run("上限到達時でも重複申請はconflictを優先する", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		repo.counts[1] = info.FriendshipMaxOutgoingActive
		existing, err := entity.NewFriendRequest(1, 2, now.Add(-time.Hour))
		require.NoError(t, err)
		repo.relations[[2]int{1, 2}] = existing
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err = u.SendRequest(context.Background(), 1, "targetuser")

		// Then
		require.ErrorIs(t, err, ErrFriendshipAlreadyExists)
	})

	t.Run("自分自身への申請は無効エラー", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 1, "selfuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err := u.SendRequest(context.Background(), 1, "selfuser")

		// Then
		// 自分自身への関係は禁止されているため、保存せずに拒否する。
		require.ErrorIs(t, err, ErrInvalidFriendRequest)
		assert.Empty(t, repo.saved)
		assert.Empty(t, repo.relations)
	})

	t.Run("上限到達時でも自分自身への申請は無効エラーを優先する", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		repo.counts[1] = info.FriendshipMaxOutgoingActive
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 1, "selfuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err := u.SendRequest(context.Background(), 1, "selfuser")

		// Then
		// 自己申請は枠の有無と無関係に不正な申請なので、上限超過より先に拒否する。
		require.ErrorIs(t, err, ErrInvalidFriendRequest)
		assert.Empty(t, repo.saved)
	})

	t.Run("上限の1つ手前なら申請を作成できる", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		repo.counts[1] = info.FriendshipMaxOutgoingActive - 1
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err := u.SendRequest(context.Background(), 1, "targetuser")

		// Then
		// 上限未満なので申請が保存される。比較が1つずれるとここで上限エラーになる。
		require.NoError(t, err)
		require.Len(t, repo.saved, 1)
		got := repo.relations[[2]int{1, 2}]
		require.NotNil(t, got)
		assert.Equal(t, entity.FriendshipStatusPending, got.StatusID)
	})
}

func TestFriendshipUsecase_SendRequest_未登録の相手(t *testing.T) {
	tests := []struct {
		name string
		// Given: 自分から外向きの pending / accepted 件数
		used int
		// Then
		wantErr error
	}{
		{
			name:    "枠に空きがあれば未登録として返す",
			used:    info.FriendshipMaxOutgoingActive - 1,
			wantErr: ErrUserNotFound,
		},
		{
			// 登録済みの相手と結果が分かれると、申請を残さずにアカウントの存在を確認できてしまう。
			name:    "枠が上限なら登録済みの相手と同じ上限エラーを返す",
			used:    info.FriendshipMaxOutgoingActive,
			wantErr: ErrFriendshipLimitExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := newStubFriendshipRepo()
			repo.counts[1] = tt.used
			u := &friendshipUsecase{
				db:             &MockExecutor{},
				tm:             &spyTransactionManager{executor: &MockExecutor{}},
				userRepo:       &stubUserRepoForFriendship{err: repository.ErrUserNotFound},
				friendshipRepo: repo,
				now:            time.Now,
			}

			// When
			err := u.SendRequest(context.Background(), 1, "unregistered")

			// Then
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, repo.saved)
		})
	}
}

// 関係のない相手への操作の結果が登録の有無で変わると、非公開ユーザーの存在を相手に知られずに確認できてしまう。
func TestFriendshipUsecase_関係のない相手への操作は登録の有無で結果を変えない(t *testing.T) {
	privateUser := testUser(t, 2, "privateuser")
	privateUser.IsPrivate = true

	operations := []struct {
		name string
		run  func(u *friendshipUsecase) error
		// Then: 相手の登録の有無によらず返す結果
		want error
	}{
		{
			name: "承認",
			run:  func(u *friendshipUsecase) error { return u.AcceptRequest(context.Background(), 1, "privateuser") },
			want: ErrFriendRequestNotFound,
		},
		{
			name: "拒否",
			run:  func(u *friendshipUsecase) error { return u.RejectRequest(context.Background(), 1, "privateuser") },
			want: ErrFriendRequestNotFound,
		},
		{
			name: "取り消し",
			run:  func(u *friendshipUsecase) error { return u.CancelRequest(context.Background(), 1, "privateuser") },
			want: ErrFriendRequestNotFound,
		},
		{
			name: "解除",
			run:  func(u *friendshipUsecase) error { return u.Remove(context.Background(), 1, "privateuser") },
			want: nil,
		},
	}
	// Given: 相手の状態と、自分の枠の使用数
	targets := []struct {
		name     string
		userRepo stubUserRepoForFriendship
	}{
		{name: "未登録", userRepo: stubUserRepoForFriendship{err: repository.ErrUserNotFound}},
		{name: "非公開ユーザー", userRepo: stubUserRepoForFriendship{target: privateUser}},
		{name: "検索後に退会したユーザー", userRepo: stubUserRepoForFriendship{target: privateUser, lockErr: repository.ErrUserNotFound}},
	}
	slots := []struct {
		name string
		used int
	}{
		{name: "枠に空きがある", used: 0},
		{name: "枠が上限", used: info.FriendshipMaxOutgoingActive},
	}

	for _, operation := range operations {
		for _, target := range targets {
			for _, slot := range slots {
				t.Run(operation.name+"/"+target.name+"/"+slot.name, func(t *testing.T) {
					// Given
					repo := newStubFriendshipRepo()
					repo.counts[1] = slot.used
					userRepo := target.userRepo
					u := &friendshipUsecase{
						db:             &MockExecutor{},
						tm:             &spyTransactionManager{executor: &MockExecutor{}},
						userRepo:       &userRepo,
						friendshipRepo: repo,
						now:            time.Now,
					}

					// When
					err := operation.run(u)

					// Then
					// ErrUserNotFound を含むエラーはAPIで user_not_found になるため、ErrorIs ではなく値そのものを比べる。
					assert.Equal(t, operation.want, err)
				})
			}
		}
	}
}

func TestFriendshipUsecase_AcceptAndReject(t *testing.T) {
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	t.Run("受信申請を承認して双方向acceptedにする", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		incoming, err := entity.NewFriendRequest(2, 1, now.Add(-time.Hour))
		require.NoError(t, err)
		repo.relations[[2]int{2, 1}] = incoming
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "requester"), locked: testUser(t, 1, "selfuser")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err = u.AcceptRequest(context.Background(), 1, "requester")

		// Then
		require.NoError(t, err)
		assert.Equal(t, entity.FriendshipStatusAccepted, repo.relations[[2]int{2, 1}].StatusID)
		assert.Equal(t, entity.FriendshipStatusAccepted, repo.relations[[2]int{1, 2}].StatusID)
	})

	t.Run("承認時に外向きpendingとacceptedが100件なら上限エラー", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		repo.counts[1] = info.FriendshipMaxOutgoingActive
		incoming, err := entity.NewFriendRequest(2, 1, now.Add(-time.Hour))
		require.NoError(t, err)
		repo.relations[[2]int{2, 1}] = incoming
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "requester")},
			friendshipRepo: repo,
			now:            func() time.Time { return now },
		}

		// When
		err = u.AcceptRequest(context.Background(), 1, "requester")

		// Then
		require.ErrorIs(t, err, ErrFriendshipLimitExceeded)
	})

	t.Run("受信申請を拒否するとpendingを削除する", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		incoming, err := entity.NewFriendRequest(2, 1, now.Add(-time.Hour))
		require.NoError(t, err)
		repo.relations[[2]int{2, 1}] = incoming
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "requester")},
			friendshipRepo: repo,
		}

		// When
		err = u.RejectRequest(context.Background(), 1, "requester")

		// Then
		require.NoError(t, err)
		assert.Nil(t, repo.relations[[2]int{2, 1}])
		assert.Contains(t, repo.deleted, [2]int{2, 1})
	})

	t.Run("送信済み申請を取り消すと自分から相手へのpendingを削除する", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		outgoing, err := entity.NewFriendRequest(1, 2, now.Add(-time.Hour))
		require.NoError(t, err)
		repo.relations[[2]int{1, 2}] = outgoing
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
		}

		// When
		err = u.CancelRequest(context.Background(), 1, "targetuser")

		// Then
		require.NoError(t, err)
		assert.Nil(t, repo.relations[[2]int{1, 2}])
		assert.Contains(t, repo.deleted, [2]int{1, 2})
	})

	t.Run("送信済み申請がない場合はnot foundを返す", func(t *testing.T) {
		// Given
		repo := newStubFriendshipRepo()
		u := &friendshipUsecase{
			db:             &MockExecutor{},
			tm:             &spyTransactionManager{executor: &MockExecutor{}},
			userRepo:       &stubUserRepoForFriendship{target: testUser(t, 2, "targetuser")},
			friendshipRepo: repo,
		}

		// When
		err := u.CancelRequest(context.Background(), 1, "targetuser")

		// Then
		require.ErrorIs(t, err, ErrFriendRequestNotFound)
	})
}

func TestFriendshipUsecase_Remove_DeletesPair(t *testing.T) {
	// Given
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)
	repo := newStubFriendshipRepo()
	forward, err := entity.NewAcceptedFriendship(1, 2, now.Add(-time.Hour), now)
	require.NoError(t, err)
	backward, err := entity.NewAcceptedFriendship(2, 1, now.Add(-time.Hour), now)
	require.NoError(t, err)
	repo.relations[[2]int{1, 2}] = forward
	repo.relations[[2]int{2, 1}] = backward
	userRepo := &stubUserRepoForFriendship{target: testUser(t, 2, "frienduser")}
	u := &friendshipUsecase{
		db:             &MockExecutor{},
		tm:             &spyTransactionManager{executor: &MockExecutor{}},
		userRepo:       userRepo,
		friendshipRepo: repo,
	}

	// When
	err = u.Remove(context.Background(), 1, "frienduser")

	// Then
	// 解除は双方向の関係を両方とも消す。片方向だけだと相手側の一覧に残り続ける。
	require.NoError(t, err)
	assert.Nil(t, repo.relations[[2]int{1, 2}])
	assert.Nil(t, repo.relations[[2]int{2, 1}])
	assert.Contains(t, repo.deleted, [2]int{1, 2})
	assert.Contains(t, repo.deleted, [2]int{2, 1})
	assert.Equal(t, []int{1, 2}, userRepo.lockIDs)
}

func TestFriendshipUsecase_Remove_DBエラーは成功として扱わない(t *testing.T) {
	dbErr := errors.New("db error")
	tests := []struct {
		name     string
		userRepo *stubUserRepoForFriendship
	}{
		{name: "相手の検索に失敗", userRepo: &stubUserRepoForFriendship{err: dbErr}},
		{name: "行ロックの取得に失敗", userRepo: &stubUserRepoForFriendship{target: testUser(t, 2, "frienduser"), lockErr: dbErr}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			u := &friendshipUsecase{
				db:             &MockExecutor{},
				tm:             &spyTransactionManager{executor: &MockExecutor{}},
				userRepo:       tt.userRepo,
				friendshipRepo: newStubFriendshipRepo(),
			}

			// When
			err := u.Remove(context.Background(), 1, "frienduser")

			// Then
			assert.ErrorIs(t, err, dbErr)
		})
	}
}

func TestFriendshipUsecase_ListFriends(t *testing.T) {
	// Given
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	name := "PLAYER"
	level := 42
	rating := 17.25
	overpowerValue := 31234.56
	possession := "gold"
	friendship, err := entity.NewAcceptedFriendship(1, 2, now.Add(-time.Hour), now)
	require.NoError(t, err)
	repo := newStubFriendshipRepo()
	repo.friends = []*repository.FriendshipWithUserSummary{{
		Friendship: friendship,
		User: &repository.FriendshipUserSummary{
			UserID: 2, Username: "frienduser", PlayerLevel: &level, PlayerName: &name, Rating: &rating,
			OverpowerValue: &overpowerValue,
			Possession:     &possession,
		},
	}}
	u := &friendshipUsecase{db: &MockExecutor{}, friendshipRepo: repo}

	// When
	got, err := u.ListFriends(context.Background(), 1)

	// Then
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, &FriendshipUserOutput{
		Username: "frienduser", PlayerLevel: &level, PlayerName: &name, Rating: &rating,
		OverpowerValue: &overpowerValue,
		Possession:     &possession,
		RequestedAt:    now.Add(-time.Hour), AcceptedAt: friendship.AcceptedAt,
	}, got[0])
}

func TestUserUsecase_PrivateUserAccessibleByFriend(t *testing.T) {
	// Given
	privateUser := testUser(t, 2, "privateuser")
	privateUser.IsPrivate = true
	repo := newStubFriendshipRepo()
	repo.exists[[2]int{1, 2}] = true
	u := &userUsecase{
		db:             &MockExecutor{},
		userRepo:       &stubUserRepoForFav{user: privateUser},
		playerRepo:     &stubPlayerRepoForFav{},
		friendshipRepo: repo,
	}

	// When
	got, err := u.GetUserProfile(context.Background(), "privateuser", &entity.User{ID: 1})

	// Then
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "privateuser", got.Username)
}

func TestScoreHistoryUsecase_PrivateUserAccessibleByFriend(t *testing.T) {
	// Given
	playerID := 10
	privateUser := testUser(t, 2, "privateuser")
	privateUser.IsPrivate = true
	privateUser.PlayerID = &playerID
	userRepo := new(MockUserRepository)
	userRepo.On("FindByUsername", mock.Anything, mock.Anything, "privateuser").Return(privateUser, nil).Once()
	repo := newStubFriendshipRepo()
	repo.exists[[2]int{1, 2}] = true
	u := &scoreHistoryUsecase{
		exec:           &MockExecutor{},
		userRepo:       userRepo,
		friendshipRepo: repo,
	}

	// When
	got, err := u.findVisibleUser(context.Background(), "privateuser", &entity.User{ID: 1})

	// Then
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "privateuser", got.Username.String())
	userRepo.AssertExpectations(t)
}

func TestFriendshipUsecase_GetSlots(t *testing.T) {
	tests := []struct {
		name string
		// Given: 自分から外向きの pending / accepted 件数
		used int
		// Then: 返すフレンド枠
		expected *FriendshipSlotsOutput
	}{
		{
			name:     "外向きの申請中と承認済みの合計を使用数として上限と一緒に返す",
			used:     3,
			expected: &FriendshipSlotsOutput{Limit: info.FriendshipMaxOutgoingActive, Used: 3},
		},
		{
			name:     "上限に達している場合も使用数をそのまま返す",
			used:     info.FriendshipMaxOutgoingActive,
			expected: &FriendshipSlotsOutput{Limit: info.FriendshipMaxOutgoingActive, Used: info.FriendshipMaxOutgoingActive},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := newStubFriendshipRepo()
			repo.counts[1] = tt.used
			u := &friendshipUsecase{db: &MockExecutor{}, friendshipRepo: repo}

			// When
			got, err := u.GetSlots(context.Background(), 1)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestFriendshipUsecase_GetSlots_件数取得エラーを返す(t *testing.T) {
	// Given
	countErr := errors.New("count failed")
	repo := &errorCountFriendshipRepo{stubFriendshipRepo: newStubFriendshipRepo(), err: countErr}
	u := &friendshipUsecase{db: &MockExecutor{}, friendshipRepo: repo}

	// When
	got, err := u.GetSlots(context.Background(), 1)

	// Then
	require.ErrorIs(t, err, countErr)
	assert.Nil(t, got)
}

// errorCountFriendshipRepo は件数取得だけを失敗させるリポジトリです。
type errorCountFriendshipRepo struct {
	*stubFriendshipRepo
	err error
}

func (r *errorCountFriendshipRepo) CountOutgoingActive(ctx context.Context, exec repository.Executor, userID int) (int, error) {
	return 0, r.err
}
