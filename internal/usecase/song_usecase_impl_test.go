package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUpdateChartConstant_公式IDと難易度接頭辞で譜面定数を更新する(t *testing.T) {
	// Given
	original, err := chartconstant.NewChartConstant(14.5)
	assert.NoError(t, err)
	song := &entity.Song{
		ID:          1,
		DisplayID:   "display-id",
		OfficialIdx: "123",
		Charts: []*entity.Chart{{
			ID:             10,
			SongID:         1,
			DifficultyID:   4,
			Const:          original,
			IsConstUnknown: true,
		}},
	}
	mockRepo := new(MockSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{
		Difficulties: map[string]master.ChartDifficulty{
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	})
	mockRepo.On("FindByOfficialIdxForChange", mock.Anything, mockExec, "123").Return(song, nil)
	mockRepo.On("Save", mock.Anything, mockExec, song).Return(nil)
	uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

	// When
	updatedSong, err := uc.UpdateChartConstant(context.Background(), UpdateChartConstantInput{
		OfficialIdx: "123",
		Difficulty:  "mas",
		Const:       14.7,
	})

	// Then
	assert.NoError(t, err)
	assert.Same(t, song, updatedSong)
	assert.Equal(t, 14.7, song.Charts[0].Const.Float64())
	assert.False(t, song.Charts[0].IsConstUnknown)
	mockRepo.AssertExpectations(t)
}

func TestUpdateChartConstant_定数不明に差し戻す(t *testing.T) {
	// Given
	original, err := chartconstant.NewChartConstant(14.7)
	assert.NoError(t, err)
	song := &entity.Song{
		ID:          1,
		DisplayID:   "display-id",
		OfficialIdx: "123",
		Charts: []*entity.Chart{{
			ID:           10,
			SongID:       1,
			DifficultyID: 4,
			Const:        original,
		}},
	}
	mockRepo := new(MockSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{
		Difficulties: map[string]master.ChartDifficulty{
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	})
	mockRepo.On("FindByOfficialIdxForChange", mock.Anything, mockExec, "123").Return(song, nil)
	mockRepo.On("Save", mock.Anything, mockExec, song).Return(nil)
	uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

	// When
	_, err = uc.UpdateChartConstant(context.Background(), UpdateChartConstantInput{
		OfficialIdx:    "123",
		Difficulty:     "MAS",
		Const:          14.5,
		IsConstUnknown: true,
	})

	// Then
	assert.NoError(t, err)
	assert.Equal(t, 14.5, song.Charts[0].Const.Float64())
	assert.True(t, song.Charts[0].IsConstUnknown)
	mockRepo.AssertExpectations(t)
}

func TestUpdateChartConstant_公式レベル帯から外れたの定数は保存しない(t *testing.T) {
	// Given
	original, err := chartconstant.NewChartConstant(15.0)
	assert.NoError(t, err)
	song := &entity.Song{
		ID:          1,
		DisplayID:   "display-id",
		OfficialIdx: "123",
		Charts: []*entity.Chart{{
			ID:             10,
			SongID:         1,
			DifficultyID:   4,
			Const:          original,
			IsConstUnknown: true,
		}},
	}
	mockRepo := new(MockSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{
		Difficulties: map[string]master.ChartDifficulty{
			"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
		},
	})
	mockRepo.On("FindByOfficialIdxForChange", mock.Anything, mockExec, "123").Return(song, nil)
	uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

	// When
	_, err = uc.UpdateChartConstant(context.Background(), UpdateChartConstantInput{
		OfficialIdx: "123",
		Difficulty:  "MAS",
		Const:       15.5,
	})

	// Then
	assert.ErrorIs(t, err, entity.ErrChartConstantOutOfLevel)
	mockRepo.AssertNotCalled(t, "Save", mock.Anything, mock.Anything, mock.Anything)
}

func TestUpdateChartConstant_不正な譜面定数は入力不正エラーを返す(t *testing.T) {
	tests := []struct {
		name     string
		constant float64
	}{
		{name: "下限未満", constant: 0},
		{name: "上限超過", constant: 16.5},
		{name: "小数第2位あり", constant: 14.55},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{
				Difficulties: map[string]master.ChartDifficulty{
					"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
				},
			})
			uc := NewSongUsecase(mockRepo, mockMasterCache, nil, nil)

			// When
			_, err := uc.UpdateChartConstant(context.Background(), UpdateChartConstantInput{
				OfficialIdx: "123",
				Difficulty:  "MAS",
				Const:       tt.constant,
			})

			// Then
			assert.ErrorIs(t, err, ErrInvalidSongInput)
			assert.NotErrorIs(t, err, ErrInvalidDifficulty)
		})
	}
}

