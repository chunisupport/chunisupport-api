package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockScoreHistoryRepository struct {
	mock.Mock
}

func (m *mockScoreHistoryRepository) BulkInsertStandard(ctx context.Context, exec repository.Executor, rows []repository.PlayerRecordHistory) error {
	args := m.Called(ctx, exec, rows)
	return args.Error(0)
}

func (m *mockScoreHistoryRepository) BulkInsertWorldsend(ctx context.Context, exec repository.Executor, rows []repository.PlayerWorldsendRecordHistory) error {
	args := m.Called(ctx, exec, rows)
	return args.Error(0)
}

func (m *mockScoreHistoryRepository) PruneStandardOverLimit(ctx context.Context, exec repository.Executor, playerID int, chartIDs []int) error {
	args := m.Called(ctx, exec, playerID, chartIDs)
	return args.Error(0)
}

func (m *mockScoreHistoryRepository) PruneWorldsendOverLimit(ctx context.Context, exec repository.Executor, playerID int, chartIDs []int) error {
	args := m.Called(ctx, exec, playerID, chartIDs)
	return args.Error(0)
}

func (m *mockScoreHistoryRepository) FindStandardTimeline(ctx context.Context, playerID, chartID int) ([]entity.ScoreHistoryEntry, error) {
	args := m.Called(ctx, playerID, chartID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]entity.ScoreHistoryEntry), args.Error(1)
}

func (m *mockScoreHistoryRepository) FindWorldsendTimeline(ctx context.Context, playerID, worldsendChartID int) ([]entity.ScoreHistoryEntry, error) {
	args := m.Called(ctx, playerID, worldsendChartID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]entity.ScoreHistoryEntry), args.Error(1)
}

func (m *mockScoreHistoryRepository) BulkInsertCourse(ctx context.Context, exec repository.Executor, rows []repository.PlayerCourseRecordHistory) error {
	args := m.Called(ctx, exec, rows)
	return args.Error(0)
}

func (m *mockScoreHistoryRepository) PruneCourseOverLimit(ctx context.Context, exec repository.Executor, playerID int, courseIDs []int) error {
	args := m.Called(ctx, exec, playerID, courseIDs)
	return args.Error(0)
}

func (m *mockScoreHistoryRepository) FindCourseTimeline(ctx context.Context, playerID, courseID int) ([]entity.CourseScoreHistoryEntry, error) {
	args := m.Called(ctx, playerID, courseID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]entity.CourseScoreHistoryEntry), args.Error(1)
}

type scoreHistoryReadMasterProvider struct {
	masters *domainmasterdata.PlayerDataMasters
}

func (p *scoreHistoryReadMasterProvider) PlayerDataMasters() *domainmasterdata.PlayerDataMasters {
	return p.masters
}

func newScoreHistoryReadMasterProvider() repository.PlayerDataMasterProvider {
	return &scoreHistoryReadMasterProvider{
		masters: &domainmasterdata.PlayerDataMasters{
			Difficulties: map[string]master.ChartDifficulty{
				"EXPERT": {ID: 3},
			},
		},
	}
}

func newScoreHistoryReadUser(t *testing.T) *entity.User {
	t.Helper()
	playerID := 10
	user := testUser(t, 1, "testuser")
	user.PlayerID = &playerID
	return user
}

func setScoreHistoryReadUserExpectation(userRepo *MockUserRepository, exec repository.Executor, user *entity.User) {
	userRepo.On("FindByUsername", mock.Anything, exec, "testuser").Return(user, nil).Once()
}

func TestScoreHistoryUsecase_GetStandard_公開中の通常楽曲だけ履歴を取得する(t *testing.T) {
	ctx := context.Background()
	exec := &MockExecutor{}
	userRepo := new(MockUserRepository)
	historyRepo := new(mockScoreHistoryRepository)
	user := newScoreHistoryReadUser(t)
	song := &entity.Song{
		ID:          20,
		DisplayID:   "0123456789abcdef",
		IsWorldsend: false,
		Charts:      []*entity.Chart{{ID: 30, DifficultyID: 3}},
	}
	catalog := &stubSongCatalogProvider{catalog: songcatalog.New(1, []*entity.Song{song}, nil, nil)}
	wantRows := []entity.ScoreHistoryEntry{{Score: 1_000_000, UpdatedAt: time.Now().UTC()}}

	setScoreHistoryReadUserExpectation(userRepo, exec, user)
	historyRepo.On("FindStandardTimeline", ctx, 10, 30).Return(wantRows, nil).Once()
	uc := NewScoreHistoryUsecase(exec, userRepo, catalog, nil, historyRepo, &stubFriendshipRepo{}, newScoreHistoryReadMasterProvider())

	got, err := uc.GetStandard(ctx, "testuser", nil, "0123456789abcdef", "EXPERT")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, wantRows[0].Score, got[0].Score)
	userRepo.AssertExpectations(t)
	historyRepo.AssertExpectations(t)
}

