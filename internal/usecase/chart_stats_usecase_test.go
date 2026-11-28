package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/ratingband"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockChartStatsRepository struct {
	mock.Mock
}

func (m *MockChartStatsRepository) FindChartStatsByChartIDs(ctx context.Context, exec repository.Executor, chartIDs []int) ([]*entity.ChartStatsByRatingBand, error) {
	args := m.Called(ctx, exec, chartIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.ChartStatsByRatingBand), args.Error(1)
}

func (m *MockChartStatsRepository) FindWorldsendChartStatsByChartIDs(ctx context.Context, exec repository.Executor, chartIDs []int) ([]*entity.ChartStatsByRatingBand, error) {
	args := m.Called(ctx, exec, chartIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.ChartStatsByRatingBand), args.Error(1)
}

func (m *MockChartStatsRepository) FindChartBestSlotStatsByChartIDs(ctx context.Context, exec repository.Executor, chartIDs []int) ([]*entity.ChartBestSlotStatsByRatingBand, error) {
	args := m.Called(ctx, exec, chartIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.ChartBestSlotStatsByRatingBand), args.Error(1)
}

func TestGetChartBestSlotStatsByDisplayIDAndDifficulty_レート帯順で取得する(t *testing.T) {
	// Given
	ctx := context.Background()
	mockSongRepo := new(MockSongRepository)
	mockWorldsendRepo := new(MockWorldsendChartRepository)
	mockStatsRepo := new(MockChartStatsRepository)
	mockSongMasterProvider := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	provider := &StubChartStatsMasterProvider{bands: []*ratingband.RatingBand{{ID: 10, SortOrder: 2}, {ID: 20, SortOrder: 1}}}
	u := NewChartStatsUsecase(mockSongRepo, mockWorldsendRepo, mockStatsRepo, mockSongMasterProvider, provider, mockExec)
	song := &entity.Song{DisplayID: "0000000000000001", Charts: []*entity.Chart{{ID: 101, DifficultyID: 4}}}
	mockSongRepo.On("FindByDisplayID", ctx, mockExec, song.DisplayID).Return(song, nil).Once()
	mockSongMasterProvider.On("SongMasters").Return(&masterdata.SongMasters{DifficultyNamesByID: map[int]string{4: "MASTER"}}).Once()
	mockStatsRepo.On("FindChartBestSlotStatsByChartIDs", ctx, mockExec, []int{101}).Return([]*entity.ChartBestSlotStatsByRatingBand{
		{ChartID: 101, RatingBandID: 10},
		{ChartID: 101, RatingBandID: 20},
	}, nil).Once()

	// When
	result, err := u.GetChartBestSlotStatsByDisplayIDAndDifficulty(ctx, song.DisplayID, "MASTER", nil)

	// Then
	require.NoError(t, err)
	require.Len(t, result.Stats, 2)
	assert.Equal(t, 20, result.Stats[0].RatingBandID)
	mockStatsRepo.AssertExpectations(t)
}

type StubChartStatsMasterProvider struct {
	bands []*ratingband.RatingBand
}

func (s *StubChartStatsMasterProvider) RatingBands() []*ratingband.RatingBand {
	return s.bands
}

func TestGetChartStatsByDisplayIDAndDifficulty_WorldsendBranch(t *testing.T) {
	ctx := context.Background()
	mockSongRepo := new(MockSongRepository)
	mockWorldsendRepo := new(MockWorldsendChartRepository)
	mockStatsRepo := new(MockChartStatsRepository)
	mockSongMasterProvider := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	stubMasterProvider := &StubChartStatsMasterProvider{bands: []*ratingband.RatingBand{{ID: 1, SortOrder: 2}, {ID: 2, SortOrder: 1}}}

	u := NewChartStatsUsecase(mockSongRepo, mockWorldsendRepo, mockStatsRepo, mockSongMasterProvider, stubMasterProvider, mockExec)

	worldsendSong := &entity.Song{DisplayID: "WE001", IsWorldsend: true}
	mockWorldsendRepo.On("FindByDisplayID", ctx, mockExec, "WE001").Return(&entity.WorldsendSongWithChart{Song: worldsendSong, Chart: &entity.WorldsendChart{ID: 301}}, nil)
	mockStatsRepo.On("FindWorldsendChartStatsByChartIDs", ctx, mockExec, []int{301}).Return([]*entity.ChartStatsByRatingBand{{ChartID: 301, RatingBandID: 1}, {ChartID: 301, RatingBandID: 2}}, nil)

	result, err := u.GetChartStatsByDisplayIDAndDifficulty(ctx, "WE001", info.StatsDifficultyWorldsend, nil)

	assert.NoError(t, err)
	assert.Equal(t, info.StatsDifficultyWorldsend, result.Difficulty)
	assert.Equal(t, []int{2, 1}, []int{result.Stats[0].RatingBandID, result.Stats[1].RatingBandID})
}