// MockSongRepository は SongRepository のモックです。
type MockSongRepository struct {
	mock.Mock
}

func (m *MockSongRepository) FindAllExcludingWorldsend(ctx context.Context, exec repository.Executor, includeDeleted bool) ([]*entity.Song, error) {
	args := m.Called(ctx, exec, includeDeleted)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.Song), args.Error(1)
}

func (m *MockSongRepository) FindByDisplayID(ctx context.Context, exec repository.Executor, displayID string) (*entity.Song, error) {
	args := m.Called(ctx, exec, displayID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.Song), args.Error(1)
}

func (m *MockSongRepository) FindByDisplayIDForChange(ctx context.Context, exec repository.Executor, displayID string) (*entity.Song, error) {
	args := m.Called(ctx, exec, displayID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.Song), args.Error(1)
}

func (m *MockSongRepository) FindByOfficialIdx(ctx context.Context, exec repository.Executor, officialIdx string) (*entity.Song, error) {
	args := m.Called(ctx, exec, officialIdx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.Song), args.Error(1)
}

func (m *MockSongRepository) FindByOfficialIdxForChange(ctx context.Context, exec repository.Executor, officialIdx string) (*entity.Song, error) {
	args := m.Called(ctx, exec, officialIdx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.Song), args.Error(1)
}

func (m *MockSongRepository) FindByDisplayIDs(ctx context.Context, exec repository.Executor, displayIDs []string) ([]*entity.Song, error) {
	args := m.Called(ctx, exec, displayIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.Song), args.Error(1)
}

func (m *MockSongRepository) FindLatestUpdatedAt(ctx context.Context, exec repository.Executor) (*time.Time, error) {
	args := m.Called(ctx, exec)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*time.Time), args.Error(1)
}

func (m *MockSongRepository) Save(ctx context.Context, exec repository.Executor, song *entity.Song) error {
	args := m.Called(ctx, exec, song)
	return args.Error(0)
}

func (m *MockSongRepository) FindByDisplayIDsForChange(ctx context.Context, exec repository.Executor, displayIDs []string) ([]*entity.Song, error) {
	args := m.Called(ctx, exec, displayIDs)
	return args.Get(0).([]*entity.Song), args.Error(1)
}

func (m *MockSongRepository) DeleteUltimaChart(ctx context.Context, exec repository.Executor, chartID int) error {
	return m.Called(ctx, exec, chartID).Error(0)
}

func (m *MockSongRepository) UpdateSongs(ctx context.Context, exec repository.Executor, updates []*repository.SongUpdate) error {
	args := m.Called(ctx, exec, updates)
	return args.Error(0)
}

func (m *MockSongRepository) UpdateLockedSongs(ctx context.Context, exec repository.Executor, lockedSongs []*entity.Song, updates []*repository.SongUpdate) error {
	return m.Called(ctx, exec, lockedSongs, updates).Error(0)
}

type MockPlayerFavoriteSongRepository struct {
	mock.Mock
}

func (m *MockPlayerFavoriteSongRepository) CountByPlayerID(ctx context.Context, exec repository.Executor, playerID int) (int, error) {
	args := m.Called(ctx, exec, playerID)
	return args.Int(0), args.Error(1)
}

func (m *MockPlayerFavoriteSongRepository) Exists(ctx context.Context, exec repository.Executor, playerID int, songID int) (bool, error) {
	args := m.Called(ctx, exec, playerID, songID)
	return args.Bool(0), args.Error(1)
}

