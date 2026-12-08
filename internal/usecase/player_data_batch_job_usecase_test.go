package usecase

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakePlayerDataBatchJobRepository struct {
	beforeSave          func()
	lastSaveHasDeadline bool
	mu                  sync.Mutex
	jobs                map[uuid.UUID]entity.PlayerDataBatchJob
	limit               int
	saveErr             error
}

func newFakePlayerDataBatchJobRepository(jobs ...*entity.PlayerDataBatchJob) *fakePlayerDataBatchJobRepository {
	repo := &fakePlayerDataBatchJobRepository{jobs: make(map[uuid.UUID]entity.PlayerDataBatchJob)}
	for _, job := range jobs {
		repo.jobs[job.ID()] = *job
	}
	return repo
}

func (r *fakePlayerDataBatchJobRepository) Save(ctx context.Context, job *entity.PlayerDataBatchJob) error {
	if r.beforeSave != nil {
		r.beforeSave()
	}
	_, r.lastSaveHasDeadline = ctx.Deadline()
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.jobs[job.ID()] = *job
	return nil
}

func (r *fakePlayerDataBatchJobRepository) FindByID(_ context.Context, id uuid.UUID) (*entity.PlayerDataBatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return nil, repository.ErrPlayerDataBatchJobNotFound
	}
	return &job, nil
}

func (r *fakePlayerDataBatchJobRepository) FindRunning(context.Context) ([]*entity.PlayerDataBatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var running []*entity.PlayerDataBatchJob
	for _, job := range r.jobs {
		if job.IsRunning() {
			running = append(running, &job)
		}
	}
	return running, nil
}

func (r *fakePlayerDataBatchJobRepository) ListRecent(_ context.Context, limit int) ([]*entity.PlayerDataBatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limit = limit
	jobs := make([]*entity.PlayerDataBatchJob, 0, len(r.jobs))
	for _, job := range r.jobs {
		jobs = append(jobs, &job)
	}
	return jobs, nil
}

func (r *fakePlayerDataBatchJobRepository) only(t *testing.T) entity.PlayerDataBatchJob {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.Len(t, r.jobs, 1)
	for _, job := range r.jobs {
		return job
	}
	return entity.PlayerDataBatchJob{}
}

type fakePlayerDataBatchRunner struct {
	started chan context.Context
	proceed <-chan struct{}
	err     error
	cancel  context.CancelFunc
	called  bool
}

func (r *fakePlayerDataBatchRunner) Execute(ctx context.Context) (PlayerDataBatchResult, error) {
	r.called = true
	if r.started != nil {
		r.started <- ctx
		<-r.proceed
		if err := ctx.Err(); err != nil {
			return PlayerDataBatchResult{}, err
		}
	}
	if r.cancel != nil {
		// err がある場合は、キャンセルと同時に別のエラーも返すケースを再現します。
		r.cancel()
		if r.err != nil {
			return PlayerDataBatchResult{}, r.err
		}
		return PlayerDataBatchResult{}, ctx.Err()
	}
	return PlayerDataBatchResult{}, r.err
}

var playerDataBatchJobNow = time.Date(2026, 9, 28, 3, 0, 0, 0, time.UTC)

func newPlayerDataBatchRequester(t *testing.T) entity.PlayerDataBatchJobRequester {
	t.Helper()
	return entity.PlayerDataBatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}
}

func newTestPlayerDataBatchJobUsecase(
	backgroundCtx context.Context,
	lockProvider *fakeSongBatchLockProvider,
	repo *fakePlayerDataBatchJobRepository,
	runner *fakePlayerDataBatchRunner,
) *PlayerDataBatchJobUsecase {
	uc := NewPlayerDataBatchJobUsecase(backgroundCtx, lockProvider, repo, runner)
	uc.now = func() time.Time { return playerDataBatchJobNow }
	return uc
}

