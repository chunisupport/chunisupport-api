package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername/playernametest"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

type stubUserRepository struct {
	user            *entity.User
	usersWithPlayer []entity.UserWithPlayer
	err             error
	saveErr         error
	savedUser       *entity.User
	deletedUserID   int
	deleteByID      func(context.Context, repository.Executor, int) error
	usersByID       map[int]*entity.User
	lockedIDs       []int
	adminListLimit  int
	adminListOffset int
	adminListCalls  int
}

func (s *stubUserRepository) FindByID(ctx context.Context, exec repository.Executor, id int) (*entity.User, error) {
	return nil, errors.New("not implemented")
}

func (s *stubUserRepository) FindByIDForUpdate(ctx context.Context, exec repository.Executor, id int) (*entity.User, error) {
	s.lockedIDs = append(s.lockedIDs, id)
	if user, ok := s.usersByID[id]; ok {
		return user, nil
	}
	return nil, repository.ErrUserNotFound
}

func (s *stubUserRepository) FindByUsername(ctx context.Context, exec repository.Executor, username string) (*entity.User, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.user, nil
}

func (s *stubUserRepository) FindAllWithPlayerForAdmin(ctx context.Context, exec repository.Executor, limit int, offset int, filter repository.AdminUserFilter) ([]entity.UserWithPlayer, error) {
	s.adminListCalls++
	s.adminListLimit = limit
	s.adminListOffset = offset
	if s.err != nil {
		return nil, s.err
	}
	return s.usersWithPlayer, nil
}

func (s *stubUserRepository) Save(ctx context.Context, exec repository.Executor, user *entity.User) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.savedUser = user
	return nil
}

func (s *stubUserRepository) LinkFirebaseUID(ctx context.Context, exec repository.Executor, userID int, currentUID *string, newUID string, updatedAt time.Time) error {
	return errors.New("not implemented")
}

func (s *stubUserRepository) FindByFirebaseUID(_ context.Context, _ repository.Executor, _ string) (*entity.User, error) {
	return nil, errors.New("not implemented")
}

func (s *stubUserRepository) DeleteByID(ctx context.Context, exec repository.Executor, id int) error {
	if s.deleteByID != nil {
		return s.deleteByID(ctx, exec, id)
	}
	if s.err != nil {
		return s.err
	}
	s.deletedUserID = id
	return nil
}

func (s *stubUserRepository) CountAdminsForUpdate(ctx context.Context, exec repository.Executor) (int, error) {
	return 0, errors.New("not implemented")
}

type userDeletionTransactionManagerStub struct {
	exec          repository.Executor
	transactional bool
	rolledBack    bool
}

func (s *userDeletionTransactionManagerStub) Transactional(ctx context.Context, fn func(repository.Executor) error) error {
	s.transactional = true
	err := fn(s.exec)
	s.rolledBack = err != nil
	return err
}

func TestUserUsecase_DeleteUser_RollsBackWhenUserDeletionFails(t *testing.T) {
	// Given
	un, err := username.NewUserName("testuser")
	require.NoError(t, err)
	deleteErr := errors.New("ユーザー削除失敗")
	tm := &userDeletionTransactionManagerStub{exec: &MockExecutor{}}
	goalDeleted := false
	goalRepo := &stubGoalRepo{deleteByUserID: func(context.Context, repository.Executor, int) error {
		goalDeleted = true
		return nil
	}}
	userRepo := &stubUserRepository{
		user:      &entity.User{ID: 1, Username: un},
		usersByID: map[int]*entity.User{1: {ID: 1, Username: un}, 99: {ID: 99, AccountTypeID: info.AccountTypeAdmin}},
		deleteByID: func(context.Context, repository.Executor, int) error {
			return deleteErr
		},
	}
	service := NewUserUsecase(nil, userRepo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, tm, goalRepo, nil)

	// When
	err = service.DeleteUser(context.Background(), &entity.User{ID: 99, AccountTypeID: info.AccountTypeAdmin}, "testuser")

	// Then
	require.ErrorIs(t, err, deleteErr)
	assert.True(t, goalDeleted)
	assert.True(t, tm.rolledBack)
}

func TestUserUsecase_DeleteUser_DoesNotDeleteUserWhenGoalDeletionFails(t *testing.T) {
	// Given
	un, err := username.NewUserName("testuser")
	require.NoError(t, err)
	deleteErr := errors.New("目標削除失敗")
	tm := &userDeletionTransactionManagerStub{exec: &MockExecutor{}}
	goalRepo := &stubGoalRepo{deleteByUserID: func(context.Context, repository.Executor, int) error {
		return deleteErr
	}}
	userDeletionCalled := false
	userRepo := &stubUserRepository{
		user:      &entity.User{ID: 1, Username: un},
		usersByID: map[int]*entity.User{1: {ID: 1, Username: un}, 99: {ID: 99, AccountTypeID: info.AccountTypeAdmin}},
		deleteByID: func(context.Context, repository.Executor, int) error {
			userDeletionCalled = true
			return nil
		},
	}
	service := NewUserUsecase(nil, userRepo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, tm, goalRepo, nil)

	// When
	err = service.DeleteUser(context.Background(), &entity.User{ID: 99, AccountTypeID: info.AccountTypeAdmin}, "testuser")

	// Then
	require.ErrorIs(t, err, deleteErr)
	assert.False(t, userDeletionCalled)
	assert.True(t, tm.rolledBack)
}

type stubPlayerRecordRepository struct {
	records               []*entity.PlayerRecord
	ratingRecords         []*entity.PlayerRecord
	opTargetCandidates    []repository.PlayerRecordOPTargetCandidate
	opTargetCandidatesErr error
	lastScoreUpdate       *time.Time
	err                   error
}

func (s *stubPlayerRecordRepository) FindByPlayerID(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.records, nil
}

func (s *stubPlayerRecordRepository) FindByPlayerIDAndSongDisplayID(ctx context.Context, exec repository.Executor, playerID int, displayID string) ([]*entity.PlayerRecord, error) {
	return s.FindByPlayerID(ctx, exec, playerID)
}

func (s *stubPlayerRecordRepository) FindByPlayerIDForRating(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.ratingRecords != nil {
		return s.ratingRecords, nil
	}
	return s.records, nil
}

func (s *stubPlayerRecordRepository) FindOPTargetCandidatesByPlayerID(_ context.Context, _ repository.Executor, _ int) ([]repository.PlayerRecordOPTargetCandidate, error) {
	if s.opTargetCandidatesErr != nil {
		return nil, s.opTargetCandidatesErr
	}
	return s.opTargetCandidates, nil
}

func (s *stubPlayerRecordRepository) GetLastScoreUpdate(ctx context.Context, exec repository.Executor, playerID int) (*time.Time, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.lastScoreUpdate, nil
}

type stubUserUpdatedAtQueryService struct {
	result *repository.UserUpdatedAtQueryResult
	err    error
}

func (s *stubUserUpdatedAtQueryService) FindByUsername(ctx context.Context, exec repository.Executor, username string) (*repository.UserUpdatedAtQueryResult, error) {
	return s.result, s.err
}

type stubPlayerRepository struct {
	repository.PlayerRepository
	playerWithHonors *repository.PlayerWithHonors
	err              error
}

type stubPlayerLockedSongRepository struct {
	lockedSongs []*entity.PlayerLockedSong
	err         error
}

func (s *stubPlayerLockedSongRepository) ListByPlayerID(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerLockedSong, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.lockedSongs, nil
}

func (s *stubPlayerLockedSongRepository) Create(ctx context.Context, exec repository.Executor, lockedSong *entity.PlayerLockedSong) error {
	return errors.New("not implemented")
}

func (s *stubPlayerLockedSongRepository) Delete(ctx context.Context, exec repository.Executor, playerID int, songID int, isUltima bool) error {
	return errors.New("not implemented")
}

func (s *stubPlayerLockedSongRepository) BulkCreate(ctx context.Context, exec repository.Executor, lockedSongs []*entity.PlayerLockedSong) error {
	return errors.New("not implemented")
}

func (s *stubPlayerLockedSongRepository) BulkDelete(ctx context.Context, exec repository.Executor, playerID int, songIDs []int, isUltimaFlags []bool) error {
	return errors.New("not implemented")
}

func (s *stubPlayerLockedSongRepository) DeleteBySongID(ctx context.Context, exec repository.Executor, songID int) error {
	return errors.New("not implemented")
}

// newOverpowerTestSong は難易度IDごとの譜面定数から、OVER POWER分母の計算に使う楽曲を作ります。
func newOverpowerTestSong(t *testing.T, id int, constByDifficultyID map[int]float64) *entity.Song {
	t.Helper()
	charts := make([]*entity.Chart, 0, len(constByDifficultyID))
	for difficultyID, value := range constByDifficultyID {
		constant, err := chartconstant.NewChartConstant(value)
		require.NoError(t, err)
		charts = append(charts, &entity.Chart{SongID: id, DifficultyID: difficultyID, Const: constant})
	}
	return &entity.Song{ID: id, Charts: charts}
}

func (s *stubPlayerRepository) FindByID(ctx context.Context, exec repository.Executor, id int) (*entity.Player, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.playerWithHonors == nil {
		return nil, nil
	}
	return s.playerWithHonors.Player, nil
}

func (s *stubPlayerRepository) FindByIDWithHonors(ctx context.Context, exec repository.Executor, id int) (*repository.PlayerWithHonors, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.playerWithHonors, nil
}

func (s *stubPlayerRepository) FindByUserID(ctx context.Context, exec repository.Executor, userID int) (*entity.Player, error) {
	return nil, errors.New("not implemented")
}

func (s *stubPlayerRepository) FindByUserIDForUpdate(ctx context.Context, exec repository.Executor, userID int) (*entity.Player, error) {
	return s.FindByUserID(ctx, exec, userID)
}

func (s *stubPlayerRepository) FindByIDForUpdate(ctx context.Context, exec repository.Executor, id int) (*entity.Player, error) {
	return s.FindByID(ctx, exec, id)
}

func (s *stubPlayerRepository) Save(ctx context.Context, exec repository.Executor, player *entity.Player) error {
	return errors.New("not implemented")
}

func (s *stubPlayerRepository) DeleteByUserID(ctx context.Context, exec repository.Executor, userID int) error {
	return errors.New("not implemented")
}

type stubWorldsendRecordRepository struct {
	records []*entity.PlayerWorldsendRecord
	err     error
}

func (s *stubWorldsendRecordRepository) FindByPlayerID(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerWorldsendRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.records, nil
}

func (s *stubWorldsendRecordRepository) FindByPlayerIDAndSongDisplayID(ctx context.Context, exec repository.Executor, playerID int, displayID string) ([]*entity.PlayerWorldsendRecord, error) {
	return s.FindByPlayerID(ctx, exec, playerID)
}

type stubSongRepository struct {
	song *entity.Song
	err  error
}

func (*stubSongRepository) FindByDisplayIDsForChange(context.Context, repository.Executor, []string) ([]*entity.Song, error) {
	panic("unexpected FindByDisplayIDsForChange")
}

func (*stubSongRepository) DeleteUltimaChart(context.Context, repository.Executor, int) error {
	panic("unexpected DeleteUltimaChart")
}

func (s *stubSongRepository) FindAllExcludingWorldsend(ctx context.Context, exec repository.Executor, includeDeleted bool) ([]*entity.Song, error) {
	return nil, errors.New("not implemented")
}

func (s *stubSongRepository) FindByDisplayID(ctx context.Context, exec repository.Executor, displayID string) (*entity.Song, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.song, nil
}

func (s *stubSongRepository) FindByDisplayIDForChange(ctx context.Context, exec repository.Executor, displayID string) (*entity.Song, error) {
	return nil, errors.New("not implemented")
}