func TestGetChartStatsByDisplayIDAndDifficulty_DeletedSongPermission(t *testing.T) {
	tests := []struct {
		name               string
		accountTypeID      *int
		shouldSucceed      bool
		expectedErrChecker assert.ErrorAssertionFunc
		assertResult       func(t *testing.T, result *entity.SingleChartStats)
	}{
		{
			name:          "権限がない場合は削除済み楽曲が取得できない",
			accountTypeID: nil,
			expectedErrChecker: func(t assert.TestingT, err error, _ ...any) bool {
				return assert.ErrorIs(t, err, repository.ErrSongNotFound)
			},
			assertResult: func(t *testing.T, result *entity.SingleChartStats) {
				assert.Nil(t, result)
			},
		},
		{
			name: "EDITOR権限がある場合は削除済み楽曲を取得できる",
			accountTypeID: func() *int {
				editor := info.AccountTypeEditor
				return &editor
			}(),
			shouldSucceed:      true,
			expectedErrChecker: assert.NoError,
			assertResult: func(t *testing.T, result *entity.SingleChartStats) {
				assert.NotNil(t, result)
				assert.Equal(t, "MASTER", result.Difficulty)
			},
		},
		{
			name: "未知ロールの場合は削除済み楽曲が取得できない",
			accountTypeID: func() *int {
				unknown := 5
				return &unknown
			}(),
			expectedErrChecker: func(t assert.TestingT, err error, _ ...any) bool {
				return assert.ErrorIs(t, err, repository.ErrSongNotFound)
			},
			assertResult: func(t *testing.T, result *entity.SingleChartStats) {
				assert.Nil(t, result)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			mockSongRepo := new(MockSongRepository)
			mockWorldsendRepo := new(MockWorldsendChartRepository)
			mockStatsRepo := new(MockChartStatsRepository)
			mockSongMasterProvider := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			stubMasterProvider := &StubChartStatsMasterProvider{bands: []*ratingband.RatingBand{{ID: 10, SortOrder: 1}}}

			deletedSong := &entity.Song{DisplayID: "S002", IsDeleted: true, Charts: []*entity.Chart{{ID: 201, DifficultyID: 4}}}
			mockSongRepo.On("FindByDisplayID", ctx, mockExec, "S002").Return(deletedSong, nil).Once()

			if tt.shouldSucceed {
				mockSongMasterProvider.On("SongMasters").Return(&masterdata.SongMasters{DifficultyNamesByID: map[int]string{4: "MASTER"}}).Once()
				mockStatsRepo.On("FindChartStatsByChartIDs", ctx, mockExec, []int{201}).Return([]*entity.ChartStatsByRatingBand{}, nil).Once()
			}

			u := NewChartStatsUsecase(mockSongRepo, mockWorldsendRepo, mockStatsRepo, mockSongMasterProvider, stubMasterProvider, mockExec)

			result, err := u.GetChartStatsByDisplayIDAndDifficulty(ctx, "S002", "MASTER", tt.accountTypeID)

			tt.expectedErrChecker(t, err)
			tt.assertResult(t, result)
		})
	}
}