func (m *MockPlayerFavoriteSongRepository) Save(ctx context.Context, exec repository.Executor, favorite *entity.PlayerFavoriteSong) error {
	args := m.Called(ctx, exec, favorite)
	return args.Error(0)
}

func (m *MockPlayerFavoriteSongRepository) Delete(ctx context.Context, exec repository.Executor, playerID int, songID int) error {
	args := m.Called(ctx, exec, playerID, songID)
	return args.Error(0)
}

func (m *MockPlayerFavoriteSongRepository) DeleteBySongID(ctx context.Context, exec repository.Executor, songID int) error {
	args := m.Called(ctx, exec, songID)
	return args.Error(0)
}

type MockPlayerLockedSongRepository struct {
	mock.Mock
}

func (m *MockPlayerLockedSongRepository) ListByPlayerID(ctx context.Context, exec repository.Executor, playerID int) ([]*entity.PlayerLockedSong, error) {
	args := m.Called(ctx, exec, playerID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.PlayerLockedSong), args.Error(1)
}

func (m *MockPlayerLockedSongRepository) Create(ctx context.Context, exec repository.Executor, lockedSong *entity.PlayerLockedSong) error {
	args := m.Called(ctx, exec, lockedSong)
	return args.Error(0)
}

func (m *MockPlayerLockedSongRepository) Delete(ctx context.Context, exec repository.Executor, playerID int, songID int, isUltima bool) error {
	args := m.Called(ctx, exec, playerID, songID, isUltima)
	return args.Error(0)
}

func (m *MockPlayerLockedSongRepository) LockPlayersForSongDeletion(ctx context.Context, exec repository.Executor, displayID string) ([]int, error) {
	args := m.Called(ctx, exec, displayID)
	return args.Get(0).([]int), args.Error(1)
}

func (m *MockPlayerLockedSongRepository) DeleteBySongID(ctx context.Context, exec repository.Executor, songID int, playerIDs []int) error {
	args := m.Called(ctx, exec, songID, playerIDs)
	return args.Error(0)
}

func (m *MockPlayerLockedSongRepository) BulkCreate(ctx context.Context, exec repository.Executor, lockedSongs []*entity.PlayerLockedSong) error {
	args := m.Called(ctx, exec, lockedSongs)
	return args.Error(0)
}

func (m *MockPlayerLockedSongRepository) BulkDelete(ctx context.Context, exec repository.Executor, playerID int, songIDs []int, isUltimaFlags []bool) error {
	args := m.Called(ctx, exec, playerID, songIDs, isUltimaFlags)
	return args.Error(0)
}

func (m *MockSongRepository) Create(ctx context.Context, exec repository.Executor, song *entity.Song) (*entity.Song, error) {
	args := m.Called(ctx, exec, song)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.Song), args.Error(1)
}

// MockSongMasterProvider は SongMasterProvider のモックです。
type MockSongMasterProvider struct {
	mock.Mock
}

type passthroughTransactionManager struct {
	tx repository.Executor
}

func (m *passthroughTransactionManager) Transactional(_ context.Context, fn func(tx repository.Executor) error) error {
	return fn(m.tx)
}

func (m *MockSongMasterProvider) SongMasters() *masterdata.SongMasters {
	args := m.Called()
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*masterdata.SongMasters)
}