func (s *stubSongRepository) FindByOfficialIdx(ctx context.Context, exec repository.Executor, officialIdx string) (*entity.Song, error) {
	return nil, errors.New("not implemented")
}

func (s *stubSongRepository) FindByOfficialIdxForChange(ctx context.Context, exec repository.Executor, officialIdx string) (*entity.Song, error) {
	return nil, errors.New("not implemented")
}

func (s *stubSongRepository) FindByDisplayIDs(ctx context.Context, exec repository.Executor, displayIDs []string) ([]*entity.Song, error) {
	return nil, errors.New("not implemented")
}

func (s *stubSongRepository) FindLatestUpdatedAt(ctx context.Context, exec repository.Executor) (*time.Time, error) {
	return nil, errors.New("not implemented")
}

func (s *stubSongRepository) Save(ctx context.Context, exec repository.Executor, song *entity.Song) error {
	return errors.New("not implemented")
}

func (s *stubSongRepository) UpdateSongs(ctx context.Context, exec repository.Executor, updates []*repository.SongUpdate) error {
	return errors.New("not implemented")
}

func (s *stubSongRepository) UpdateLockedSongs(context.Context, repository.Executor, []*entity.Song, []*repository.SongUpdate) error {
	return errors.New("not implemented")
}

func (s *stubSongRepository) Create(ctx context.Context, exec repository.Executor, song *entity.Song) (*entity.Song, error) {
	return nil, errors.New("not implemented")
}

type stubSongMasterProvider struct {
	masters         *masterdata.SongMasters
	emblemNames     map[int]string
	emblemBaseNames map[int]string
	possessionNames map[int]string
}

func (s *stubSongMasterProvider) SongMasters() *masterdata.SongMasters {
	return s.masters
}

func (s *stubSongMasterProvider) GetAccountTypeNameByID(id int) string {
	switch id {
	case info.AccountTypePlayer:
		return "PLAYER"
	case info.AccountTypeEditor:
		return "EDITOR"
	case info.AccountTypeAdmin:
		return "ADMIN"
	default:
		return "UNKNOWN"
	}
}

type stubWorldsendChartRepository struct {
	record *entity.WorldsendSongWithChart
	err    error
}

func (s *stubWorldsendChartRepository) FindAll(ctx context.Context, exec repository.Executor, includeDeleted bool) ([]*entity.WorldsendSongWithChart, error) {
	return nil, errors.New("not implemented")
}

func (s *stubWorldsendChartRepository) FindByDisplayID(ctx context.Context, exec repository.Executor, displayID string) (*entity.WorldsendSongWithChart, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.record, nil
}

func (s *stubWorldsendChartRepository) FindByDisplayIDForChange(ctx context.Context, exec repository.Executor, displayID string) (*entity.WorldsendSongWithChart, error) {
	return s.FindByDisplayID(ctx, exec, displayID)
}

func (s *stubWorldsendChartRepository) SaveSong(ctx context.Context, exec repository.Executor, song *entity.Song) error {
	return errors.New("not implemented")
}

func (s *stubWorldsendChartRepository) UpdateSongs(ctx context.Context, exec repository.Executor, updates []*repository.WorldsendUpdate) error {
	return errors.New("not implemented")
}

func (s *stubWorldsendChartRepository) CreateSong(ctx context.Context, exec repository.Executor, song *entity.Song, chart *entity.WorldsendChart) (*entity.WorldsendSongWithChart, error) {
	return nil, errors.New("not implemented")
}

func TestUserUsecase_GetUserProfileWithRecords_UserNotFound(t *testing.T) {
	service := newUserUsecaseForTest(nil, &stubUserRepository{err: repository.ErrUserNotFound}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	_, err := service.GetUserProfileWithRecords(context.Background(), "missing", nil)
	require.ErrorIs(t, err, ErrUserNotFound)
}

func TestUserUsecase_GetUserProfileWithRecords_PlayerNotLinkedReturnsNilPlayerAndRecords(t *testing.T) {
	user := &entity.User{ID: 1}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileWithRecords(context.Background(), "no-player", nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, 1, result.UserID)
	assert.Nil(t, result.Player)
	assert.Nil(t, result.Records)
	assert.Nil(t, result.UpdatedAt)
}

func TestUserUsecase_GetUserProfileWithRecords_PrivateSelf(t *testing.T) {
	now := time.Now()
	un, _ := username.NewUserName("selfuser")
	user := &entity.User{
		ID:        1,
		Username:  un,
		PlayerID:  new(1),
		IsPrivate: true,
	}
	player := &entity.Player{
		ID:        1,
		Name:      playernametest.New(t, "セルフプレイヤー"),
		Level:     1,
		UpdatedAt: now,
	}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	_, err := service.GetUserProfileWithRecords(context.Background(), "selfuser", &entity.User{ID: 1})
	require.NoError(t, err)
}

func TestUserUsecase_GetUserProfileWithRecords_PlayerRepositoryNoRowsReturnsNilPlayerAndRecords(t *testing.T) {
	un, _ := username.NewUserName("tester")
	user := &entity.User{
		ID:       1,
		Username: un,
		PlayerID: new(1),
	}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{err: repository.ErrPlayerNotFound}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileWithRecords(context.Background(), "tester", nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Nil(t, result.Player)
	assert.Nil(t, result.Records)
	assert.Nil(t, result.UpdatedAt)
}

func TestUserUsecase_GetUserUpdatedAt(t *testing.T) {
	now := time.Now()
	user := &entity.User{ID: 1, PlayerID: new(1)}
	playerUpdatedAt := now
	scoreUpdatedAt := now.Add(time.Hour)

	t.Run("レコード更新の方が新しい場合はその時刻を返す", func(t *testing.T) {
		service := newUserUsecaseForTest(
			nil,
			&stubUserRepository{user: user},
			&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: &entity.Player{
				ID:        1,
				Name:      playernametest.New(t, "テストプレイヤー"),
				Level:     1,
				UpdatedAt: playerUpdatedAt,
			}, Honors: []*entity.PlayerHonor{}}},
			&stubPlayerRecordRepository{lastScoreUpdate: &scoreUpdatedAt},
			nil,
			nil,
			nil,
			nil,
			nil,
		)

		result, err := service.GetUserUpdatedAt(context.Background(), "tester", nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotNil(t, result.UpdatedAt)
		assert.True(t, scoreUpdatedAt.Equal(*result.UpdatedAt))
	})

	t.Run("プロフィール更新の方が新しい場合はその時刻を返す", func(t *testing.T) {
		service := newUserUsecaseForTest(
			nil,
			&stubUserRepository{user: user},
			&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: &entity.Player{
				ID:        1,
				Name:      playernametest.New(t, "テストプレイヤー"),
				Level:     1,
				UpdatedAt: playerUpdatedAt,
			}, Honors: []*entity.PlayerHonor{}}},
			&stubPlayerRecordRepository{lastScoreUpdate: new(now.Add(-time.Hour))},
			nil,
			nil,
			nil,
			nil,
			nil,
		)

		result, err := service.GetUserUpdatedAt(context.Background(), "tester", nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotNil(t, result.UpdatedAt)
		assert.True(t, playerUpdatedAt.Equal(*result.UpdatedAt))
	})

	t.Run("プレイヤー未連携時は nil を返す", func(t *testing.T) {
		service := newUserUsecaseForTest(
			nil,
			&stubUserRepository{user: &entity.User{ID: 1}},
			&stubPlayerRepository{},
			&stubPlayerRecordRepository{},
			nil,
			nil,
			nil,
			nil,
			nil,
		)

		result, err := service.GetUserUpdatedAt(context.Background(), "tester", nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Nil(t, result.UpdatedAt)
	})
}

func TestUserUsecase_GetUserUpdatedAt_専用クエリを使用する(t *testing.T) {
	now := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	later := time.Date(2026, 11, 12, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name             string
		playerUpdatedAt  time.Time
		recordsUpdatedAt *time.Time
		expected         time.Time
	}{
		{
			name:             "レコード更新の方が新しい",
			playerUpdatedAt:  now,
			recordsUpdatedAt: &later,
			expected:         later,
		},
		{
			name:             "プロフィール更新の方が新しい",
			playerUpdatedAt:  later,
			recordsUpdatedAt: &now,
			expected:         later,
		},
		{
			name:            "レコード更新日時がない",
			playerUpdatedAt: now,
			expected:        now,
		},
		{
			name:             "更新日時が同じ",
			playerUpdatedAt:  now,
			recordsUpdatedAt: &now,
			expected:         now,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 本番で注入される専用クエリ経路を使う
			service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)
			impl, ok := service.(*userUsecase)
			require.True(t, ok)
			impl.userUpdatedAtQuery = &stubUserUpdatedAtQueryService{
				result: &repository.UserUpdatedAtQueryResult{
					User:             &entity.User{ID: 1, PlayerID: new(10)},
					PlayerUpdatedAt:  &tt.playerUpdatedAt,
					RecordsUpdatedAt: tt.recordsUpdatedAt,
				},
			}

			// When
			result, err := service.GetUserUpdatedAt(context.Background(), "tester", nil)

			// Then
			require.NoError(t, err)
			assert.Equal(t, &UserUpdatedAtOutput{UpdatedAt: &tt.expected}, result)
		})
	}
}

func TestUserUsecase_GetUserUpdatedAt_専用クエリでも非公開設定を検証する(t *testing.T) {
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)
	impl, ok := service.(*userUsecase)
	require.True(t, ok)
	impl.userUpdatedAtQuery = &stubUserUpdatedAtQueryService{
		result: &repository.UserUpdatedAtQueryResult{
			User: &entity.User{ID: 1, PlayerID: new(10), IsPrivate: true},
		},
	}

	result, err := service.GetUserUpdatedAt(context.Background(), "tester", nil)

	assert.Nil(t, result)
	assert.ErrorIs(t, err, ErrUserPrivate)
}

func TestUserUsecase_GetUserUpdatedAt_専用クエリでプレイヤー未連携の場合は更新日時がnil(t *testing.T) {
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)
	impl, ok := service.(*userUsecase)
	require.True(t, ok)
	impl.userUpdatedAtQuery = &stubUserUpdatedAtQueryService{
		result: &repository.UserUpdatedAtQueryResult{
			User: &entity.User{ID: 1},
		},
	}

	result, err := service.GetUserUpdatedAt(context.Background(), "tester", nil)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Nil(t, result.UpdatedAt)
}

func TestUserUsecase_GetUserUpdatedAt_専用クエリで存在しないユーザーはエラー(t *testing.T) {
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)
	impl, ok := service.(*userUsecase)
	require.True(t, ok)
	impl.userUpdatedAtQuery = &stubUserUpdatedAtQueryService{err: repository.ErrUserNotFound}

	result, err := service.GetUserUpdatedAt(context.Background(), "missing", nil)

	assert.Nil(t, result)
	assert.ErrorIs(t, err, ErrUserNotFound)
}

func TestUserUsecase_GetUserUpdatedAt_専用クエリで非公開ユーザー本人は取得できる(t *testing.T) {
	playerUpdatedAt := time.Now()
	user := &entity.User{ID: 1, PlayerID: new(10), IsPrivate: true}
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)
	impl, ok := service.(*userUsecase)
	require.True(t, ok)
	impl.userUpdatedAtQuery = &stubUserUpdatedAtQueryService{
		result: &repository.UserUpdatedAtQueryResult{
			User:            user,
			PlayerUpdatedAt: &playerUpdatedAt,
		},
	}

	result, err := service.GetUserUpdatedAt(context.Background(), "tester", user)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.UpdatedAt)
	assert.Equal(t, playerUpdatedAt, *result.UpdatedAt)
}