func TestPlayerDataBatchJobUsecase_RunFromCLI(t *testing.T) {
	tests := []struct {
		name            string
		runner          *fakePlayerDataBatchRunner
		cancelDuringRun bool
		wantErr         bool
		expectedStatus  entity.PlayerDataBatchJobStatus
		expectedMessage string
	}{
		{
			name:           "成功した場合は成功を記録する",
			runner:         &fakePlayerDataBatchRunner{},
			expectedStatus: entity.PlayerDataBatchJobStatusSucceeded,
		},
		{
			name:            "失敗した場合は失敗理由を記録してエラーを返す",
			runner:          &fakePlayerDataBatchRunner{err: errors.New("update player: deadlock")},
			wantErr:         true,
			expectedStatus:  entity.PlayerDataBatchJobStatusFailed,
			expectedMessage: "update player: deadlock",
		},
		{
			name:            "実行中にキャンセルされた場合は中断を記録する",
			runner:          &fakePlayerDataBatchRunner{},
			cancelDuringRun: true,
			wantErr:         true,
			expectedStatus:  entity.PlayerDataBatchJobStatusInterrupted,
			expectedMessage: context.Canceled.Error(),
		},
		{
			name:            "キャンセルと同時に別のエラーで失敗した場合もエラー内容を中断の理由として残す",
			runner:          &fakePlayerDataBatchRunner{err: errors.New("update player: connection reset")},
			cancelDuringRun: true,
			wantErr:         true,
			expectedStatus:  entity.PlayerDataBatchJobStatusInterrupted,
			expectedMessage: "update player: connection reset",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			if tt.cancelDuringRun {
				tt.runner.cancel = cancel
			}
			lockProvider := &fakeSongBatchLockProvider{acquired: true}
			repo := newFakePlayerDataBatchJobRepository()
			uc := newTestPlayerDataBatchJobUsecase(context.Background(), lockProvider, repo, tt.runner)

			// When
			acquired, err := uc.RunFromCLI(ctx)

			// Then
			assert.True(t, acquired)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, []string{info.PlayerDataBatchLockName}, lockProvider.names)
			assert.True(t, lockProvider.lock.released)
			job := repo.only(t)
			assert.Equal(t, entity.PlayerDataBatchJobTriggerCLI, job.Trigger())
			assert.Equal(t, tt.expectedStatus, job.Status())
			assert.Equal(t, tt.expectedMessage, job.ErrorMessage())
		})
	}
}

func TestPlayerDataBatchJobUsecase_RunFromCLI_本処理が成功しても終了状態の保存エラーを返す(t *testing.T) {
	// Given
	ctx := context.Background()
	repo := newFakePlayerDataBatchJobRepository()
	runner := &fakePlayerDataBatchRunner{}
	locks := &fakeSongBatchLockProvider{acquired: true}
	saveErr := errors.New("database unavailable")
	repo.beforeSave = func() {
		if runner.called {
			repo.saveErr = saveErr
		}
	}
	uc := newTestPlayerDataBatchJobUsecase(ctx, locks, repo, runner)

	// When
	acquired, err := uc.RunFromCLI(ctx)

	// Then
	assert.True(t, acquired)
	assert.True(t, runner.called)
	assert.ErrorIs(t, err, saveErr)
	job := repo.only(t)
	assert.True(t, job.IsRunning())
	assert.True(t, locks.lock.released)
}

func TestPlayerDataBatchJobUsecase_RunFromCLI_ロックを取得できない場合は実行しない(t *testing.T) {
	// Given
	runner := &fakePlayerDataBatchRunner{}
	repo := newFakePlayerDataBatchJobRepository()
	uc := newTestPlayerDataBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, runner)

	// When
	acquired, err := uc.RunFromCLI(context.Background())

	// Then
	assert.False(t, acquired)
	assert.NoError(t, err)
	assert.False(t, runner.called)
	assert.Empty(t, repo.jobs)
}