func TestGetChartBestSlotStatsByDisplayIDAndDifficulty_DeletedSongPermission(t *testing.T) {
	tests := []struct {
		name          string
		accountTypeID *int
		shouldSucceed bool
	}{
		{name: "権限がない場合は削除済み楽曲が取得できない"},
		{name: "PLAYER権限では削除済み楽曲が取得できない", accountTypeID: new(info.AccountTypePlayer)},
		{name: "EDITOR権限がある場合は削除済み楽曲を取得できる", accountTypeID: new(info.AccountTypeEditor), shouldSucceed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ctx := context.Background()
			mockSongRepo := new(MockSongRepository)
			mockWorldsendRepo := new(MockWorldsendChartRepository)
			mockStatsRepo := new(MockChartStatsRepository)
			mockSongMasterProvider := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			stubMasterProvider := &StubChartStatsMasterProvider{bands: []*ratingband.RatingBand{{ID: 10, SortOrder: 1}}}

			deletedSong := &entity.Song{DisplayID: "S002", IsDeleted: true, Charts: []*entity.Chart{{ID: 201, DifficultyID: 4}}}
			mockSongRepo.On("FindByDisplayID", ctx, mockExec, "S002").Return(deletedSong, nil).Once()

			if tt.shouldSucceed {
				mockSongMasterProvider.On("SongMasters").Return(&masterdata.SongMasters{DifficultyNamesByID: map[int]string{4: "MASTER"}}).Once()
				mockStatsRepo.On("FindChartBestSlotStatsByChartIDs", ctx, mockExec, []int{201}).Return([]*entity.ChartBestSlotStatsByRatingBand{}, nil).Once()
			}

			u := NewChartStatsUsecase(mockSongRepo, mockWorldsendRepo, mockStatsRepo, mockSongMasterProvider, stubMasterProvider, mockExec)

			// When
			result, err := u.GetChartBestSlotStatsByDisplayIDAndDifficulty(ctx, "S002", "MASTER", tt.accountTypeID)

			// Then
			if tt.shouldSucceed {
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.Equal(t, "MASTER", result.Difficulty)
			} else {
				assert.ErrorIs(t, err, repository.ErrSongNotFound)
				assert.Nil(t, result)
				mockStatsRepo.AssertNotCalled(t, "FindChartBestSlotStatsByChartIDs", mock.Anything, mock.Anything, mock.Anything)
			}
			mockSongRepo.AssertExpectations(t)
			mockStatsRepo.AssertExpectations(t)
			mockSongMasterProvider.AssertExpectations(t)
		})
	}
}

func TestGetChartStatsByDisplayIDAndDifficulty_WorldsendDeletedSongPermission(t *testing.T) {
	tests := []struct {
		name               string
		accountTypeID      *int
		shouldSucceed      bool
		expectedErrChecker assert.ErrorAssertionFunc
		assertResult       func(t *testing.T, result *entity.SingleChartStats)
	}{
		{
			name:          "権限がない場合は削除済みWORLD'S END楽曲が取得できない",
			accountTypeID: nil,
			expectedErrChecker: func(t assert.TestingT, err error, _ ...any) bool {
				return assert.ErrorIs(t, err, repository.ErrSongNotFound)
			},
			assertResult: func(t *testing.T, result *entity.SingleChartStats) {
				assert.Nil(t, result)
			},
		},
		{
			name: "EDITOR権限がある場合は削除済みWORLD'S END楽曲を取得できる",
			accountTypeID: func() *int {
				editor := info.AccountTypeEditor
				return &editor
			}(),
			shouldSucceed:      true,
			expectedErrChecker: assert.NoError,
			assertResult: func(t *testing.T, result *entity.SingleChartStats) {
				assert.NotNil(t, result)
				assert.Equal(t, info.StatsDifficultyWorldsend, result.Difficulty)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			mockSongRepo := new(MockSongRepository)
			mockWorldsendRepo := new(MockWorldsendChartRepository)
			mockStatsRepo := new(MockChartStatsRepository)
			mockSongMasterProvider := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			stubMasterProvider := &StubChartStatsMasterProvider{bands: []*ratingband.RatingBand{{ID: 10, SortOrder: 1}}}

			deletedWorldsendSong := &entity.Song{DisplayID: "WE002", IsWorldsend: true, IsDeleted: true}
			mockWorldsendRepo.On("FindByDisplayID", ctx, mockExec, "WE002").Return(&entity.WorldsendSongWithChart{
				Song:  deletedWorldsendSong,
				Chart: &entity.WorldsendChart{ID: 401},
			}, nil).Once()

			if tt.shouldSucceed {
				mockStatsRepo.On("FindWorldsendChartStatsByChartIDs", ctx, mockExec, []int{401}).Return([]*entity.ChartStatsByRatingBand{}, nil).Once()
			}

			u := NewChartStatsUsecase(mockSongRepo, mockWorldsendRepo, mockStatsRepo, mockSongMasterProvider, stubMasterProvider, mockExec)

			result, err := u.GetChartStatsByDisplayIDAndDifficulty(ctx, "WE002", info.StatsDifficultyWorldsend, tt.accountTypeID)

			tt.expectedErrChecker(t, err)
			tt.assertResult(t, result)
		})
	}
}