func TestGetAllSongsExcludingWorldsend_WithDeletedSongs_RequiresEditorPermission(t *testing.T) {
	tests := []struct {
		name                   string
		includeDeleted         bool
		requesterAccountTypeID *int
		expectedIncludeDeleted bool
		description            string
	}{
		{
			name:                   "EDITOR権限あり_includeDeleted=true_削除済みを含む",
			includeDeleted:         true,
			requesterAccountTypeID: new(info.AccountTypeEditor),
			expectedIncludeDeleted: true,
			description:            "EDITOR権限がある場合、includeDeleted=trueで削除済み楽曲を取得できる",
		},
		{
			name:                   "ADMIN権限あり_includeDeleted=true_削除済みを含む",
			includeDeleted:         true,
			requesterAccountTypeID: new(info.AccountTypeAdmin),
			expectedIncludeDeleted: true,
			description:            "ADMIN権限がある場合、includeDeleted=trueで削除済み楽曲を取得できる",
		},
		{
			name:                   "PLAYER権限のみ_includeDeleted=true_削除済みを除外",
			includeDeleted:         true,
			requesterAccountTypeID: new(info.AccountTypePlayer),
			expectedIncludeDeleted: false,
			description:            "PLAYER権限の場合、includeDeleted=trueでも削除済み楽曲は除外される",
		},
		{
			name:                   "未知ロール_includeDeleted=true_削除済みを除外",
			includeDeleted:         true,
			requesterAccountTypeID: new(4),
			expectedIncludeDeleted: false,
			description:            "未知ロールIDは権限なしとして扱われ、削除済み楽曲は除外される",
		},
		{
			name:                   "権限なし_includeDeleted=true_削除済みを除外",
			includeDeleted:         true,
			requesterAccountTypeID: nil,
			expectedIncludeDeleted: false,
			description:            "権限がない場合、includeDeleted=trueでも削除済み楽曲は除外される",
		},
		{
			name:                   "権限なし_includeDeleted=false_削除済みを除外",
			includeDeleted:         false,
			requesterAccountTypeID: nil,
			expectedIncludeDeleted: false,
			description:            "includeDeleted=falseの場合、削除済み楽曲は除外される",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockTM := new(MockTransactionManager)
			mockExec := new(MockExecutor)

			usecase := NewSongUsecase(mockRepo, mockMasterCache, mockTM, mockExec)

			ctx := context.Background()

			expectedSongs := []*entity.Song{
				{
					ID:          1,
					DisplayID:   "S001",
					Title:       "Active Song",
					IsWorldsend: false,
					IsDeleted:   false,
				},
			}

			mockRepo.On("FindAllExcludingWorldsend", ctx, mockExec, tt.expectedIncludeDeleted).Return(expectedSongs, nil)

			// When
			result, err := usecase.GetAllSongsExcludingWorldsend(ctx, tt.includeDeleted, tt.requesterAccountTypeID)

			// Then
			assert.NoError(t, err)
			assert.NotNil(t, result)
			assert.Equal(t, expectedSongs, result)
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestGetSongByDisplayID_DeletedSongPermission(t *testing.T) {
	activeSong := &entity.Song{
		ID:        1,
		DisplayID: "S001",
		Title:     "Active Song",
		IsDeleted: false,
		Charts:    []*entity.Chart{},
	}
	deletedSong := &entity.Song{
		ID:        2,
		DisplayID: "S002",
		Title:     "Deleted Song",
		IsDeleted: true,
		Charts:    []*entity.Chart{},
	}

	tests := []struct {
		name string
		// Given
		displayID              string
		requesterAccountTypeID *int
		repoReturn             *entity.Song
		repoErr                error
		// Then
		wantResult *entity.Song
		wantErr    error
	}{
		{
			name:                   "有効な楽曲は誰でも取得できる",
			displayID:              "S001",
			requesterAccountTypeID: nil,
			repoReturn:             activeSong,
			wantResult:             activeSong,
		},
		{
			name:                   "削除済み楽曲はEDITOR権限で取得できる",
			displayID:              "S002",
			requesterAccountTypeID: new(info.AccountTypeEditor),
			repoReturn:             deletedSong,
			wantResult:             deletedSong,
		},
		{
			name:                   "削除済み楽曲はPLAYER権限ではErrSongNotFoundになる",
			displayID:              "S002",
			requesterAccountTypeID: new(info.AccountTypePlayer),
			repoReturn:             deletedSong,
			wantErr:                repository.ErrSongNotFound,
		},
		{
			name:                   "削除済み楽曲は未知ロールではErrSongNotFoundになる",
			displayID:              "S002",
			requesterAccountTypeID: new(4),
			repoReturn:             deletedSong,
			wantErr:                repository.ErrSongNotFound,
		},
		{
			name:                   "削除済み楽曲は権限なしではErrSongNotFoundになる",
			displayID:              "S002",
			requesterAccountTypeID: nil,
			repoReturn:             deletedSong,
			wantErr:                repository.ErrSongNotFound,
		},
		{
			name:                   "存在しない楽曲はErrSongNotFoundを返す",
			displayID:              "S999",
			requesterAccountTypeID: new(info.AccountTypeAdmin),
			repoErr:                repository.ErrSongNotFound,
			wantErr:                repository.ErrSongNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockTM := new(MockTransactionManager)
			mockExec := new(MockExecutor)

			uc := NewSongUsecase(mockRepo, mockMasterCache, mockTM, mockExec)
			ctx := context.Background()

			mockRepo.On("FindByDisplayID", ctx, mockExec, tt.displayID).Return(tt.repoReturn, tt.repoErr)

			// When
			result, err := uc.GetSongByDisplayID(ctx, tt.displayID, tt.requesterAccountTypeID)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantResult, result)
			}
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestDeleteSong_DeletesFavoritesWhenFavoriteRepoIsSet(t *testing.T) {
	mockRepo := new(MockSongRepository)
	mockFavoriteRepo := new(MockPlayerFavoriteSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	tm := &passthroughTransactionManager{tx: mockExec}
	uc := NewSongUsecaseWithCascadeDelete(mockRepo, mockMasterCache, tm, mockExec, mockFavoriteRepo, nil, nil)
	ctx := context.Background()

	song := &entity.Song{
		ID:        10,
		DisplayID: "S010",
		IsDeleted: false,
		Charts:    []*entity.Chart{},
	}
	mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S010").Return(song, nil).Once()
	mockRepo.On("Save", ctx, mockExec, mock.MatchedBy(func(saved *entity.Song) bool {
		return saved == song && saved.IsDeleted
	})).Return(nil).Once()
	mockFavoriteRepo.On("DeleteBySongID", ctx, mockExec, 10).Return(nil).Once()

	err := uc.DeleteSong(ctx, "S010")

	assert.NoError(t, err)
	assert.True(t, song.IsDeleted)
	mockRepo.AssertExpectations(t)
	mockFavoriteRepo.AssertExpectations(t)
}

func TestDeleteSong_DeletesLockedSongsWhenLockedRepoIsSet(t *testing.T) {
	mockRepo := new(MockSongRepository)
	mockLockedRepo := new(MockPlayerLockedSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	tm := &passthroughTransactionManager{tx: mockExec}
	uc := NewSongUsecaseWithCascadeDelete(mockRepo, mockMasterCache, tm, mockExec, nil, mockLockedRepo, nil)
	ctx := context.Background()

	song := &entity.Song{
		ID:        20,
		DisplayID: "S020",
		IsDeleted: false,
		Charts:    []*entity.Chart{},
	}
	mockLockedRepo.On("LockPlayersForSongDeletion", ctx, mockExec, "S020").Return([]int{1}, nil).Once()
	mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S020").Return(song, nil).Once()
	mockRepo.On("Save", ctx, mockExec, mock.MatchedBy(func(saved *entity.Song) bool {
		return saved == song && saved.IsDeleted
	})).Return(nil).Once()
	mockLockedRepo.On("DeleteBySongID", ctx, mockExec, 20, []int{1}).Return(nil).Once()

	err := uc.DeleteSong(ctx, "S020")

	assert.NoError(t, err)
	assert.True(t, song.IsDeleted)
	mockRepo.AssertExpectations(t)
	mockLockedRepo.AssertExpectations(t)
}

func TestDeleteSong_DeletesBothFavoritesAndLockedSongs(t *testing.T) {
	mockRepo := new(MockSongRepository)
	mockFavoriteRepo := new(MockPlayerFavoriteSongRepository)
	mockLockedRepo := new(MockPlayerLockedSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	tm := &passthroughTransactionManager{tx: mockExec}
	uc := NewSongUsecaseWithCascadeDelete(mockRepo, mockMasterCache, tm, mockExec, mockFavoriteRepo, mockLockedRepo, nil)
	ctx := context.Background()

	song := &entity.Song{
		ID:        30,
		DisplayID: "S030",
		IsDeleted: false,
		Charts:    []*entity.Chart{},
	}
	mockLockedRepo.On("LockPlayersForSongDeletion", ctx, mockExec, "S030").Return([]int{1}, nil).Once()
	mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S030").Return(song, nil).Once()
	mockRepo.On("Save", ctx, mockExec, mock.MatchedBy(func(saved *entity.Song) bool {
		return saved == song && saved.IsDeleted
	})).Return(nil).Once()
	mockFavoriteRepo.On("DeleteBySongID", ctx, mockExec, 30).Return(nil).Once()
	mockLockedRepo.On("DeleteBySongID", ctx, mockExec, 30, []int{1}).Return(nil).Once()

	err := uc.DeleteSong(ctx, "S030")

	assert.NoError(t, err)
	assert.True(t, song.IsDeleted)
	mockRepo.AssertExpectations(t)
	mockFavoriteRepo.AssertExpectations(t)
	mockLockedRepo.AssertExpectations(t)
}

func TestDeleteSong_カスケード削除失敗時は原因エラーを返し後続処理を打ち切る(t *testing.T) {
	// DeleteSongはSaveの後にfavorite→lockedの順でカスケード削除するため、
	// 先行失敗時に後続の削除を呼ばず原因エラーをそのまま返すことを検証します。
	errFavorite := errors.New("favorite delete failed")
	errLocked := errors.New("locked delete failed")
	tests := []struct {
		name string
		// Given: カスケード各段階の戻りエラー
		favoriteErr error
		lockedErr   error
		// Then: 期待する原因エラーとlocked削除の呼び出し有無
		wantErr            error
		expectLockedCalled bool
	}{
		{
			name:               "お気に入り削除失敗時はlocked削除を呼ばず原因エラーを返す",
			favoriteErr:        errFavorite,
			wantErr:            errFavorite,
			expectLockedCalled: false,
		},
		{
			name:               "未解禁削除失敗時は原因エラーを返す",
			favoriteErr:        nil,
			lockedErr:          errLocked,
			wantErr:            errLocked,
			expectLockedCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockFavoriteRepo := new(MockPlayerFavoriteSongRepository)
			mockLockedRepo := new(MockPlayerLockedSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			tm := &passthroughTransactionManager{tx: mockExec}
			uc := NewSongUsecaseWithCascadeDelete(mockRepo, mockMasterCache, tm, mockExec, mockFavoriteRepo, mockLockedRepo, nil)
			ctx := context.Background()

			song := &entity.Song{
				ID:        30,
				DisplayID: "S030",
				IsDeleted: false,
				Charts:    []*entity.Chart{},
			}
			mockLockedRepo.On("LockPlayersForSongDeletion", ctx, mockExec, "S030").Return([]int{1}, nil).Once()
			mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S030").Return(song, nil).Once()
			mockRepo.On("Save", ctx, mockExec, mock.MatchedBy(func(saved *entity.Song) bool {
				return saved == song && saved.IsDeleted
			})).Return(nil).Once()
			mockFavoriteRepo.On("DeleteBySongID", ctx, mockExec, 30).Return(tt.favoriteErr).Once()
			if tt.expectLockedCalled {
				mockLockedRepo.On("DeleteBySongID", ctx, mockExec, 30, []int{1}).Return(tt.lockedErr).Once()
			}

			// When
			err := uc.DeleteSong(ctx, "S030")

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.expectLockedCalled {
				mockLockedRepo.AssertExpectations(t)
			} else {
				mockLockedRepo.AssertNotCalled(t, "DeleteBySongID", ctx, mockExec, 30, mock.Anything)
			}
			mockRepo.AssertExpectations(t)
			mockFavoriteRepo.AssertExpectations(t)
		})
	}
}

func TestDeleteSong_SavesDeletedState(t *testing.T) {
	// Given
	mockRepo := new(MockSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	tm := &passthroughTransactionManager{tx: mockExec}
	uc := NewSongUsecase(mockRepo, mockMasterCache, tm, mockExec)
	ctx := context.Background()

	song := &entity.Song{
		ID:        10,
		DisplayID: "S010",
		IsDeleted: false,
		Charts:    []*entity.Chart{},
	}
	mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S010").Return(song, nil).Once()
	mockRepo.On("Save", ctx, mockExec, mock.MatchedBy(func(saved *entity.Song) bool {
		return saved == song && saved.IsDeleted
	})).Return(nil).Once()

	// When
	err := uc.DeleteSong(ctx, "S010")

	// Then
	assert.NoError(t, err)
	assert.True(t, song.IsDeleted)
	mockRepo.AssertExpectations(t)
}

func TestRestoreSong_SavesRestoredState(t *testing.T) {
	// Given
	mockRepo := new(MockSongRepository)
	mockMasterCache := new(MockSongMasterProvider)
	mockExec := new(MockExecutor)
	tm := &passthroughTransactionManager{tx: mockExec}
	uc := NewSongUsecase(mockRepo, mockMasterCache, tm, mockExec)
	ctx := context.Background()

	song := &entity.Song{
		ID:        11,
		DisplayID: "S011",
		IsDeleted: true,
		Charts:    []*entity.Chart{},
	}
	mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S011").Return(song, nil).Once()
	mockRepo.On("Save", ctx, mockExec, mock.MatchedBy(func(saved *entity.Song) bool {
		return saved == song && !saved.IsDeleted
	})).Return(nil).Once()

	// When
	err := uc.RestoreSong(ctx, "S011")

	// Then
	assert.NoError(t, err)
	assert.False(t, song.IsDeleted)
	mockRepo.AssertExpectations(t)
}

func TestCreateSong_数値として扱えない公式IDは登録しない(t *testing.T) {
	uc := NewSongUsecase(nil, nil, nil, nil)
	for _, officialIdx := range []string{"", "OFF-1", "01234567890"} {
		t.Run(officialIdx, func(t *testing.T) {
			song, err := uc.CreateSong(context.Background(), &CreateSongInput{OfficialIdx: officialIdx})
			assert.ErrorIs(t, err, ErrInvalidSongInput)
			assert.Nil(t, song)
		})
	}
}

func TestCreateSong_不正なジャンルや譜面定数やノーツ数は入力不正エラーを返す(t *testing.T) {
	negativeNotes := -1
	tests := []struct {
		name    string
		input   *CreateSongInput
		wantErr error
	}{
		{
			name: "存在しないジャンル",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "UNKNOWN",
			},
			wantErr: ErrInvalidSongInput,
		},
		{
			name: "範囲外の譜面定数",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "ORIGINAL",
				Charts: []*CreateChartInput{{
					Difficulty: "MASTER",
					Const:      0,
				}},
			},
			wantErr: ErrInvalidSongInput,
		},
		{
			name: "下限をわずかに下回る譜面定数",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "ORIGINAL",
				Charts:      []*CreateChartInput{{Difficulty: "MASTER", Const: 0.9}},
			},
			wantErr: ErrInvalidSongInput,
		},
		{
			name: "上限をわずかに超える譜面定数",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "ORIGINAL",
				Charts:      []*CreateChartInput{{Difficulty: "MASTER", Const: 16.1}},
			},
			wantErr: ErrInvalidSongInput,
		},
		{
			name: "小数第2位を含む譜面定数",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "ORIGINAL",
				Charts:      []*CreateChartInput{{Difficulty: "MASTER", Const: 14.55}},
			},
			wantErr: ErrInvalidSongInput,
		},
		{
			name: "負のノーツ数",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "ORIGINAL",
				Charts: []*CreateChartInput{{
					Difficulty: "MASTER",
					Const:      14.5,
					Notes:      &negativeNotes,
				}},
			},
			wantErr: ErrInvalidSongInput,
		},
		{
			name: "存在しない難易度はinvalid_difficultyを維持する",
			input: &CreateSongInput{
				OfficialIdx: "123",
				Genre:       "ORIGINAL",
				Charts: []*CreateChartInput{{
					Difficulty: "UNKNOWN",
					Const:      14.5,
				}},
			},
			wantErr: ErrInvalidDifficulty,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockMasterCache := new(MockSongMasterProvider)
			mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{
				Genres: map[string]master.Genre{
					"ORIGINAL": {ID: 1, Name: "ORIGINAL"},
				},
				Difficulties: map[string]master.ChartDifficulty{
					"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
				},
			})
			uc := NewSongUsecase(nil, mockMasterCache, nil, nil)

			// When
			song, err := uc.CreateSong(context.Background(), tt.input)

			// Then
			assert.Nil(t, song)
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == ErrInvalidSongInput {
				assert.NotErrorIs(t, err, ErrInvalidDifficulty)
			}
		})
	}
}