func TestUserUsecase_GetUserProfileWithRecords_Success(t *testing.T) {
	now := time.Now()
	notesValue := notes.Notes(500)
	chartConst, _ := chartconstant.NewChartConstant(12.4)

	score1, _ := score.NewScore(1000000)
	score2, _ := score.NewScore(950000)

	records := []*entity.PlayerRecord{
		{
			PlayerID:    1,
			ChartID:     101,
			Score:       score1,
			ClearLampID: 1,
			ComboLampID: 1,
			FullChainID: 1,
			SlotID:      1,
			SlotOrder:   new(1),
			UpdatedAt:   now,
			Chart: &entity.Chart{
				ID:             101,
				SongID:         1001,
				DifficultyID:   2,
				Const:          chartConst,
				IsConstUnknown: false,
				Notes:          &notesValue,
			},
			Song: &entity.Song{
				ID:        1001,
				DisplayID: "0000000000000001",
				Title:     "Song A",
				Artist:    "Artist A",
				Charts:    []*entity.Chart{},
			},
			ClearLamp:       &master.ClearLampType{ID: 1, Name: "FAILED"},
			ComboLamp:       &master.ComboLampType{ID: 1, Name: "NONE"},
			FullChain:       &master.FullChainType{ID: 1, Name: "NONE"},
			Slot:            &master.Slot{ID: 1, Name: "best"},
			ChartDifficulty: &master.ChartDifficulty{ID: 2, Name: "EXPERT"},
		},
		{
			PlayerID:    1,
			ChartID:     102,
			Score:       score2,
			ClearLampID: 2,
			ComboLampID: 2,
			FullChainID: 2,
			SlotID:      2,
			UpdatedAt:   now,
			Chart: &entity.Chart{
				ID:             102,
				SongID:         1002,
				DifficultyID:   3,
				Const:          chartConst,
				IsConstUnknown: true,
			},
			Song: &entity.Song{
				ID:        1002,
				DisplayID: "0000000000000002",
				Title:     "Song B",
				Artist:    "Artist B",
				Charts:    []*entity.Chart{},
			},
			ClearLamp:       &master.ClearLampType{ID: 2, Name: "CLEAR"},
			ComboLamp:       &master.ComboLampType{ID: 2, Name: "FC"},
			FullChain:       &master.FullChainType{ID: 2, Name: "FC"},
			Slot:            &master.Slot{ID: 2, Name: "new_candidate"},
			ChartDifficulty: &master.ChartDifficulty{ID: 3, Name: "MASTER"},
		},
	}

	playerUpdatedAt := now.Add(-time.Hour)
	rating := 15.0
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 100, OfficialRating: rating, UpdatedAt: playerUpdatedAt}
	user := &entity.User{ID: 1, PlayerID: new(1)}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}}, &stubPlayerRecordRepository{records: records}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileWithRecords(context.Background(), "tester", nil)
	require.NoError(t, err)
	assert.Equal(t, 1, result.UserID)

	assert.True(t, result.Records.UpdatedAt.Equal(now))

	require.Len(t, result.Records.Best, 1)
	assert.Len(t, result.Records.NewCandidate, 1)
	assert.Empty(t, result.Records.BestCandidate)
	assert.Empty(t, result.Records.New)
	assert.Len(t, result.Records.All, 2)

	bestRecord := result.Records.Best[0]
	assert.Equal(t, chartConst, bestRecord.Const)
	require.NotNil(t, bestRecord.Slot)
	assert.Equal(t, "best", *bestRecord.Slot)
	assert.Equal(t, "EXPERT", bestRecord.Difficulty)
}

func TestUserUsecase_GetUserProfileWithRecords_HonorsIsEmptySliceWhenNoHonors(t *testing.T) {
	now := time.Now()
	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 10, UpdatedAt: now}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileWithRecords(context.Background(), "tester", nil)
	require.NoError(t, err)
	require.NotNil(t, result.Player)
	require.NotNil(t, result.Player.Honors)
	assert.Empty(t, result.Player.Honors)
}

func TestUserUsecase_GetUserProfile_OverpowerPercentを最新分母で随時計算する(t *testing.T) {
	now := time.Now()
	un, err := username.NewUserName("tester")
	require.NoError(t, err)
	oldPercent := 1.0
	overpowerValue := 50.0
	user := &entity.User{ID: 1, Username: un, PlayerID: new(1)}
	player := &entity.Player{
		ID:               1,
		Name:             playernametest.New(t, "テストプレイヤー"),
		Level:            1,
		OverpowerValue:   &overpowerValue,
		OverpowerPercent: &oldPercent,
		UpdatedAt:        now,
	}
	deletedSong := newOverpowerTestSong(t, 20, map[int]float64{entity.DifficultyIDMaster: 15.0})
	deletedSong.IsDeleted = true
	songs := []*entity.Song{
		newOverpowerTestSong(t, 10, map[int]float64{entity.DifficultyIDMaster: 14.0}),
		deletedSong,
	}
	usecase := newUserUsecaseWithOverpowerDenominatorForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		songs,
	)

	result, err := usecase.GetUserProfile(context.Background(), "tester", nil)

	require.NoError(t, err)
	require.NotNil(t, result.Player)
	require.NotNil(t, result.Player.OverpowerPercent)
	// 削除済み楽曲は分母に含めない
	assert.Equal(t, service.CalcOverpowerPercent(overpowerValue, service.CalcSongMaxOP(14.0)), *result.Player.OverpowerPercent)
}

func TestUserUsecase_GetUserProfile_未解禁設定を分母に反映する(t *testing.T) {
	now := time.Now()
	un, err := username.NewUserName("tester")
	require.NoError(t, err)
	overpowerValue := 50.0
	user := &entity.User{ID: 1, Username: un, PlayerID: new(1)}
	player := &entity.Player{
		ID:             1,
		Name:           playernametest.New(t, "テストプレイヤー"),
		Level:          1,
		OverpowerValue: &overpowerValue,
		UpdatedAt:      now,
	}
	lockedSong, err := entity.NewPlayerLockedSong(1, 10, false)
	require.NoError(t, err)
	lockedUltima, err := entity.NewPlayerLockedSong(1, 20, true)
	require.NoError(t, err)
	songs := []*entity.Song{
		newOverpowerTestSong(t, 10, map[int]float64{entity.DifficultyIDMaster: 14.0}),
		newOverpowerTestSong(t, 20, map[int]float64{entity.DifficultyIDMaster: 13.0, entity.DifficultyIDUltima: 15.0}),
		newOverpowerTestSong(t, 30, map[int]float64{entity.DifficultyIDMaster: 12.0}),
	}
	usecase := newUserUsecaseWithOverpowerDenominatorForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{},
		nil,
		nil,
		nil,
		nil,
		nil,
		&stubPlayerLockedSongRepository{lockedSongs: []*entity.PlayerLockedSong{lockedSong, lockedUltima}},
		songs,
	)

	result, err := usecase.GetUserProfile(context.Background(), "tester", nil)

	require.NoError(t, err)
	require.NotNil(t, result.Player)
	require.NotNil(t, result.Player.OverpowerPercent)
	// 楽曲10は丸ごと、楽曲20はULTIMAとの差分だけ除く
	wantDenominator := service.CalcSongMaxOP(13.0) + service.CalcSongMaxOP(12.0)
	assert.InDelta(t, service.CalcOverpowerPercent(overpowerValue, wantDenominator), *result.Player.OverpowerPercent, 1e-9)
}

func TestUserUsecase_GetUserProfile_同一楽曲の通常譜面とUltimaロックは最大OPのみ分母から減算する(t *testing.T) {
	now := time.Now()
	un, err := username.NewUserName("tester")
	require.NoError(t, err)
	overpowerValue := 50.0
	user := &entity.User{ID: 1, Username: un, PlayerID: new(1)}
	player := &entity.Player{
		ID:             1,
		Name:           playernametest.New(t, "テストプレイヤー"),
		Level:          1,
		OverpowerValue: &overpowerValue,
		UpdatedAt:      now,
	}
	lockedSong, err := entity.NewPlayerLockedSong(1, 10, false)
	require.NoError(t, err)
	lockedUltima, err := entity.NewPlayerLockedSong(1, 10, true)
	require.NoError(t, err)
	songs := []*entity.Song{
		newOverpowerTestSong(t, 10, map[int]float64{entity.DifficultyIDMaster: 13.0, entity.DifficultyIDUltima: 15.0}),
		newOverpowerTestSong(t, 30, map[int]float64{entity.DifficultyIDMaster: 12.0}),
	}
	usecase := newUserUsecaseWithOverpowerDenominatorForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{},
		nil,
		nil,
		nil,
		nil,
		nil,
		&stubPlayerLockedSongRepository{lockedSongs: []*entity.PlayerLockedSong{lockedSong, lockedUltima}},
		songs,
	)

	result, err := usecase.GetUserProfile(context.Background(), "tester", nil)

	require.NoError(t, err)
	require.NotNil(t, result.Player)
	require.NotNil(t, result.Player.OverpowerPercent)
	assert.InDelta(t, service.CalcOverpowerPercent(overpowerValue, service.CalcSongMaxOP(12.0)), *result.Player.OverpowerPercent, 1e-9)
}

func TestUserUsecase_GetUserProfile_通常譜面未解禁はULTIMAを含む楽曲の最大OPを分母から除く(t *testing.T) {
	now := time.Now()
	un, err := username.NewUserName("tester")
	require.NoError(t, err)
	overpowerValue := 50.0
	user := &entity.User{ID: 1, Username: un, PlayerID: new(1)}
	player := &entity.Player{
		ID:             1,
		Name:           playernametest.New(t, "テストプレイヤー"),
		Level:          1,
		OverpowerValue: &overpowerValue,
		UpdatedAt:      now,
	}
	lockedSong, err := entity.NewPlayerLockedSong(1, 10, false)
	require.NoError(t, err)
	songs := []*entity.Song{
		newOverpowerTestSong(t, 10, map[int]float64{entity.DifficultyIDMaster: 13.0, entity.DifficultyIDUltima: 15.0}),
		newOverpowerTestSong(t, 30, map[int]float64{entity.DifficultyIDMaster: 12.0}),
	}
	usecase := newUserUsecaseWithOverpowerDenominatorForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{},
		nil,
		nil,
		nil,
		nil,
		nil,
		&stubPlayerLockedSongRepository{lockedSongs: []*entity.PlayerLockedSong{lockedSong}},
		songs,
	)

	result, err := usecase.GetUserProfile(context.Background(), "tester", nil)

	require.NoError(t, err)
	require.NotNil(t, result.Player)
	require.NotNil(t, result.Player.OverpowerPercent)
	// 通常譜面群が未解禁の楽曲は分子からも消えるため、ULTIMA分ではなく楽曲最大OPを丸ごと除く。
	assert.InDelta(t, service.CalcOverpowerPercent(overpowerValue, service.CalcSongMaxOP(12.0)), *result.Player.OverpowerPercent, 1e-9)
}