func TestPlayerDataBatchJobUsecase_ロック取得後に取り残された実行中ジョブを中断扱いにする(t *testing.T) {
	// Given
	orphan := entity.StartPlayerDataBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobNow.Add(-time.Hour))
	repo := newFakePlayerDataBatchJobRepository(orphan)
	uc := newTestPlayerDataBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{acquired: true}, repo, &fakePlayerDataBatchRunner{})

	// When
	_, err := uc.RunFromCLI(context.Background())

	// Then
	require.NoError(t, err)
	found, err := repo.FindByID(context.Background(), orphan.ID())
	require.NoError(t, err)
	assert.Equal(t, entity.PlayerDataBatchJobStatusInterrupted, found.Status())
	require.NotNil(t, found.FinishedAt())
	assert.Equal(t, playerDataBatchJobNow, *found.FinishedAt())
}

func TestPlayerDataBatchJobUsecase_ジョブを記録できない場合はロックを解放して実行しない(t *testing.T) {
	// Given
	lockProvider := &fakeSongBatchLockProvider{acquired: true}
	repo := newFakePlayerDataBatchJobRepository()
	repo.saveErr = errors.New("db down")
	runner := &fakePlayerDataBatchRunner{}
	uc := newTestPlayerDataBatchJobUsecase(context.Background(), lockProvider, repo, runner)

	// When
	acquired, err := uc.RunFromCLI(context.Background())

	// Then
	assert.False(t, acquired)
	assert.Error(t, err)
	assert.True(t, lockProvider.lock.released)
	assert.False(t, runner.called)
}

func TestPlayerDataBatchJobUsecase_StartFromAdmin(t *testing.T) {
	// Given
	lockProvider := &fakeSongBatchLockProvider{acquired: true}
	repo := newFakePlayerDataBatchJobRepository()
	runner := &fakePlayerDataBatchRunner{}
	uc := newTestPlayerDataBatchJobUsecase(context.Background(), lockProvider, repo, runner)

	// When
	requester := newPlayerDataBatchRequester(t)
	job, err := uc.StartFromAdmin(context.Background(), requester)
	uc.Wait()

	// Then
	require.NoError(t, err)
	assert.Equal(t, entity.PlayerDataBatchJobStatusRunning, job.Status())
	assert.Equal(t, &requester, job.Requester())
	assert.True(t, runner.called)
	assert.True(t, lockProvider.lock.released)
	saved, err := repo.FindByID(context.Background(), job.ID())
	require.NoError(t, err)
	assert.Equal(t, entity.PlayerDataBatchJobTriggerAdmin, saved.Trigger())
	assert.Equal(t, entity.PlayerDataBatchJobStatusSucceeded, saved.Status())
}

func TestPlayerDataBatchJobUsecase_StartFromAdmin_実行中の場合は受け付けない(t *testing.T) {
	// Given
	runner := &fakePlayerDataBatchRunner{}
	repo := newFakePlayerDataBatchJobRepository()
	uc := newTestPlayerDataBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, runner)

	// When
	requester := newPlayerDataBatchRequester(t)
	_, err := uc.StartFromAdmin(context.Background(), requester)
	uc.Wait()

	// Then
	assert.ErrorIs(t, err, ErrPlayerDataBatchAlreadyRunning)
	assert.False(t, runner.called)
	assert.Empty(t, repo.jobs)
}

