package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// stubSongCatalogProvider は楽曲カタログの参照結果と再構築の呼び出し回数を制御します。
type stubSongCatalogProvider struct {
	catalog       *songcatalog.Catalog
	snapshotErr   error
	snapshotCount int
	refreshErr    error
	refreshCount  int
	// refreshCtxErr と refreshHasDeadline は、最後の Refresh に渡された ctx の状態です。
	refreshCtxErr      error
	refreshHasDeadline bool
	// onRefresh は Refresh の呼び出し時点の状態を検証するためのフックです。
	onRefresh func()
}

func (s *stubSongCatalogProvider) Snapshot(context.Context) (*songcatalog.Catalog, error) {
	s.snapshotCount++
	if s.snapshotErr != nil {
		return nil, s.snapshotErr
	}
	return s.catalog, nil
}

func (s *stubSongCatalogProvider) Refresh(ctx context.Context) error {
	s.refreshCount++
	if s.onRefresh != nil {
		s.onRefresh()
	}
	s.refreshCtxErr = ctx.Err()
	_, s.refreshHasDeadline = ctx.Deadline()
	return s.refreshErr
}

func TestRefreshSongCatalog(t *testing.T) {
	tests := []struct {
		name       string
		refreshErr error
	}{
		{name: "再構築に成功する", refreshErr: nil},
		{name: "再構築に失敗しても呼び出し元を止めない", refreshErr: errors.New("db down")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			catalog := &stubSongCatalogProvider{refreshErr: tt.refreshErr}
			// 保存後に応答前のリクエストが切断されても、再構築はキャンセルしない。
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			// When
			refreshSongCatalog(ctx, catalog)

			// Then
			assert.Equal(t, 1, catalog.refreshCount)
			assert.NoError(t, catalog.refreshCtxErr, "切断されたリクエストのキャンセルを引き継がない")
			assert.True(t, catalog.refreshHasDeadline, "再構築には上限時間を設ける")
		})
	}
}

func TestRefreshSongCatalog_カタログがない場合は何もしない(t *testing.T) {
	// When / Then
	assert.NotPanics(t, func() { refreshSongCatalog(context.Background(), nil) })
}

func TestSongUsecase_GetSongsUpdatedAt_公開中の楽曲カタログの更新時刻を返す(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, time.November, 13, 1, 2, 3, 0, time.UTC)
	catalog := &stubSongCatalogProvider{catalog: songcatalog.New(3, nil, nil, &updatedAt)}
	mockRepo := new(MockSongRepository)
	uc := NewSongUsecaseWithCascadeDelete(mockRepo, nil, nil, nil, nil, nil, catalog)

	// When
	result, err := uc.GetSongsUpdatedAt(context.Background())

	// Then
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.UpdatedAt)
	assert.Equal(t, updatedAt, *result.UpdatedAt)
	assert.Equal(t, uint64(3), result.Revision)
	// DBへ問い合わせないこと
	mockRepo.AssertNotCalled(t, "FindLatestUpdatedAt")
}

func TestSongUsecase_GetSongsUpdatedAt_カタログを構築できない場合はエラーを返す(t *testing.T) {
	// Given
	catalog := &stubSongCatalogProvider{snapshotErr: repository.ErrRepositoryOperationFailed}
	uc := NewSongUsecaseWithCascadeDelete(new(MockSongRepository), nil, nil, nil, nil, nil, catalog)

	// When
	result, err := uc.GetSongsUpdatedAt(context.Background())

	// Then
	assert.ErrorIs(t, err, repository.ErrRepositoryOperationFailed)
	assert.Nil(t, result)
}

// newUserUsecaseWithSongCatalogForTest は未プレイ補完に楽曲カタログを使う UserUsecase を作ります。
func newUserUsecaseWithSongCatalogForTest(
	userRepo repository.UserRepository,
	playerRepo repository.PlayerRepository,
	playerRecordRepo repository.PlayerRecordRepository,
	worldsendRecordRepo repository.WorldsendRecordRepository,
	masterProvider userMasterProvider,
	songs []*entity.Song,
	worldsendSongs []*entity.WorldsendSongWithChart,
) UserUsecase {
	return NewUserUsecase(
		nil, userRepo, playerRepo, playerRecordRepo, worldsendRecordRepo,
		nil, nil, masterProvider, nil, nil, nil, nil,
		&stubSongCatalogProvider{catalog: songcatalog.New(1, songs, worldsendSongs, nil)},
		nil, nil, nil, nil,
	)
}