func TestUserUsecase_GetUserProfileWithRecords_未プレイを常に補完する(t *testing.T) {
	now := time.Now()
	scorePlayed, _ := score.NewScore(1000000)
	chartConst, _ := chartconstant.NewChartConstant(12.4)

	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 1, UpdatedAt: now.Add(-time.Hour)}
	playedSong := &entity.Song{ID: 10, DisplayID: "song10", Charts: []*entity.Chart{{ID: 1001, SongID: 10, DifficultyID: 3, Const: chartConst}}}
	unplayedSong := &entity.Song{ID: 20, DisplayID: "song20", Charts: []*entity.Chart{{ID: 2001, SongID: 20, DifficultyID: 4, Const: chartConst}}}
	weSong := &entity.Song{ID: 30, DisplayID: "we30"}
	weChart := &entity.WorldsendChart{ID: 3001, SongID: 30}

	service := newUserUsecaseWithSongCatalogForTest(
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{{
			ChartID:         1001,
			Score:           scorePlayed,
			UpdatedAt:       now,
			Chart:           playedSong.Charts[0],
			Song:            playedSong,
			ChartDifficulty: &master.ChartDifficulty{ID: 3, Name: "expert"},
		}}},
		&stubWorldsendRecordRepository{},
		&stubSongMasterProvider{masters: &masterdata.SongMasters{DifficultyNamesByID: map[int]string{3: "EXPERT", 4: "MASTER"}, Difficulties: map[string]master.ChartDifficulty{"EXPERT": {ID: 3, Name: "EXPERT", SortOrder: 2}, "MASTER": {ID: 4, Name: "MASTER", SortOrder: 3}}}},
		[]*entity.Song{playedSong, unplayedSong},
		[]*entity.WorldsendSongWithChart{{Song: weSong, Chart: weChart}},
	)

	result, err := service.GetUserProfileWithRecords(context.Background(), "tester", nil)
	require.NoError(t, err)

	require.Len(t, result.Records.All, 2)
	assert.True(t, result.Records.All[0].IsPlayed, "expected first record is played")
	assert.True(t, result.Records.All[0].IsOPTarget, "expected played record is OP target")
	assert.False(t, result.Records.All[1].IsPlayed, "expected second record is unplayed")
	assert.False(t, result.Records.All[1].IsOPTarget, "expected unplayed completion record is not OP target")
	assert.Empty(t, result.Records.Best)
	assert.Empty(t, result.Records.New)
	assert.Empty(t, result.Records.NewCandidate)
	assert.Empty(t, result.Records.BestCandidate)
	assert.Nil(t, result.Records.All[1].UpdatedAt, "expected unplayed updated_at nil")
	assert.Nil(t, result.Records.All[1].ClearLamp, "expected unplayed clear_lamp nil")
	assert.Equal(t, "EXPERT", result.Records.All[0].Difficulty)
	assert.Equal(t, "MASTER", result.Records.All[1].Difficulty)
	require.Len(t, result.Records.WorldsEnd, 1)
	assert.False(t, result.Records.WorldsEnd[0].IsPlayed, "expected worldsend completion record is unplayed")

	// slot ベースの並びは補完前レコードに依存する
	assert.Nil(t, result.Records.All[0].Slot, "expected all record slot nil")
}

func TestUserUsecase_GetUserProfileWithRecords_IsOPTarget(t *testing.T) {
	now := time.Now()
	sameOPScore, err := score.NewScore(1009000)
	require.NoError(t, err)
	higherOPScore, err := score.NewScore(1010000)
	require.NoError(t, err)
	zeroOPScore, err := score.NewScore(0)
	require.NoError(t, err)
	chartConst, err := chartconstant.NewChartConstant(12.4)
	require.NoError(t, err)

	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 1, UpdatedAt: now}
	records := []*entity.PlayerRecord{
		{
			Score:       sameOPScore,
			ComboLampID: 3,
			UpdatedAt:   now,
			Chart:       &entity.Chart{ID: 1001, SongID: 10, DifficultyID: 3, Const: chartConst},
			Song:        &entity.Song{ID: 10, DisplayID: "song10", Title: "Song 10"},
		},
		{
			Score:       sameOPScore,
			ComboLampID: 3,
			UpdatedAt:   now,
			Chart:       &entity.Chart{ID: 1002, SongID: 10, DifficultyID: 4, Const: chartConst},
			Song:        &entity.Song{ID: 10, DisplayID: "song10", Title: "Song 10"},
		},
		{
			Score:       higherOPScore,
			ComboLampID: 3,
			UpdatedAt:   now,
			Chart:       &entity.Chart{ID: 2001, SongID: 20, DifficultyID: 3, Const: chartConst},
			Song:        &entity.Song{ID: 20, DisplayID: "song20", Title: "Song 20"},
		},
		{
			Score:       zeroOPScore,
			ComboLampID: 1,
			UpdatedAt:   now,
			Chart:       &entity.Chart{ID: 2002, SongID: 20, DifficultyID: 4, Const: chartConst},
			Song:        &entity.Song{ID: 20, DisplayID: "song20", Title: "Song 20"},
		},
	}
	usecase := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{records: records},
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	result, err := usecase.GetUserProfileWithRecords(context.Background(), "tester", nil)

	require.NoError(t, err)
	require.Len(t, result.Records.All, 4)
	assert.False(t, result.Records.All[0].IsOPTarget, "同値の場合は低い難易度を対象にしない")
	assert.True(t, result.Records.All[1].IsOPTarget, "同値の場合は高い難易度を対象にする")
	assert.True(t, result.Records.All[2].IsOPTarget, "同一曲内でOPが最大の譜面を対象にする")
	assert.False(t, result.Records.All[3].IsOPTarget, "同一曲内でOPが低い譜面を対象にしない")
}

func TestCalculateOPTargetChartIDs_両経路が同じ譜面ID集合を返す(t *testing.T) {
	chartConst, err := chartconstant.NewChartConstant(12.4)
	require.NoError(t, err)
	sameOPScore, err := score.NewScore(1009000)
	require.NoError(t, err)
	higherOPScore, err := score.NewScore(1010000)
	require.NoError(t, err)

	type play struct {
		chartID      int
		songID       int
		difficultyID int
		playScore    score.Score
		comboLampID  int
	}

	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		plays    []play
		expected map[int]struct{}
	}{
		{
			name: "同値の場合は難易度IDが大きい譜面を選ぶ",
			plays: []play{
				{chartID: 1001, songID: 10, difficultyID: 3, playScore: sameOPScore, comboLampID: 3},
				{chartID: 1002, songID: 10, difficultyID: 4, playScore: sameOPScore, comboLampID: 3},
			},
			expected: map[int]struct{}{1002: {}},
		},
		{
			name: "同値のタイブレークは難易度の高い譜面が先でも変わらない",
			plays: []play{
				{chartID: 1002, songID: 10, difficultyID: 4, playScore: sameOPScore, comboLampID: 3},
				{chartID: 1001, songID: 10, difficultyID: 3, playScore: sameOPScore, comboLampID: 3},
			},
			expected: map[int]struct{}{1002: {}},
		},
		{
			name: "OVER POWERが高い譜面を難易度IDより優先する",
			plays: []play{
				{chartID: 2002, songID: 20, difficultyID: 4, playScore: sameOPScore, comboLampID: 3},
				{chartID: 2001, songID: 20, difficultyID: 3, playScore: higherOPScore, comboLampID: 3},
			},
			expected: map[int]struct{}{2001: {}},
		},
		{
			name: "曲ごとに独立して対象譜面を選ぶ",
			plays: []play{
				{chartID: 1001, songID: 10, difficultyID: 3, playScore: sameOPScore, comboLampID: 3},
				{chartID: 1002, songID: 10, difficultyID: 4, playScore: sameOPScore, comboLampID: 3},
				{chartID: 2002, songID: 20, difficultyID: 4, playScore: sameOPScore, comboLampID: 3},
				{chartID: 2001, songID: 20, difficultyID: 3, playScore: higherOPScore, comboLampID: 3},
			},
			expected: map[int]struct{}{1002: {}, 2001: {}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 同じプレイをレコードと候補の両方で表す
			records := make([]*entity.PlayerRecord, 0, len(tt.plays))
			candidates := make([]repository.PlayerRecordOPTargetCandidate, 0, len(tt.plays))
			for _, p := range tt.plays {
				records = append(records, &entity.PlayerRecord{
					ChartID:     p.chartID,
					Score:       p.playScore,
					ComboLampID: p.comboLampID,
					UpdatedAt:   now,
					Chart: &entity.Chart{
						ID:           p.chartID,
						SongID:       p.songID,
						DifficultyID: p.difficultyID,
						Const:        chartConst,
					},
					Song: &entity.Song{ID: p.songID},
				})
				candidates = append(candidates, repository.PlayerRecordOPTargetCandidate{
					ChartID:       p.chartID,
					SongID:        p.songID,
					DifficultyID:  p.difficultyID,
					Score:         p.playScore,
					ComboLampID:   p.comboLampID,
					ChartConstant: chartConst,
				})
			}

			// When
			fromRecords := calculateOPTargetChartIDs(records)
			fromCandidates := calculateOPTargetChartIDsFromCandidates(candidates)

			// Then: タイブレークを含む現行の選択と、2経路の一致を確認する
			assert.Equal(t, tt.expected, fromRecords)
			assert.Equal(t, fromRecords, fromCandidates)
		})
	}
}

func TestUserUsecase_GetUserProfileRatingView_Success(t *testing.T) {
	now := time.Now()
	notesValue := notes.Notes(500)
	chartConst, _ := chartconstant.NewChartConstant(12.4)

	score1, _ := score.NewScore(1000000)
	score2, _ := score.NewScore(950000)

	records := []*entity.PlayerRecord{
		{
			PlayerID:    1,
			ChartID:     101,
			Score:       score1,
			ClearLampID: 1,
			ComboLampID: 1,
			FullChainID: 1,
			SlotID:      1,
			SlotOrder:   new(1),
			UpdatedAt:   now,
			Chart: &entity.Chart{
				ID:             101,
				SongID:         1001,
				DifficultyID:   2,
				Const:          chartConst,
				IsConstUnknown: false,
				Notes:          &notesValue,
			},
			Song: &entity.Song{
				ID:        1001,
				DisplayID: "0000000000000001",
				Title:     "Song A",
				Artist:    "Artist A",
				Charts:    []*entity.Chart{},
			},
			ClearLamp:       &master.ClearLampType{ID: 1, Name: "FAILED"},
			ComboLamp:       &master.ComboLampType{ID: 1, Name: "NONE"},
			FullChain:       &master.FullChainType{ID: 1, Name: "NONE"},
			Slot:            &master.Slot{ID: 1, Name: "best"},
			ChartDifficulty: &master.ChartDifficulty{ID: 2, Name: "EXPERT"},
		},
		{
			PlayerID:    1,
			ChartID:     102,
			Score:       score2,
			ClearLampID: 2,
			ComboLampID: 2,
			FullChainID: 2,
			SlotID:      2,
			UpdatedAt:   now,
			Chart: &entity.Chart{
				ID:             102,
				SongID:         1002,
				DifficultyID:   3,
				Const:          chartConst,
				IsConstUnknown: true,
			},
			Song: &entity.Song{
				ID:        1002,
				DisplayID: "0000000000000002",
				Title:     "Song B",
				Artist:    "Artist B",
				Charts:    []*entity.Chart{},
			},
			ClearLamp:       &master.ClearLampType{ID: 2, Name: "CLEAR"},
			ComboLamp:       &master.ComboLampType{ID: 2, Name: "FC"},
			FullChain:       &master.FullChainType{ID: 2, Name: "FC"},
			Slot:            &master.Slot{ID: 2, Name: "new_candidate"},
			ChartDifficulty: &master.ChartDifficulty{ID: 3, Name: "MASTER"},
		},
	}

	playerUpdatedAt := now.Add(-time.Hour)
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 100, UpdatedAt: playerUpdatedAt}
	user := &entity.User{ID: 1, PlayerID: new(1)}
	opTargetCandidates := []repository.PlayerRecordOPTargetCandidate{
		{ChartID: 101, SongID: 1001, DifficultyID: 2, Score: score1, ComboLampID: 1, ChartConstant: chartConst},
		{ChartID: 102, SongID: 1002, DifficultyID: 3, Score: score2, ComboLampID: 2, ChartConstant: chartConst},
	}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}}, &stubPlayerRecordRepository{records: records, ratingRecords: records, opTargetCandidates: opTargetCandidates}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileRatingView(context.Background(), "tester", nil)
	require.NoError(t, err)

	assert.True(t, result.Records.UpdatedAt.Equal(now))
	assert.Len(t, result.Records.Best, 1)
	assert.Len(t, result.Records.NewCandidate, 1)
	assert.Empty(t, result.Records.BestCandidate)
	assert.Empty(t, result.Records.New)
	assert.True(t, result.Records.Best[0].IsOPTarget)
	assert.True(t, result.Records.NewCandidate[0].IsOPTarget)
}