func TestCreateSong_境界値の譜面定数とノーツ数は登録できる(t *testing.T) {
	tests := []struct {
		name string
		// Given
		constant float64
		notes    int
	}{
		{name: "譜面定数の下限とノーツ数0", constant: 1.0, notes: 0},
		{name: "譜面定数の上限", constant: 16.0, notes: 999999},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			mockRepo := new(MockSongRepository)
			mockMasterCache := new(MockSongMasterProvider)
			mockExec := new(MockExecutor)
			mockMasterCache.On("SongMasters").Return(&masterdata.SongMasters{
				Genres:       map[string]master.Genre{"ORIGINAL": {ID: 1, Name: "ORIGINAL"}},
				Difficulties: map[string]master.ChartDifficulty{"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4}},
			})
			var created *entity.Song
			mockRepo.On("Create", mock.Anything, mockExec, mock.Anything).
				Run(func(args mock.Arguments) { created = args.Get(2).(*entity.Song) }).
				Return(&entity.Song{}, nil)
			uc := NewSongUsecase(mockRepo, mockMasterCache, &passthroughTransactionManager{tx: mockExec}, mockExec)

			// When
			_, err := uc.CreateSong(context.Background(), &CreateSongInput{
				OfficialIdx: "123",
				Title:       "楽曲",
				Artist:      "アーティスト",
				Genre:       "ORIGINAL",
				Charts:      []*CreateChartInput{{Difficulty: "MASTER", Const: tt.constant, Notes: &tt.notes}},
			})

			// Then
			require.NoError(t, err)
			require.NotNil(t, created)
			require.Len(t, created.Charts, 1)
			assert.InDelta(t, tt.constant, created.Charts[0].Const.Float64(), 1e-9)
			require.NotNil(t, created.Charts[0].Notes)
			assert.Equal(t, tt.notes, int(*created.Charts[0].Notes))
		})
	}
}