func TestPlayerDataBatchJobUsecase_StartFromAdmin_リクエストがキャンセルされても実行を続ける(t *testing.T) {
	for _, shutdown := range []bool{false, true} {
		name := "リクエスト切断では継続"
		if shutdown {
			name = "サーバー停止では中断"
		}
		t.Run(name, func(t *testing.T) {
			requestCtx, cancelRequest := context.WithCancel(context.Background())
			defer cancelRequest()
			backgroundCtx, cancelBackground := context.WithCancel(context.Background())
			defer cancelBackground()
			repo := newFakePlayerDataBatchJobRepository()
			started := make(chan context.Context, 1)
			proceed := make(chan struct{})
			var once sync.Once
			resume := func() { once.Do(func() { close(proceed) }) }
			defer resume()
			runner := &fakePlayerDataBatchRunner{started: started, proceed: proceed}
			locks := &fakeSongBatchLockProvider{acquired: true}
			uc := newTestPlayerDataBatchJobUsecase(backgroundCtx, locks, repo, runner)
			job, err := uc.StartFromAdmin(requestCtx, newPlayerDataBatchRequester(t))
			require.NoError(t, err)
			var executionCtx context.Context
			select {
			case executionCtx = <-started:
			case <-time.After(5 * time.Second):
				require.FailNow(t, "ジョブが開始しません")
			}
			cancelRequest()
			assert.NoError(t, executionCtx.Err(), "HTTPリクエストの寿命から切り離す")
			if shutdown {
				cancelBackground()
				assert.ErrorIs(t, executionCtx.Err(), context.Canceled)
			}
			resume()
			uc.Wait()
			saved, err := repo.FindByID(context.Background(), job.ID())
			require.NoError(t, err)
			expected := entity.PlayerDataBatchJobStatusSucceeded
			if shutdown {
				expected = entity.PlayerDataBatchJobStatusInterrupted
			}
			assert.Equal(t, expected, saved.Status())
			assert.True(t, locks.lock.released, "停止後もロックを解放する")
			assert.True(t, repo.lastSaveHasDeadline, "後処理のI/Oに期限を設定する")
			assert.True(t, locks.lock.releaseHasDeadline, "ロック解放にも期限を設定する")
		})
	}
}

func TestPlayerDataBatchJobUsecase_StartFromAdmin_停止処理後は受け付けない(t *testing.T) {
	tests := []struct {
		name  string
		setup func(uc *PlayerDataBatchJobUsecase, cancel context.CancelFunc)
	}{
		{name: "停止シグナルを受けた後は受け付けない", setup: func(_ *PlayerDataBatchJobUsecase, cancel context.CancelFunc) { cancel() }},
		{name: "完了待ちを始めた後は受け付けない", setup: func(uc *PlayerDataBatchJobUsecase, _ context.CancelFunc) { uc.Wait() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			backgroundCtx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			lockProvider := &fakeSongBatchLockProvider{acquired: true}
			runner := &fakePlayerDataBatchRunner{}
			uc := newTestPlayerDataBatchJobUsecase(backgroundCtx, lockProvider, newFakePlayerDataBatchJobRepository(), runner)
			tt.setup(uc, cancel)

			// When
			requester := newPlayerDataBatchRequester(t)
			_, err := uc.StartFromAdmin(context.Background(), requester)

			// Then
			assert.ErrorIs(t, err, ErrPlayerDataBatchUnavailable)
			assert.Empty(t, lockProvider.names)
			assert.False(t, runner.called)
		})
	}
}

func TestPlayerDataBatchJobUsecase_List(t *testing.T) {
	// Given
	job := entity.StartPlayerDataBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobNow)
	repo := newFakePlayerDataBatchJobRepository(job)
	uc := newTestPlayerDataBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, &fakePlayerDataBatchRunner{})

	// When
	jobs, err := uc.List(context.Background())

	// Then
	require.NoError(t, err)
	assert.Len(t, jobs, 1)
	assert.Equal(t, info.PlayerDataBatchJobHistoryLimit, repo.limit)
}

func TestPlayerDataBatchJobUsecase_Get(t *testing.T) {
	job := entity.StartPlayerDataBatchJobFromCLI(uuid.NewV4(), playerDataBatchJobNow)
	tests := []struct {
		name        string
		id          string
		expectedErr error
	}{
		{name: "存在するジョブを返す", id: job.ID().String()},
		{name: "UUIDでないIDはエラー", id: "0199", expectedErr: ErrInvalidPlayerDataBatchJobID},
		{name: "存在しないジョブはエラー", id: uuid.NewV4().String(), expectedErr: repository.ErrPlayerDataBatchJobNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := newFakePlayerDataBatchJobRepository(job)
			uc := newTestPlayerDataBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, &fakePlayerDataBatchRunner{})

			// When
			found, err := uc.Get(context.Background(), tt.id)

			// Then
			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, job.ID(), found.ID())
		})
	}
}