func TestUserUsecase_GetUserProfileRatingView_OP対象は全譜面候補から判定する(t *testing.T) {
	// Given
	now := time.Now()
	chartConst, err := chartconstant.NewChartConstant(12.4)
	require.NoError(t, err)
	ratingRecordScore, err := score.NewScore(1000000)
	require.NoError(t, err)
	higherOPScore, err := score.NewScore(1010000)
	require.NoError(t, err)
	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), UpdatedAt: now}
	ratingRecord := &entity.PlayerRecord{
		ChartID:     101,
		Score:       ratingRecordScore,
		ComboLampID: 1,
		UpdatedAt:   now,
		Chart:       &entity.Chart{ID: 101, SongID: 10, DifficultyID: 3, Const: chartConst},
		Slot:        &master.Slot{ID: 1, Name: "best"},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{
			ratingRecords: []*entity.PlayerRecord{ratingRecord},
			opTargetCandidates: []repository.PlayerRecordOPTargetCandidate{
				{ChartID: 101, SongID: 10, DifficultyID: 3, Score: ratingRecordScore, ComboLampID: 1, ChartConstant: chartConst},
				{ChartID: 102, SongID: 10, DifficultyID: 4, Score: higherOPScore, ComboLampID: 3, ChartConstant: chartConst},
			},
		},
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	// When
	result, err := service.GetUserProfileRatingView(context.Background(), "tester", nil)

	// Then
	require.NoError(t, err)
	require.Len(t, result.Records.Best, 1)
	assert.False(t, result.Records.Best[0].IsOPTarget)
}

func TestUserUsecase_GetUserProfileRatingView_OP対象候補の取得失敗を返す(t *testing.T) {
	// Given
	expectedErr := errors.New("OP対象候補の取得失敗")
	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー")}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{opTargetCandidatesErr: expectedErr},
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	// When
	result, err := service.GetUserProfileRatingView(context.Background(), "tester", nil)

	// Then
	require.ErrorIs(t, err, expectedErr)
	assert.Nil(t, result)
}

func TestUserUsecase_GetUserProfileRatingView_PlayerNotLinkedReturnsNilPlayerAndRecords(t *testing.T) {
	user := &entity.User{ID: 1}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileRatingView(context.Background(), "no-player", nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Nil(t, result.Player)
	assert.Nil(t, result.Records)
	assert.Nil(t, result.UpdatedAt)
}

func TestUserUsecase_GetUserProfileRecordView_未プレイを常に補完する(t *testing.T) {
	now := time.Now()
	scorePlayed, _ := score.NewScore(1000000)
	chartConst, _ := chartconstant.NewChartConstant(12.4)

	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 1, UpdatedAt: now.Add(-time.Hour)}
	playedSong := &entity.Song{ID: 10, DisplayID: "song10", Charts: []*entity.Chart{{ID: 1001, SongID: 10, DifficultyID: 3, Const: chartConst}}}
	unplayedSong := &entity.Song{ID: 20, DisplayID: "song20", Charts: []*entity.Chart{{ID: 2001, SongID: 20, DifficultyID: 4, Const: chartConst}}}
	weSong := &entity.Song{ID: 30, DisplayID: "we30"}
	weChart := &entity.WorldsendChart{ID: 3001, SongID: 30}

	service := newUserUsecaseWithSongCatalogForTest(
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{{
			ChartID:         1001,
			Score:           scorePlayed,
			UpdatedAt:       now,
			Chart:           playedSong.Charts[0],
			Song:            playedSong,
			ChartDifficulty: &master.ChartDifficulty{ID: 3, Name: "expert"},
		}}},
		&stubWorldsendRecordRepository{},
		&stubSongMasterProvider{masters: &masterdata.SongMasters{DifficultyNamesByID: map[int]string{3: "EXPERT", 4: "MASTER"}, Difficulties: map[string]master.ChartDifficulty{"EXPERT": {ID: 3, Name: "EXPERT", SortOrder: 2}, "MASTER": {ID: 4, Name: "MASTER", SortOrder: 3}}}},
		[]*entity.Song{playedSong, unplayedSong},
		[]*entity.WorldsendSongWithChart{{Song: weSong, Chart: weChart}},
	)

	result, err := service.GetUserProfileRecordView(context.Background(), "tester", nil)
	require.NoError(t, err)

	require.NotNil(t, result)
	require.NotNil(t, result.Records)
	require.Len(t, result.Records.All, 2)
	assert.True(t, result.Records.All[0].IsPlayed, "expected first record is played")
	assert.False(t, result.Records.All[1].IsPlayed, "expected second record is unplayed")
	assert.Nil(t, result.Records.All[1].UpdatedAt, "expected unplayed updated_at nil")
	assert.Nil(t, result.Records.All[1].ClearLamp, "expected unplayed clear_lamp nil")
	assert.Equal(t, "EXPERT", result.Records.All[0].Difficulty)
	assert.Equal(t, "MASTER", result.Records.All[1].Difficulty)

	require.Len(t, result.Records.Worldsend, 1)
	assert.False(t, result.Records.Worldsend[0].IsPlayed, "expected worldsend completion record is unplayed")
}

func TestUserUsecase_GetUserProfileRecordView_PlayerNotLinkedReturnsNilPlayerAndRecords(t *testing.T) {
	user := &entity.User{ID: 1}
	service := newUserUsecaseForTest(nil, &stubUserRepository{user: user}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	result, err := service.GetUserProfileRecordView(context.Background(), "no-player", nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Nil(t, result.Player)
	assert.Nil(t, result.Records)
	assert.Nil(t, result.UpdatedAt)
}

func TestUserUsecase_GetUserProfileRecordView_RecordsUpdatedAtFallsBackToPlayerUpdatedAt(t *testing.T) {
	now := time.Now()

	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 1, UpdatedAt: now}

	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{}},
		&stubWorldsendRecordRepository{},
		nil,
		nil,
		nil,
		nil,
	)

	result, err := service.GetUserProfileRecordView(context.Background(), "tester", nil)
	require.NoError(t, err)

	assert.True(t, result.Records.UpdatedAt.Equal(now))
}

func TestUserUsecase_GetUserProfileWithRecords_RecordsUpdatedAtUsesWorldsendLatest(t *testing.T) {
	playerUpdatedAt := time.Now().Add(-2 * time.Hour)
	worldsendUpdatedAt := playerUpdatedAt.Add(time.Hour)
	scorePlayed, err := score.NewScore(1000000)
	require.NoError(t, err)

	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 1, UpdatedAt: playerUpdatedAt}
	worldsendRecord := &entity.PlayerWorldsendRecord{
		PlayerID:         1,
		WorldsendChartID: 3001,
		Score:            scorePlayed,
		UpdatedAt:        worldsendUpdatedAt,
		Song:             &entity.Song{ID: 30, DisplayID: "we30", Title: "WE Song", Artist: "WE Artist"},
		WorldsendChart:   &entity.WorldsendChart{ID: 3001, SongID: 30},
	}

	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{}},
		&stubWorldsendRecordRepository{records: []*entity.PlayerWorldsendRecord{worldsendRecord}},
		nil,
		nil,
		nil,
		nil,
	)

	result, err := service.GetUserProfileWithRecords(context.Background(), "tester", nil)
	require.NoError(t, err)
	assert.True(t, result.Records.UpdatedAt.Equal(worldsendUpdatedAt))
}

func TestUserUsecase_GetUserProfileRecordView_RecordsUpdatedAtUsesWorldsendLatest(t *testing.T) {
	playerUpdatedAt := time.Now().Add(-2 * time.Hour)
	worldsendUpdatedAt := playerUpdatedAt.Add(time.Hour)
	scorePlayed, err := score.NewScore(1000000)
	require.NoError(t, err)

	user := &entity.User{ID: 1, PlayerID: new(1)}
	player := &entity.Player{ID: 1, Name: playernametest.New(t, "テストプレイヤー"), Level: 1, UpdatedAt: playerUpdatedAt}
	worldsendRecord := &entity.PlayerWorldsendRecord{
		PlayerID:         1,
		WorldsendChartID: 3001,
		Score:            scorePlayed,
		UpdatedAt:        worldsendUpdatedAt,
		Song:             &entity.Song{ID: 30, DisplayID: "we30", Title: "WE Song", Artist: "WE Artist"},
		WorldsendChart:   &entity.WorldsendChart{ID: 3001, SongID: 30},
	}

	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{playerWithHonors: &repository.PlayerWithHonors{Player: player, Honors: []*entity.PlayerHonor{}}},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{}},
		&stubWorldsendRecordRepository{records: []*entity.PlayerWorldsendRecord{worldsendRecord}},
		nil,
		nil,
		nil,
		nil,
	)

	result, err := service.GetUserProfileRecordView(context.Background(), "tester", nil)
	require.NoError(t, err)
	assert.True(t, result.Records.UpdatedAt.Equal(worldsendUpdatedAt))
}

func TestUserUsecase_GetAllUsersForAdmin(t *testing.T) {
	un1, _ := username.NewUserName("user1")
	pn1, _ := playername.NewPlayerName("プレイヤー１")
	uid1 := "firebase-uid-1"
	officialRating1 := 15.0
	calculatedRating1 := 14.9876
	op1 := 10.0
	createdAt1 := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	updatedAt1 := createdAt1.Add(2 * time.Hour)

	un2, _ := username.NewUserName("user2")
	createdAt2 := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	updatedAt2 := createdAt2.Add(3 * time.Hour)

	usersWithPlayer := []entity.UserWithPlayer{
		{
			User: entity.User{
				ID:            1,
				Username:      un1,
				FirebaseUID:   &uid1,
				AccountTypeID: info.AccountTypeAdmin,
				CreatedAt:     createdAt1,
				UpdatedAt:     updatedAt1,
				PlayerID:      new(1),
				IsSuspicious:  true,
			},
			Player: &entity.Player{
				ID:               1,
				Name:             pn1,
				OfficialRating:   officialRating1,
				CalculatedRating: &calculatedRating1,
				OverpowerValue:   &op1,
			},
		},
		{
			User: entity.User{
				ID:            2,
				Username:      un2,
				AccountTypeID: info.AccountTypePlayer,
				CreatedAt:     createdAt2,
				UpdatedAt:     updatedAt2,
				PlayerID:      nil,
				IsSuspicious:  false,
			},
			Player: nil,
		},
	}

	repo := &stubUserRepository{
		usersWithPlayer: usersWithPlayer,
	}
	service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, &stubSongMasterProvider{}, nil)

	list, err := service.GetAllUsersForAdmin(context.Background(), 1, 10, repository.AdminUserFilter{})
	require.NoError(t, err)

	require.Len(t, list, 2)

	assert.Equal(t, "user1", list[0].UserName)
	assert.Equal(t, "ADMIN", list[0].AccountType)
	assert.True(t, list[0].CreatedAt.Equal(createdAt1))
	assert.True(t, list[0].UpdatedAt.Equal(updatedAt1))
	assert.True(t, list[0].IsSuspicious)
	require.NotNil(t, list[0].PlayerName)
	assert.Equal(t, "プレイヤー１", *list[0].PlayerName)
	require.NotNil(t, list[0].Rating)
	assert.Equal(t, calculatedRating1, *list[0].Rating)
	require.NotNil(t, list[0].OverPowerValue)
	assert.Equal(t, 10.0, *list[0].OverPowerValue)

	assert.Equal(t, "user2", list[1].UserName)
	assert.Equal(t, "PLAYER", list[1].AccountType)
	assert.True(t, list[1].CreatedAt.Equal(createdAt2))
	assert.True(t, list[1].UpdatedAt.Equal(updatedAt2))
	assert.False(t, list[1].IsSuspicious)
	assert.Nil(t, list[1].PlayerName)
}