func TestScoreHistoryUsecase_GetStandard_公開対象外の楽曲は404へ正規化する(t *testing.T) {
	tests := []struct {
		name string
		song *entity.Song
	}{
		{
			name: "削除済み通常楽曲",
			song: &entity.Song{DisplayID: "0123456789abcdef", IsDeleted: true},
		},
		{
			name: "WORLD'S END楽曲",
			song: &entity.Song{DisplayID: "0123456789abcdef", IsWorldsend: true},
		},
		{
			name: "楽曲がnil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			exec := &MockExecutor{}
			userRepo := new(MockUserRepository)
			historyRepo := new(mockScoreHistoryRepository)
			user := newScoreHistoryReadUser(t)
			var songs []*entity.Song
			if tt.song != nil {
				songs = []*entity.Song{tt.song}
			}
			catalog := &stubSongCatalogProvider{catalog: songcatalog.New(1, songs, nil, nil)}

			setScoreHistoryReadUserExpectation(userRepo, exec, user)
			uc := NewScoreHistoryUsecase(exec, userRepo, catalog, nil, historyRepo, &stubFriendshipRepo{}, newScoreHistoryReadMasterProvider())

			got, err := uc.GetStandard(ctx, "testuser", nil, "0123456789abcdef", "EXPERT")

			assert.Nil(t, got)
			require.ErrorIs(t, err, repository.ErrSongNotFound)
			historyRepo.AssertNotCalled(t, "FindStandardTimeline", mock.Anything, mock.Anything, mock.Anything)
			userRepo.AssertExpectations(t)
		})
	}
}

func TestScoreHistoryUsecase_GetWorldsend_公開中のWORLDsend楽曲だけ履歴を取得する(t *testing.T) {
	ctx := context.Background()
	exec := &MockExecutor{}
	userRepo := new(MockUserRepository)
	historyRepo := new(mockScoreHistoryRepository)
	user := newScoreHistoryReadUser(t)
	song := &entity.WorldsendSongWithChart{
		Song:  &entity.Song{ID: 20, DisplayID: "fedcba9876543210", IsWorldsend: true},
		Chart: &entity.WorldsendChart{ID: 40},
	}
	catalog := &stubSongCatalogProvider{catalog: songcatalog.New(1, nil, []*entity.WorldsendSongWithChart{song}, nil)}
	wantRows := []entity.ScoreHistoryEntry{{Score: 990_000, UpdatedAt: time.Now().UTC()}}

	setScoreHistoryReadUserExpectation(userRepo, exec, user)
	historyRepo.On("FindWorldsendTimeline", ctx, 10, 40).Return(wantRows, nil).Once()
	uc := NewScoreHistoryUsecase(exec, userRepo, catalog, nil, historyRepo, &stubFriendshipRepo{}, newScoreHistoryReadMasterProvider())

	got, err := uc.GetWorldsend(ctx, "testuser", nil, "fedcba9876543210")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, wantRows[0].Score, got[0].Score)
	userRepo.AssertExpectations(t)
	historyRepo.AssertExpectations(t)
}

func TestScoreHistoryUsecase_GetWorldsend_公開対象外の楽曲は404へ正規化する(t *testing.T) {
	tests := []struct {
		name      string
		songChart *entity.WorldsendSongWithChart
		wantErr   error
	}{
		{
			name: "削除済みWORLD'S END楽曲",
			songChart: &entity.WorldsendSongWithChart{
				Song:  &entity.Song{DisplayID: "fedcba9876543210", IsWorldsend: true, IsDeleted: true},
				Chart: &entity.WorldsendChart{ID: 40},
			},
			wantErr: repository.ErrSongNotFound,
		},
		{
			name: "通常楽曲",
			songChart: &entity.WorldsendSongWithChart{
				Song:  &entity.Song{DisplayID: "fedcba9876543210", IsWorldsend: false},
				Chart: &entity.WorldsendChart{ID: 40},
			},
			wantErr: repository.ErrSongNotFound,
		},
		{
			name:    "楽曲がnil",
			wantErr: repository.ErrSongNotFound,
		},
		{
			name: "譜面がnil",
			songChart: &entity.WorldsendSongWithChart{
				Song: &entity.Song{DisplayID: "fedcba9876543210", IsWorldsend: true},
			},
			wantErr: ErrChartNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			exec := &MockExecutor{}
			userRepo := new(MockUserRepository)
			historyRepo := new(mockScoreHistoryRepository)
			user := newScoreHistoryReadUser(t)
			var songCharts []*entity.WorldsendSongWithChart
			if tt.songChart != nil {
				songCharts = []*entity.WorldsendSongWithChart{tt.songChart}
			}
			catalog := &stubSongCatalogProvider{catalog: songcatalog.New(1, nil, songCharts, nil)}

			setScoreHistoryReadUserExpectation(userRepo, exec, user)
			uc := NewScoreHistoryUsecase(exec, userRepo, catalog, nil, historyRepo, &stubFriendshipRepo{}, newScoreHistoryReadMasterProvider())

			got, err := uc.GetWorldsend(ctx, "testuser", nil, "fedcba9876543210")

			assert.Nil(t, got)
			require.ErrorIs(t, err, tt.wantErr)
			historyRepo.AssertNotCalled(t, "FindWorldsendTimeline", mock.Anything, mock.Anything, mock.Anything)
			userRepo.AssertExpectations(t)
		})
	}
}