func TestSongUsecase_DeleteSong_保存成功後だけ楽曲カタログを再構築する(t *testing.T) {
	tests := []struct {
		name             string
		saveErr          error
		wantRefreshCount int
	}{
		{name: "保存に成功すると応答前に再構築する", saveErr: nil, wantRefreshCount: 1},
		{name: "保存に失敗すると再構築しない", saveErr: repository.ErrRepositoryOperationFailed, wantRefreshCount: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ctx := context.Background()
			mockRepo := new(MockSongRepository)
			mockExec := new(MockExecutor)
			catalog := &stubSongCatalogProvider{}
			uc := NewSongUsecaseWithCascadeDelete(mockRepo, nil, &passthroughTransactionManager{tx: mockExec}, mockExec, nil, nil, catalog)
			song := &entity.Song{ID: 1, DisplayID: "S001", Charts: []*entity.Chart{}}
			mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S001").Return(song, nil).Once()
			mockRepo.On("Save", ctx, mockExec, song).Return(tt.saveErr).Once()

			// When
			err := uc.DeleteSong(ctx, "S001")

			// Then
			assert.ErrorIs(t, err, tt.saveErr)
			assert.Equal(t, tt.wantRefreshCount, catalog.refreshCount)
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestSongUsecase_保存成功後に再構築が失敗しても保存結果は成功として返す(t *testing.T) {
	// Given
	ctx := context.Background()
	mockRepo := new(MockSongRepository)
	mockExec := new(MockExecutor)
	catalog := &stubSongCatalogProvider{refreshErr: repository.ErrRepositoryOperationFailed}
	uc := NewSongUsecaseWithCascadeDelete(mockRepo, nil, &passthroughTransactionManager{tx: mockExec}, mockExec, nil, nil, catalog)
	song := &entity.Song{ID: 1, DisplayID: "S001", IsDeleted: true, Charts: []*entity.Chart{}}
	mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "S001").Return(song, nil).Once()
	mockRepo.On("Save", ctx, mockExec, song).Return(nil).Once()

	// When
	err := uc.RestoreSong(ctx, "S001")

	// Then
	assert.NoError(t, err)
	assert.Equal(t, 1, catalog.refreshCount)
}

func TestWorldsendUsecase_DeleteWorldsendSong_保存成功後だけ楽曲カタログを再構築する(t *testing.T) {
	tests := []struct {
		name             string
		saveErr          error
		wantRefreshCount int
	}{
		{name: "保存に成功すると応答前に再構築する", saveErr: nil, wantRefreshCount: 1},
		{name: "保存に失敗すると再構築しない", saveErr: repository.ErrRepositoryOperationFailed, wantRefreshCount: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ctx := context.Background()
			mockRepo := new(MockWorldsendChartRepository)
			mockExec := new(MockExecutor)
			catalog := &stubSongCatalogProvider{}
			uc := NewWorldsendUsecase(mockRepo, &passthroughTransactionManager{tx: mockExec}, mockExec, catalog)
			songWithChart := &entity.WorldsendSongWithChart{Song: &entity.Song{ID: 1, DisplayID: "W001", Charts: []*entity.Chart{}}}
			mockRepo.On("FindByDisplayIDForChange", ctx, mockExec, "W001").Return(songWithChart, nil).Once()
			mockRepo.On("SaveSong", ctx, mockExec, songWithChart.Song).Return(tt.saveErr).Once()

			// When
			err := uc.DeleteWorldsendSong(ctx, "W001")

			// Then
			assert.ErrorIs(t, err, tt.saveErr)
			assert.Equal(t, tt.wantRefreshCount, catalog.refreshCount)
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestSongBatchJobUsecase_同期に成功した場合だけ楽曲カタログを再構築する(t *testing.T) {
	tests := []struct {
		name             string
		runner           *fakeSongBatchRunner
		wantRefreshCount int
	}{
		{name: "成功", runner: &fakeSongBatchRunner{}, wantRefreshCount: 1},
		{name: "失敗", runner: &fakeSongBatchRunner{err: errors.New("sync failed")}, wantRefreshCount: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			catalog := &stubSongCatalogProvider{}
			uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{acquired: true}, newFakeSongBatchJobRepository(), tt.runner)
			uc.songCatalog = catalog

			// When
			_, _ = uc.RunFromCLI(context.Background(), songbatch.NewRunRequest(false, false))

			// Then
			assert.Equal(t, tt.wantRefreshCount, catalog.refreshCount)
		})
	}
}

func TestSongUsecase_GetSongsUpdatedAt_カタログを持たない構成では内部エラーを返す(t *testing.T) {
	// Given
	uc := NewSongUsecase(new(MockSongRepository), nil, nil, nil)

	// When
	result, err := uc.GetSongsUpdatedAt(context.Background())

	// Then
	assert.ErrorIs(t, err, ErrInternalError)
	assert.Nil(t, result)
}

func TestSongBatchJobUsecase_キャッシュ反映後にジョブの完了を記録する(t *testing.T) {
	tests := []struct {
		name       string
		refreshErr error
	}{
		{name: "再構築に成功した場合", refreshErr: nil},
		{name: "再構築に失敗してもDB同期は成功として記録する", refreshErr: repository.ErrRepositoryOperationFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := newFakeSongBatchJobRepository()
			catalog := &stubSongCatalogProvider{refreshErr: tt.refreshErr}
			var statusAtRefresh entity.SongBatchJobStatus
			catalog.onRefresh = func() {
				job := repo.only(t)
				statusAtRefresh = job.Status()
			}
			uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{acquired: true}, repo, &fakeSongBatchRunner{})
			uc.songCatalog = catalog

			// When
			_, err := uc.RunFromCLI(context.Background(), songbatch.NewRunRequest(false, false))

			// Then: 管理画面が完了を検知した時点で、キャッシュの反映を試み終えている
			require.NoError(t, err)
			assert.Equal(t, entity.SongBatchJobStatusRunning, statusAtRefresh)
			job := repo.only(t)
			assert.Equal(t, entity.SongBatchJobStatusSucceeded, job.Status())
		})
	}
}

func TestPublicSongLists_公開中の同じカタログ世代を返す(t *testing.T) {
	ctx := context.Background()
	updatedAt := time.Date(2026, time.November, 13, 1, 2, 3, 0, time.UTC)
	active := &entity.Song{ID: 1, DisplayID: "public"}
	deleted := &entity.Song{ID: 2, DisplayID: "deleted", IsDeleted: true}
	worldsend := &entity.WorldsendSongWithChart{Song: &entity.Song{ID: 3, DisplayID: "worldsend"}}
	worldsendDeleted := &entity.WorldsendSongWithChart{Song: &entity.Song{ID: 4, DisplayID: "worldsend-deleted", IsDeleted: true}}
	catalog := &stubSongCatalogProvider{catalog: songcatalog.New(3, []*entity.Song{deleted, active}, []*entity.WorldsendSongWithChart{worldsendDeleted, worldsend}, &updatedAt)}
	songs := &songUsecaseImpl{songCatalog: catalog}
	worldsendSongs := NewWorldsendUsecase(nil, nil, nil, catalog)

	standard, err := songs.GetAllSongsExcludingWorldsend(ctx, true, nil)
	require.NoError(t, err)
	require.Len(t, standard, 1)
	assert.Equal(t, active.DisplayID, standard[0].DisplayID)

	worldsendList, err := worldsendSongs.GetAllWorldsendSongs(ctx, false, nil)
	require.NoError(t, err)
	require.Len(t, worldsendList, 1)
	assert.Equal(t, worldsend.Song.DisplayID, worldsendList[0].Song.DisplayID)

	meta, err := songs.GetSongsUpdatedAt(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(3), meta.Revision)
	assert.Equal(t, &updatedAt, meta.UpdatedAt)
}

func TestUserUsecase_単曲レコード取得は楽曲カタログから参照しDBを叩かない(t *testing.T) {
	// Given: songRepo と worldsendChartRepo が未設定でも、楽曲カタログから単曲レコードを補完できる
	ctx := context.Background()
	playerID := 10
	user := testUser(t, 1, "testuser")
	user.PlayerID = &playerID
	song := &entity.Song{
		ID:        20,
		DisplayID: "0123456789abcdef",
		Title:     "カタログ通常曲",
		Charts:    []*entity.Chart{{ID: 101, SongID: 20, DifficultyID: entity.DifficultyIDMaster}},
	}
	worldsend := &entity.WorldsendSongWithChart{
		Song:  &entity.Song{ID: 30, DisplayID: "fedcba9876543210", Title: "カタログWE曲", IsWorldsend: true},
		Chart: &entity.WorldsendChart{ID: 201, SongID: 30},
	}
	mockSongRepo := new(MockSongRepository)
	mockWorldsendRepo := new(MockWorldsendChartRepository)
	uc := NewUserUsecase(
		nil,
		&stubUserRepository{user: user},
		&stubPlayerRepository{},
		&stubPlayerRecordRepository{},
		&stubWorldsendRecordRepository{},
		mockSongRepo,
		mockWorldsendRepo,
		nil,
		nil,
		nil,
		nil,
		nil,
		&stubSongCatalogProvider{catalog: songcatalog.New(1, []*entity.Song{song}, []*entity.WorldsendSongWithChart{worldsend}, nil)},
		nil,
		nil,
		nil,
		nil,
	)

	// When
	standardOut, err := uc.GetUserSongRecord(ctx, "testuser", nil, song.DisplayID, "")
	require.NoError(t, err)
	worldsendOut, err := uc.GetUserWorldsendSongRecord(ctx, "testuser", nil, worldsend.Song.DisplayID)
	require.NoError(t, err)

	// Then
	require.Len(t, standardOut.Standard, 1)
	require.NotNil(t, standardOut.Standard[0].Song)
	assert.Equal(t, song.DisplayID, standardOut.Standard[0].Song.DisplayID)
	assert.False(t, standardOut.Standard[0].IsPlayed)
	require.NotNil(t, worldsendOut.Worldsend)
	assert.Equal(t, worldsend.Song.DisplayID, worldsendOut.Worldsend.ID)
	assert.False(t, worldsendOut.Worldsend.IsPlayed)
	mockSongRepo.AssertNotCalled(t, "FindByDisplayID", mock.Anything, mock.Anything, mock.Anything)
	mockWorldsendRepo.AssertNotCalled(t, "FindByDisplayID", mock.Anything, mock.Anything, mock.Anything)
}