func TestUserUsecase_GetAllUsersForAdmin_pageから負のOFFSETを作らない(t *testing.T) {
	limit := info.DefaultUserListLimit
	// (page-1)*limit が MaxInt を超えない最大の page。次の値は乗算がオーバーフローする。
	maxPage := math.MaxInt/limit + 1

	tests := []struct {
		name       string
		page       int
		wantErr    bool
		wantOffset int
	}{
		{
			name:       "page=1はoffset 0",
			page:       1,
			wantOffset: 0,
		},
		{
			name:       "通常のページは(page-1)*limit",
			page:       2,
			wantOffset: limit,
		},
		{
			name:       "オーバーフローしない最大ページ",
			page:       maxPage,
			wantOffset: (maxPage - 1) * limit,
		},
		{
			name:    "最大ページの次は入力エラー",
			page:    maxPage + 1,
			wantErr: true,
		},
		{
			name:    "intの最大値は入力エラー",
			page:    9223372036854775807,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubUserRepository{}
			service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

			// When
			_, err := service.GetAllUsersForAdmin(context.Background(), tt.page, limit, repository.AdminUserFilter{})

			// Then
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidUserListPage)
				assert.Zero(t, repo.adminListCalls)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, repo.adminListCalls)
			assert.Equal(t, limit, repo.adminListLimit)
			assert.Equal(t, tt.wantOffset, repo.adminListOffset)
			assert.GreaterOrEqual(t, repo.adminListOffset, 0)
		})
	}
}

func TestUserUsecase_GetUserSongRecord_指定難易度を未プレイ補完して返す(t *testing.T) {
	// Given
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	playerID := 10
	user := &entity.User{ID: 1, Username: userName, PlayerID: &playerID}
	song := &entity.Song{
		ID:        20,
		DisplayID: "SONG001",
		Title:     "テスト曲",
		Charts: []*entity.Chart{
			{ID: 101, SongID: 20, DifficultyID: 1},
			{ID: 104, SongID: 20, DifficultyID: 4},
		},
	}
	masters := &masterdata.SongMasters{
		DifficultyNamesByID: map[int]string{1: "BASIC", 4: "MASTER"},
		Difficulties: map[string]master.ChartDifficulty{
			"BASIC":  {ID: 1, Name: "BASIC", SortOrder: 1},
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		nil,
		&stubSongRepository{song: song},
		nil,
		&stubSongMasterProvider{masters: masters},
		nil,
	)

	// When
	result, err := service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "MASTER")

	// Then
	require.NoError(t, err)
	require.Len(t, result.Standard, 1)
	assert.Equal(t, "MASTER", result.Standard[0].Difficulty)
	assert.False(t, result.Standard[0].IsPlayed)
	assert.Nil(t, result.Meta.UpdatedAt)
}

func TestUserUsecase_GetUserSongRecord_曲に存在しない難易度はエラー(t *testing.T) {
	// Given
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	song := &entity.Song{
		ID:        20,
		DisplayID: "SONG001",
		Charts:    []*entity.Chart{{ID: 101, SongID: 20, DifficultyID: 1}},
	}
	masters := &masterdata.SongMasters{
		DifficultyNamesByID: map[int]string{1: "BASIC", 4: "MASTER"},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		nil,
		&stubSongRepository{song: song},
		nil,
		&stubSongMasterProvider{masters: masters},
		nil,
	)

	// When
	_, err = service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "MASTER")

	// Then
	assert.ErrorIs(t, err, ErrInvalidDifficulty)
}

func TestUserUsecase_GetUserWorldsendSongRecord_未プレイ補完を返す(t *testing.T) {
	// Given
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	playerID := 10
	songChart := &entity.WorldsendSongWithChart{
		Song: &entity.Song{
			ID:          20,
			DisplayID:   "WE001",
			Title:       "WE曲",
			Charts:      []*entity.Chart{},
			IsWorldsend: true,
		},
		Chart: &entity.WorldsendChart{ID: 201, SongID: 20},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName, PlayerID: &playerID}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		&stubWorldsendRecordRepository{},
		nil,
		&stubWorldsendChartRepository{record: songChart},
		nil,
		nil,
	)

	// When
	result, err := service.GetUserWorldsendSongRecord(context.Background(), "testuser", nil, "WE001")

	// Then
	require.NoError(t, err)
	require.NotNil(t, result.Worldsend)
	assert.Equal(t, "WE001", result.Worldsend.ID)
	assert.False(t, result.Worldsend.IsPlayed)
	assert.Nil(t, result.Meta.UpdatedAt)
}

func TestUserUsecase_GetUserSongRecord_対象外の楽曲は見つからないとして返す(t *testing.T) {
	// Given: 通常譜面用の取得で除外すべき楽曲だけを用意する
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	tests := []struct {
		name string
		// Given: 1件だけ当てはめる除外条件
		song    *entity.Song
		songErr error
	}{
		{
			name: "削除済みの楽曲",
			song: &entity.Song{ID: 20, DisplayID: "SONG001", Charts: []*entity.Chart{}, IsDeleted: true},
		},
		{
			name: "WORLD'S ENDの楽曲",
			song: &entity.Song{ID: 20, DisplayID: "WE001", Charts: []*entity.Chart{}, IsWorldsend: true},
		},
		{
			name: "楽曲なし",
			song: nil,
		},
		{
			name:    "リポジトリ未検出",
			songErr: repository.ErrSongNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			service := newUserUsecaseForTest(
				nil,
				&stubUserRepository{user: &entity.User{ID: 1, Username: userName}},
				&stubPlayerRepository{},
				&stubPlayerRecordRepository{},
				nil,
				&stubSongRepository{song: tt.song, err: tt.songErr},
				nil,
				nil,
				nil,
			)

			// When
			result, err := service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "MASTER")

			// Then: 楽曲が無いものとして拒否する
			assert.Nil(t, result)
			assert.ErrorIs(t, err, repository.ErrSongNotFound)
		})
	}
}

func TestUserUsecase_GetUserWorldsendSongRecord_対象外の楽曲は見つからないとして返す(t *testing.T) {
	// Given: WORLD'S END用の取得で除外すべき楽曲だけを用意する
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	tests := []struct {
		name string
		// Given: 1件だけ当てはめる除外条件
		record    *entity.WorldsendSongWithChart
		recordErr error
	}{
		{
			name: "削除済みの楽曲",
			record: &entity.WorldsendSongWithChart{
				Song:  &entity.Song{ID: 20, DisplayID: "WE001", Charts: []*entity.Chart{}, IsDeleted: true, IsWorldsend: true},
				Chart: &entity.WorldsendChart{ID: 201, SongID: 20},
			},
		},
		{
			name: "通常の楽曲",
			record: &entity.WorldsendSongWithChart{
				Song:  &entity.Song{ID: 20, DisplayID: "SONG001", Charts: []*entity.Chart{}, IsWorldsend: false},
				Chart: &entity.WorldsendChart{ID: 201, SongID: 20},
			},
		},
		{
			name:   "楽曲なし",
			record: nil,
		},
		{
			name:   "楽曲本体なし",
			record: &entity.WorldsendSongWithChart{Song: nil, Chart: &entity.WorldsendChart{ID: 201, SongID: 20}},
		},
		{
			name: "譜面なし",
			record: &entity.WorldsendSongWithChart{
				Song:  &entity.Song{ID: 20, DisplayID: "WE001", Charts: []*entity.Chart{}, IsWorldsend: true},
				Chart: nil,
			},
		},
		{
			name:      "リポジトリ未検出",
			recordErr: repository.ErrSongNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			service := newUserUsecaseForTest(
				nil,
				&stubUserRepository{user: &entity.User{ID: 1, Username: userName}},
				&stubPlayerRepository{},
				&stubPlayerRecordRepository{},
				&stubWorldsendRecordRepository{},
				nil,
				&stubWorldsendChartRepository{record: tt.record, err: tt.recordErr},
				nil,
				nil,
			)

			// When
			result, err := service.GetUserWorldsendSongRecord(context.Background(), "testuser", nil, "WE001")

			// Then: 楽曲が無いものとして拒否する
			assert.Nil(t, result)
			assert.ErrorIs(t, err, repository.ErrSongNotFound)
		})
	}
}

func TestUserUsecase_GetUserSongRecord_小文字難易度を受理する(t *testing.T) {
	// Given: docs/API.mdではdifficultyの大文字小文字を区別しないと定めている
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	playerID := 10
	song := &entity.Song{
		ID:        20,
		DisplayID: "SONG001",
		Title:     "テスト曲",
		Charts: []*entity.Chart{
			{ID: 101, SongID: 20, DifficultyID: 1},
			{ID: 104, SongID: 20, DifficultyID: 4},
		},
	}
	masters := &masterdata.SongMasters{
		DifficultyNamesByID: map[int]string{1: "BASIC", 4: "MASTER"},
		Difficulties: map[string]master.ChartDifficulty{
			"BASIC":  {ID: 1, Name: "BASIC", SortOrder: 1},
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName, PlayerID: &playerID}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		nil,
		&stubSongRepository{song: song},
		nil,
		&stubSongMasterProvider{masters: masters},
		nil,
	)

	// When
	result, err := service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "master")

	// Then: 大文字と同じくMASTERの補完を1件返す
	require.NoError(t, err)
	require.Len(t, result.Standard, 1)
	assert.Equal(t, "MASTER", result.Standard[0].Difficulty)
	assert.False(t, result.Standard[0].IsPlayed)
	assert.Nil(t, result.Standard[0].UpdatedAt)
	assert.Nil(t, result.Meta.UpdatedAt)
}

func TestUserUsecase_GetUserSongRecord_難易度未指定で全難易度を返す(t *testing.T) {
	// Given: BASICはプレイ済み、MASTERは未プレイの楽曲
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	playerID := 10
	playedAt := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	playedScore, err := score.NewScore(1009500)
	require.NoError(t, err)
	song := &entity.Song{
		ID:        20,
		DisplayID: "SONG001",
		Title:     "テスト曲",
		Charts: []*entity.Chart{
			{ID: 101, SongID: 20, DifficultyID: 1},
			{ID: 104, SongID: 20, DifficultyID: 4},
		},
	}
	masters := &masterdata.SongMasters{
		DifficultyNamesByID: map[int]string{1: "BASIC", 4: "MASTER"},
		Difficulties: map[string]master.ChartDifficulty{
			"BASIC":  {ID: 1, Name: "BASIC", SortOrder: 1},
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName, PlayerID: &playerID}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{{
			PlayerID:        playerID,
			ChartID:         101,
			Score:           playedScore,
			UpdatedAt:       playedAt,
			Chart:           song.Charts[0],
			Song:            song,
			ChartDifficulty: &master.ChartDifficulty{ID: 1, Name: "BASIC", SortOrder: 1},
		}}},
		nil,
		&stubSongRepository{song: song},
		nil,
		&stubSongMasterProvider{masters: masters},
		nil,
	)

	// When
	result, err := service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "")

	// Then: 難易度の並びどおり2件を返し、プレイ済みと補完を見分ける
	require.NoError(t, err)
	require.Len(t, result.Standard, 2)
	assert.Equal(t, "BASIC", result.Standard[0].Difficulty)
	assert.Equal(t, "MASTER", result.Standard[1].Difficulty)
	assert.True(t, result.Standard[0].IsPlayed)
	assert.False(t, result.Standard[1].IsPlayed)
	require.NotNil(t, result.Standard[0].UpdatedAt)
	assert.True(t, result.Standard[0].UpdatedAt.Equal(playedAt))
	assert.Nil(t, result.Standard[1].UpdatedAt)
	require.NotNil(t, result.UpdatedAt)
	assert.True(t, result.UpdatedAt.Equal(playedAt))
	require.NotNil(t, result.Meta.UpdatedAt)
	assert.True(t, result.Meta.UpdatedAt.Equal(playedAt))
}