func TestScoreHistoryUsecase_GetStandard_履歴を読む前の分岐ごとのエラー(t *testing.T) {
	tests := []struct {
		name string
		// Given: 指定する難易度、プレイヤー連携の有無、見つかる楽曲（nilは楽曲を検索しない段階で止まる）
		difficulty   string
		playerLinked bool
		lookupUser   bool
		song         *entity.Song
		// Then: 期待するエラー
		wantErr error
	}{
		{
			name:       "履歴を持たないBASICは利用者の確認より先に対象外として拒否する",
			difficulty: "BASIC",
			wantErr:    ErrScoreHistoryUnsupportedDifficulty,
		},
		{
			name:       "プレイヤー未連携は楽曲を検索せず履歴なしとする",
			difficulty: "EXPERT",
			lookupUser: true,
			wantErr:    ErrScoreHistoryNotFound,
		},
		{
			// テスト用マスタはEXPERTだけを持つため、MASTERはマスタに無い難易度になる。
			name:         "マスタに無い難易度は不正とする",
			difficulty:   "MASTER",
			playerLinked: true,
			lookupUser:   true,
			song:         &entity.Song{ID: 20, DisplayID: "0123456789abcdef", Charts: []*entity.Chart{{ID: 30, DifficultyID: 3}}},
			wantErr:      ErrInvalidDifficulty,
		},
		{
			name:         "楽曲に指定難易度の譜面が無ければ譜面なしとする",
			difficulty:   "EXPERT",
			playerLinked: true,
			lookupUser:   true,
			song:         &entity.Song{ID: 20, DisplayID: "0123456789abcdef", Charts: []*entity.Chart{}},
			wantErr:      ErrChartNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ctx := context.Background()
			exec := &MockExecutor{}
			userRepo := new(MockUserRepository)
			historyRepo := new(mockScoreHistoryRepository)
			if tt.lookupUser {
				user := testUser(t, 1, "testuser")
				if tt.playerLinked {
					user = newScoreHistoryReadUser(t)
				}
				userRepo.On("FindByUsername", mock.Anything, exec, "testuser").Return(user, nil).Once()
			}
			var songs []*entity.Song
			if tt.song != nil {
				songs = []*entity.Song{tt.song}
			}
			catalog := &stubSongCatalogProvider{catalog: songcatalog.New(1, songs, nil, nil)}
			uc := NewScoreHistoryUsecase(exec, userRepo, catalog, nil, historyRepo, &stubFriendshipRepo{}, newScoreHistoryReadMasterProvider())

			// When
			got, err := uc.GetStandard(ctx, "testuser", nil, "0123456789abcdef", tt.difficulty)

			// Then
			assert.Nil(t, got)
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.song == nil {
				assert.Zero(t, catalog.snapshotCount)
			}
			userRepo.AssertExpectations(t)
		})
	}
}

func TestScoreHistoryUsecase_GetWorldsend_履歴が0件の場合は履歴なしエラーを返す(t *testing.T) {
	// Given: 履歴0件は空配列ではなく404相当のエラーになる。通常譜面と共通の変換のためWORLD'S END側だけで確かめる。
	ctx := context.Background()
	exec := &MockExecutor{}
	userRepo := new(MockUserRepository)
	historyRepo := new(mockScoreHistoryRepository)
	user := newScoreHistoryReadUser(t)
	song := &entity.WorldsendSongWithChart{
		Song:  &entity.Song{ID: 20, DisplayID: "fedcba9876543210", IsWorldsend: true},
		Chart: &entity.WorldsendChart{ID: 40},
	}
	catalog := &stubSongCatalogProvider{catalog: songcatalog.New(1, nil, []*entity.WorldsendSongWithChart{song}, nil)}
	setScoreHistoryReadUserExpectation(userRepo, exec, user)
	historyRepo.On("FindWorldsendTimeline", ctx, 10, 40).Return([]entity.ScoreHistoryEntry{}, nil).Once()
	uc := NewScoreHistoryUsecase(exec, userRepo, catalog, nil, historyRepo, &stubFriendshipRepo{}, newScoreHistoryReadMasterProvider())

	// When
	got, err := uc.GetWorldsend(ctx, "testuser", nil, "fedcba9876543210")

	// Then
	assert.Nil(t, got)
	assert.ErrorIs(t, err, ErrScoreHistoryNotFound)
	historyRepo.AssertExpectations(t)
}