func TestDeleteSong_未解禁登録が増えたらプレイヤーのロックからやり直す(t *testing.T) {
	ctx := t.Context()
	songs := new(MockSongRepository)
	locked := new(MockPlayerLockedSongRepository)
	exec := new(MockExecutor)
	tm := &passthroughTransactionManager{tx: exec}
	uc := NewSongUsecaseWithCascadeDelete(songs, nil, tm, exec, nil, locked, nil)
	const displayID = "song000000000001"

	mock.InOrder(
		locked.On("LockPlayersForSongDeletion", ctx, exec, displayID).Return([]int{1}, nil).Once(),
		songs.On("FindByDisplayIDForChange", ctx, exec, displayID).Return(&entity.Song{ID: 1}, nil).Once(),
		songs.On("Save", ctx, exec, mock.Anything).Return(nil).Once(),
		locked.On("DeleteBySongID", ctx, exec, 1, []int{1}).Return(repository.ErrSongDeletionPlayersChanged).Once(),
		locked.On("LockPlayersForSongDeletion", ctx, exec, displayID).Return([]int{1, 2}, nil).Once(),
		songs.On("FindByDisplayIDForChange", ctx, exec, displayID).Return(&entity.Song{ID: 1}, nil).Once(),
		songs.On("Save", ctx, exec, mock.Anything).Return(nil).Once(),
		locked.On("DeleteBySongID", ctx, exec, 1, []int{1, 2}).Return(nil).Once(),
	)

	require.NoError(t, uc.DeleteSong(ctx, displayID))
	songs.AssertExpectations(t)
	locked.AssertExpectations(t)
}