func TestUserUsecase_GetUserSongRecord_プレイヤー未連携は空を返す(t *testing.T) {
	// Given: プレイヤーと連携していないユーザー
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	song := &entity.Song{
		ID:        20,
		DisplayID: "SONG001",
		Title:     "テスト曲",
		Charts:    []*entity.Chart{{ID: 101, SongID: 20, DifficultyID: 1}},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		nil,
		&stubSongRepository{song: song},
		nil,
		nil,
		nil,
	)

	// When
	result, err := service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "")

	// Then: レコードは空で更新日時はなし
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Empty(t, result.Standard)
	assert.Nil(t, result.UpdatedAt)
	require.NotNil(t, result.Meta)
	assert.Nil(t, result.Meta.UpdatedAt)
}

func TestUserUsecase_GetUserSongRecord_プレイ済みレコードの更新日時を返す(t *testing.T) {
	// Given: MASTERをプレイ済みの楽曲
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	playerID := 10
	playedAt := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	playedScore, err := score.NewScore(1009500)
	require.NoError(t, err)
	song := &entity.Song{
		ID:        20,
		DisplayID: "SONG001",
		Title:     "テスト曲",
		Charts: []*entity.Chart{
			{ID: 101, SongID: 20, DifficultyID: 1},
			{ID: 104, SongID: 20, DifficultyID: 4},
		},
	}
	masters := &masterdata.SongMasters{
		DifficultyNamesByID: map[int]string{1: "BASIC", 4: "MASTER"},
		Difficulties: map[string]master.ChartDifficulty{
			"BASIC":  {ID: 1, Name: "BASIC", SortOrder: 1},
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName, PlayerID: &playerID}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{records: []*entity.PlayerRecord{{
			PlayerID:        playerID,
			ChartID:         104,
			Score:           playedScore,
			UpdatedAt:       playedAt,
			Chart:           song.Charts[1],
			Song:            song,
			ChartDifficulty: &master.ChartDifficulty{ID: 4, Name: "MASTER", SortOrder: 4},
		}}},
		nil,
		&stubSongRepository{song: song},
		nil,
		&stubSongMasterProvider{masters: masters},
		nil,
	)

	// When
	result, err := service.GetUserSongRecord(context.Background(), "testuser", nil, "SONG001", "MASTER")

	// Then: プレイ済みの更新日時が応答に入る
	require.NoError(t, err)
	require.Len(t, result.Standard, 1)
	assert.Equal(t, "MASTER", result.Standard[0].Difficulty)
	assert.True(t, result.Standard[0].IsPlayed)
	require.NotNil(t, result.Standard[0].UpdatedAt)
	assert.True(t, result.Standard[0].UpdatedAt.Equal(playedAt))
	require.NotNil(t, result.UpdatedAt)
	assert.True(t, result.UpdatedAt.Equal(playedAt))
	require.NotNil(t, result.Meta.UpdatedAt)
	assert.True(t, result.Meta.UpdatedAt.Equal(playedAt))
}

func TestUserUsecase_GetUserWorldsendSongRecord_プレイヤー未連携はnullを返す(t *testing.T) {
	// Given: プレイヤーと連携していないユーザー
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	songChart := &entity.WorldsendSongWithChart{
		Song: &entity.Song{
			ID:          20,
			DisplayID:   "WE001",
			Title:       "WE曲",
			Charts:      []*entity.Chart{},
			IsWorldsend: true,
		},
		Chart: &entity.WorldsendChart{ID: 201, SongID: 20},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		&stubWorldsendRecordRepository{},
		nil,
		&stubWorldsendChartRepository{record: songChart},
		nil,
		nil,
	)

	// When
	result, err := service.GetUserWorldsendSongRecord(context.Background(), "testuser", nil, "WE001")

	// Then: docsの未連携時の例どおりworldsendはnullで更新日時はなし
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Nil(t, result.Worldsend)
	assert.Nil(t, result.UpdatedAt)
	require.NotNil(t, result.Meta)
	assert.Nil(t, result.Meta.UpdatedAt)
}

func TestUserUsecase_GetUserWorldsendSongRecord_プレイ済みレコードの更新日時を返す(t *testing.T) {
	// Given: プレイ済みのWORLD'S END楽曲
	userName, err := username.NewUserName("testuser")
	require.NoError(t, err)
	playerID := 10
	playedAt := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	playedScore, err := score.NewScore(1009500)
	require.NoError(t, err)
	songChart := &entity.WorldsendSongWithChart{
		Song: &entity.Song{
			ID:          20,
			DisplayID:   "WE001",
			Title:       "WE曲",
			Charts:      []*entity.Chart{},
			IsWorldsend: true,
		},
		Chart: &entity.WorldsendChart{ID: 201, SongID: 20},
	}
	service := newUserUsecaseForTest(
		nil,
		&stubUserRepository{user: &entity.User{ID: 1, Username: userName, PlayerID: &playerID}},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		&stubWorldsendRecordRepository{records: []*entity.PlayerWorldsendRecord{{
			PlayerID:         playerID,
			WorldsendChartID: 201,
			Score:            playedScore,
			UpdatedAt:        playedAt,
			Song:             songChart.Song,
			WorldsendChart:   songChart.Chart,
		}}},
		nil,
		&stubWorldsendChartRepository{record: songChart},
		nil,
		nil,
	)

	// When
	result, err := service.GetUserWorldsendSongRecord(context.Background(), "testuser", nil, "WE001")

	// Then: プレイ済みの更新日時が応答に入る
	require.NoError(t, err)
	require.NotNil(t, result.Worldsend)
	assert.Equal(t, "WE001", result.Worldsend.ID)
	assert.True(t, result.Worldsend.IsPlayed)
	require.NotNil(t, result.Worldsend.UpdatedAt)
	assert.True(t, result.Worldsend.UpdatedAt.Equal(playedAt))
	require.NotNil(t, result.UpdatedAt)
	assert.True(t, result.UpdatedAt.Equal(playedAt))
	require.NotNil(t, result.Meta.UpdatedAt)
	assert.True(t, result.Meta.UpdatedAt.Equal(playedAt))
}

func TestUserUsecase_DeleteUser_Success(t *testing.T) {
	un, _ := username.NewUserName("testuser")
	user := &entity.User{
		ID:       1,
		Username: un,
	}
	adminRequester := &entity.User{ID: 99, AccountTypeID: 3}
	repo := &stubUserRepository{user: user, usersByID: map[int]*entity.User{1: user, 99: adminRequester}}
	service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	err := service.DeleteUser(context.Background(), adminRequester, "testuser")
	require.NoError(t, err)
	assert.Equal(t, 1, repo.deletedUserID)
}

func TestUserUsecase_DeleteUser_DeletesGoalsBeforeUserInTransaction(t *testing.T) {
	// Given
	un, err := username.NewUserName("testuser")
	require.NoError(t, err)
	user := &entity.User{ID: 1, Username: un}
	adminRequester := &entity.User{ID: 99, AccountTypeID: info.AccountTypeAdmin}
	exec := &MockExecutor{}
	tm := &userDeletionTransactionManagerStub{exec: exec}
	callOrder := make([]string, 0, 2)
	goalRepo := &stubGoalRepo{deleteByUserID: func(_ context.Context, actualExec repository.Executor, userID int) error {
		assert.Same(t, exec, actualExec)
		assert.Equal(t, 1, userID)
		callOrder = append(callOrder, "goals")
		return nil
	}}
	userRepo := &stubUserRepository{user: user, usersByID: map[int]*entity.User{1: user, 99: adminRequester}, deleteByID: func(_ context.Context, actualExec repository.Executor, userID int) error {
		assert.Same(t, exec, actualExec)
		assert.Equal(t, 1, userID)
		callOrder = append(callOrder, "user")
		return nil
	}}
	service := NewUserUsecase(nil, userRepo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, tm, goalRepo, nil)

	// When
	err = service.DeleteUser(context.Background(), adminRequester, "testuser")

	// Then
	require.NoError(t, err)
	assert.True(t, tm.transactional)
	assert.Equal(t, []string{"goals", "user"}, callOrder)
}

func TestUserUsecase_DeleteUser_Firebase削除連携(t *testing.T) {
	// newServiceWithDeleter は Firebase 削除役を差し替えた管理者削除のユースケースを作ります。
	newServiceWithDeleter := func(userRepo *stubUserRepository, deleter FirebaseUserDeleter, goalRepo repository.GoalRepository) UserUsecase {
		return NewUserUsecase(
			nil, userRepo, &stubPlayerRepository{}, &stubPlayerRecordRepository{},
			nil, nil, nil, nil, nil, deleter, nil, nil, nil, nil,
			&userDeletionTransactionManagerStub{exec: &MockExecutor{}}, goalRepo, nil,
		)
	}
	// newTarget は指定した Firebase UID を持つ削除対象ユーザーを作ります。
	newTarget := func(t *testing.T, firebaseUID *string) *entity.User {
		t.Helper()
		un, err := username.NewUserName("testuser")
		require.NoError(t, err)
		return &entity.User{ID: 1, Username: un, FirebaseUID: firebaseUID}
	}
	newAdminRequester := func() *entity.User {
		return &entity.User{ID: 99, AccountTypeID: info.AccountTypeAdmin}
	}

	t.Run("UID連携済みならアプリ削除の成功後にそのUIDで1回だけ削除する", func(t *testing.T) {
		// Given
		firebaseUID := "firebase-uid-123"
		target := newTarget(t, &firebaseUID)
		adminRequester := newAdminRequester()
		deleter := &recordingFirebaseUserDeleter{}
		userRepo := &stubUserRepository{user: target, usersByID: map[int]*entity.User{1: target, 99: adminRequester}}
		var deletedUserID int
		userRepo.deleteByID = func(_ context.Context, _ repository.Executor, id int) error {
			// Firebase 削除はアプリ削除より前に呼ばれない
			assert.Empty(t, deleter.deletedUIDs)
			assert.Equal(t, 1, id)
			deletedUserID = id
			return nil
		}
		service := newServiceWithDeleter(userRepo, deleter, &stubGoalRepo{})

		// When
		err := service.DeleteUser(context.Background(), adminRequester, "testuser")

		// Then: 連携UIDでちょうど1回呼ばれる
		require.NoError(t, err)
		assert.Equal(t, 1, deletedUserID)
		assert.Equal(t, []string{firebaseUID}, deleter.deletedUIDs)
	})

	t.Run("アプリ削除後にリクエストがキャンセルされてもFirebaseユーザーを削除する", func(t *testing.T) {
		// Given
		firebaseUID := "firebase-uid-123"
		target := newTarget(t, &firebaseUID)
		adminRequester := newAdminRequester()
		deleter := &recordingFirebaseUserDeleter{}
		userRepo := &stubUserRepository{user: target, usersByID: map[int]*entity.User{1: target, 99: adminRequester}}
		service := newServiceWithDeleter(userRepo, deleter, &stubGoalRepo{})

		// When
		err := service.DeleteUser(canceledContext(), adminRequester, "testuser")

		// Then
		require.NoError(t, err)
		assert.Equal(t, []string{firebaseUID}, deleter.deletedUIDs)
		assert.Equal(t, []error{nil}, deleter.ctxErrs)
	})

	t.Run("UID未連携ならFirebase削除を呼ばずに成功する", func(t *testing.T) {
		// Given: Firebase UIDが無いユーザーの管理者削除はアプリ削除だけで成功する
		target := newTarget(t, nil)
		adminRequester := newAdminRequester()
		deleter := &recordingFirebaseUserDeleter{}
		userRepo := &stubUserRepository{user: target, usersByID: map[int]*entity.User{1: target, 99: adminRequester}}
		service := newServiceWithDeleter(userRepo, deleter, &stubGoalRepo{})

		// When
		err := service.DeleteUser(context.Background(), adminRequester, "testuser")

		// Then
		require.NoError(t, err)
		assert.Equal(t, 1, userRepo.deletedUserID)
		assert.Empty(t, deleter.deletedUIDs)
	})

	t.Run("Firebase側の削除に失敗しても管理者削除は成功として扱う", func(t *testing.T) {
		// Given: 仕様どおり失敗は記録して成功を維持する
		firebaseUID := "firebase-uid-123"
		target := newTarget(t, &firebaseUID)
		adminRequester := newAdminRequester()
		deleter := &recordingFirebaseUserDeleter{err: errors.New("firebase unavailable")}
		userRepo := &stubUserRepository{user: target, usersByID: map[int]*entity.User{1: target, 99: adminRequester}}
		service := newServiceWithDeleter(userRepo, deleter, &stubGoalRepo{})
		logBuffer := captureDefaultSlog(t)

		// When
		err := service.DeleteUser(context.Background(), adminRequester, "testuser")

		// Then: 削除自体は成功し失敗だけが記録される
		require.NoError(t, err)
		assert.Equal(t, 1, userRepo.deletedUserID)
		assert.Equal(t, []string{firebaseUID}, deleter.deletedUIDs)
		assert.Contains(t, logBuffer.String(), "failed to delete firebase user after account deletion")
	})

	t.Run("アプリ削除に失敗したらFirebase削除を呼ばない", func(t *testing.T) {
		// Given: アプリ側の削除が先に失敗する
		firebaseUID := "firebase-uid-123"
		target := newTarget(t, &firebaseUID)
		adminRequester := newAdminRequester()
		deleter := &recordingFirebaseUserDeleter{}
		deleteErr := errors.New("ユーザー削除失敗")
		userRepo := &stubUserRepository{
			user:      target,
			usersByID: map[int]*entity.User{1: target, 99: adminRequester},
			deleteByID: func(context.Context, repository.Executor, int) error {
				return deleteErr
			},
		}
		service := newServiceWithDeleter(userRepo, deleter, &stubGoalRepo{})

		// When
		err := service.DeleteUser(context.Background(), adminRequester, "testuser")

		// Then: アプリ削除の失敗が返り Firebase 削除は試行しない
		require.ErrorIs(t, err, deleteErr)
		assert.Empty(t, deleter.deletedUIDs)
	})
}

func TestUserUsecase_DeleteUser_UserNotFound(t *testing.T) {
	adminRequester := &entity.User{ID: 99, AccountTypeID: 3}
	repo := &stubUserRepository{err: repository.ErrUserNotFound}
	service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	err := service.DeleteUser(context.Background(), adminRequester, "missing")
	require.ErrorIs(t, err, ErrUserNotFound)
}

func TestUserUsecase_DeleteUser_AdminRequired(t *testing.T) {
	normalUser := &entity.User{ID: 1, AccountTypeID: 1}
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	err := service.DeleteUser(context.Background(), normalUser, "testuser")
	require.ErrorIs(t, err, ErrAdminRequired)
}

func TestUserUsecase_DeleteUser_UnknownRoleRejected(t *testing.T) {
	unknownRoleUser := &entity.User{ID: 1, AccountTypeID: 5}
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	err := service.DeleteUser(context.Background(), unknownRoleUser, "testuser")
	require.ErrorIs(t, err, ErrAdminRequired)
}

func TestUserUsecase_DeleteUser_NilRequester(t *testing.T) {
	service := newUserUsecaseForTest(nil, &stubUserRepository{}, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	err := service.DeleteUser(context.Background(), nil, "testuser")
	require.ErrorIs(t, err, ErrAdminRequired)
}

func TestUserUsecase_DeleteUser_自分自身は削除できない(t *testing.T) {
	// Given
	un, err := username.NewUserName("adminuser")
	require.NoError(t, err)
	admin := &entity.User{ID: 1, Username: un, AccountTypeID: info.AccountTypeAdmin}
	repo := &stubUserRepository{user: admin, usersByID: map[int]*entity.User{1: admin}}
	service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	// When
	err = service.DeleteUser(context.Background(), &entity.User{ID: 1, AccountTypeID: info.AccountTypeAdmin}, "adminuser")

	// Then
	require.ErrorIs(t, err, ErrCannotDeleteSelf)
	assert.Zero(t, repo.deletedUserID)
}

func TestUserUsecase_DeleteUser_ロック後のユーザー状態で判定する(t *testing.T) {
	un, err := username.NewUserName("testuser")
	require.NoError(t, err)

	tests := []struct {
		name string
		// Given: トランザクション内で再取得したユーザーの状態
		usersByID map[int]*entity.User
		// Then
		wantErr error
	}{
		{
			name: "認可確認後に別のADMINから降格されていれば削除しない",
			usersByID: map[int]*entity.User{
				1:  {ID: 1, Username: un, AccountTypeID: info.AccountTypeAdmin},
				99: {ID: 99, AccountTypeID: info.AccountTypePlayer},
			},
			wantErr: ErrAdminRequired,
		},
		{
			name: "認可確認後にリクエスト元が削除されていれば削除しない",
			usersByID: map[int]*entity.User{
				1: {ID: 1, Username: un, AccountTypeID: info.AccountTypeAdmin},
			},
			wantErr: ErrAdminRequired,
		},
		{
			name: "認可確認後に対象が削除されていればユーザー未存在として扱う",
			usersByID: map[int]*entity.User{
				99: {ID: 99, AccountTypeID: info.AccountTypeAdmin},
			},
			wantErr: ErrUserNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			goalDeleted := false
			goalRepo := &stubGoalRepo{deleteByUserID: func(context.Context, repository.Executor, int) error {
				goalDeleted = true
				return nil
			}}
			repo := &stubUserRepository{user: &entity.User{ID: 1, Username: un}, usersByID: tt.usersByID}
			service := NewUserUsecase(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, &userDeletionTransactionManagerStub{exec: &MockExecutor{}}, goalRepo, nil)

			// When
			err := service.DeleteUser(context.Background(), &entity.User{ID: 99, AccountTypeID: info.AccountTypeAdmin}, "testuser")

			// Then
			require.ErrorIs(t, err, tt.wantErr)
			assert.False(t, goalDeleted)
			assert.Zero(t, repo.deletedUserID)
		})
	}
}

func TestUserUsecase_DeleteUser_ユーザー行をIDの昇順でロックする(t *testing.T) {
	tests := []struct {
		name string
		// Given
		requesterID int
		targetID    int
		// Then
		expectedLockedIDs []int
	}{
		{
			name:              "リクエスト元のIDが大きい場合は対象から先にロックする",
			requesterID:       99,
			targetID:          1,
			expectedLockedIDs: []int{1, 99},
		},
		{
			name:              "リクエスト元のIDが小さい場合はリクエスト元から先にロックする",
			requesterID:       1,
			targetID:          99,
			expectedLockedIDs: []int{1, 99},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			un, err := username.NewUserName("testuser")
			require.NoError(t, err)
			target := &entity.User{ID: tt.targetID, Username: un}
			requester := &entity.User{ID: tt.requesterID, AccountTypeID: info.AccountTypeAdmin}
			repo := &stubUserRepository{user: target, usersByID: map[int]*entity.User{tt.targetID: target, tt.requesterID: requester}}
			service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

			// When
			err = service.DeleteUser(context.Background(), requester, "testuser")

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expectedLockedIDs, repo.lockedIDs)
			assert.Equal(t, tt.targetID, repo.deletedUserID)
		})
	}
}

func TestUserUsecase_DeleteUser_成功ログに実行者と対象を記録する(t *testing.T) {
	// Given
	var buffer bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(original) })

	un, err := username.NewUserName("testuser")
	require.NoError(t, err)
	target := &entity.User{ID: 1, Username: un}
	requester := &entity.User{ID: 99, AccountTypeID: info.AccountTypeAdmin}
	repo := &stubUserRepository{user: target, usersByID: map[int]*entity.User{1: target, 99: requester}}
	service := newUserUsecaseForTest(nil, repo, &stubPlayerRepository{}, &stubPlayerRecordRepository{}, nil, nil, nil, nil, nil)

	// When
	err = service.DeleteUser(context.Background(), requester, "testuser")

	// Then
	require.NoError(t, err)
	logLine := buffer.String()
	assert.Contains(t, logLine, `msg="user deleted by admin"`)
	assert.Contains(t, logLine, "requester_user_id=99")
	assert.Contains(t, logLine, "target_user_id=1")
	assert.Contains(t, logLine, "target_username=testuser")
}

func (s *stubSongMasterProvider) GetClassEmblemNameByID(id int) string { return s.emblemNames[id] }
func (s *stubSongMasterProvider) GetClassEmblemBaseNameByID(id int) string {
	return s.emblemBaseNames[id]
}

func (s *stubSongMasterProvider) GetPossessionNameByID(id int) string {
	return s.possessionNames[id]
}

func TestBuildPlayerOutput_マスタ名を解決する(t *testing.T) {
	id, baseID, unknownID := 42, 17, 99
	emblem, base := "inf", "3"
	provider := &stubSongMasterProvider{emblemNames: map[int]string{id: emblem}, emblemBaseNames: map[int]string{baseID: base}}
	tests := []struct {
		name         string
		id, baseID   *int
		provider     userMasterProvider
		emblem, base *string
	}{
		{name: "IDではなくマスタ名を返す", id: &id, baseID: &baseID, provider: provider, emblem: &emblem, base: &base},
		{name: "片方のみ設定", baseID: &baseID, provider: provider, base: &base},
		{name: "未設定", provider: provider},
		{name: "不明なID", id: &unknownID, baseID: &unknownID, provider: provider},
		{name: "マスタなし", id: &id, baseID: &baseID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &userUsecase{masterProvider: tt.provider}
			result := uc.buildPlayerOutput(&repository.PlayerWithHonors{Player: &entity.Player{ClassEmblemID: tt.id, ClassEmblemBaseID: tt.baseID}})
			assert.Equal(t, tt.emblem, result.ClassEmblem)
			assert.Equal(t, tt.base, result.ClassEmblemBase)
			assert.Equal(t, tt.id, result.ClassEmblemID)
			assert.Equal(t, tt.baseID, result.ClassEmblemBaseID)
		})
	}
}

func TestBuildPlayerOutput_ポゼッション名を解決する(t *testing.T) {
	provider := &stubSongMasterProvider{possessionNames: map[int]string{1: "normal", 5: "rainbow"}}
	tests := []struct {
		name         string
		possessionID int
		provider     userMasterProvider
		expected     string
	}{
		{name: "IDではなくポゼッション名を返す", possessionID: 5, provider: provider, expected: "rainbow"},
		{name: "マスタなしでは名称を設定しない", possessionID: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := &userUsecase{masterProvider: tt.provider}

			// When
			result := uc.buildPlayerOutput(&repository.PlayerWithHonors{Player: &entity.Player{PossessionID: tt.possessionID}})

			// Then
			assert.Equal(t, tt.expected, result.Possession)
		})
	}
}
