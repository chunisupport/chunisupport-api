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
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSongBatchLock struct {
	released           bool
	releaseHasDeadline bool
}

func (l *fakeSongBatchLock) Release(ctx context.Context) error {
	_, l.releaseHasDeadline = ctx.Deadline()
	if err := ctx.Err(); err != nil {
		return err
	}
	l.released = true
	return nil
}

type fakeSongBatchLockProvider struct {
	acquired bool
	lock     *fakeSongBatchLock
	names    []string
}

func (p *fakeSongBatchLockProvider) TryAcquire(_ context.Context, name string) (repository.BatchLock, bool, error) {
	p.names = append(p.names, name)
	if !p.acquired {
		return nil, false, nil
	}
	p.lock = &fakeSongBatchLock{}
	return p.lock, true, nil
}

type fakeSongBatchJobRepository struct {
	beforeSave          func()
	lastSaveHasDeadline bool
	mu                  sync.Mutex
	jobs                map[uuid.UUID]entity.SongBatchJob
	limit               int
	saveErr             error
}

func newFakeSongBatchJobRepository(jobs ...*entity.SongBatchJob) *fakeSongBatchJobRepository {
	repo := &fakeSongBatchJobRepository{jobs: make(map[uuid.UUID]entity.SongBatchJob)}
	for _, job := range jobs {
		repo.jobs[job.ID()] = *job
	}
	return repo
}

func (r *fakeSongBatchJobRepository) Save(ctx context.Context, job *entity.SongBatchJob) error {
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

func (r *fakeSongBatchJobRepository) FindByID(_ context.Context, id uuid.UUID) (*entity.SongBatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return nil, repository.ErrSongBatchJobNotFound
	}
	return &job, nil
}

func (r *fakeSongBatchJobRepository) FindRunning(context.Context) ([]*entity.SongBatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var running []*entity.SongBatchJob
	for _, job := range r.jobs {
		if job.IsRunning() {
			running = append(running, &job)
		}
	}
	return running, nil
}

func (r *fakeSongBatchJobRepository) ListRecent(_ context.Context, limit int) ([]*entity.SongBatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limit = limit
	jobs := make([]*entity.SongBatchJob, 0, len(r.jobs))
	for _, job := range r.jobs {
		jobs = append(jobs, &job)
	}
	return jobs, nil
}

func (r *fakeSongBatchJobRepository) only(t *testing.T) entity.SongBatchJob {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.Len(t, r.jobs, 1)
	for _, job := range r.jobs {
		return job
	}
	return entity.SongBatchJob{}
}

type fakeSongBatchRunner struct {
	started    chan context.Context
	proceed    <-chan struct{}
	result     SongBatchResult
	err        error
	panicValue any
	cancel     context.CancelFunc
	called     bool
	request    songbatch.RunRequest
}

func (r *fakeSongBatchRunner) Execute(ctx context.Context, req songbatch.RunRequest) (SongBatchResult, error) {
	r.called = true
	if r.panicValue != nil {
		panic(r.panicValue)
	}
	if r.started != nil {
		r.started <- ctx
		<-r.proceed
		if err := ctx.Err(); err != nil {
			return SongBatchResult{}, err
		}
	}
	r.request = req
	if r.cancel != nil {
		r.cancel()
		return r.result, ctx.Err()
	}
	return r.result, r.err
}

type fakeOverpowerDenominatorInvalidator struct {
	invalidated bool
}

func (f *fakeOverpowerDenominatorInvalidator) Snapshot(context.Context) (*repository.OverpowerDenominatorSnapshot, error) {
	return nil, nil
}

func (f *fakeOverpowerDenominatorInvalidator) Invalidate(context.Context) {
	f.invalidated = true
}

var songBatchJobNow = time.Date(2026, 9, 26, 3, 0, 0, 0, time.UTC)

func newTestSongBatchJobUsecase(
	backgroundCtx context.Context,
	lockProvider *fakeSongBatchLockProvider,
	repo *fakeSongBatchJobRepository,
	runner *fakeSongBatchRunner,
	denominator *fakeOverpowerDenominatorInvalidator,
) *SongBatchJobUsecase {
	// 型付き nil をインターフェースへ渡すと非 nil 扱いになるため、未指定時は nil インターフェースにする
	var denominatorProvider repository.OverpowerDenominatorProvider
	if denominator != nil {
		denominatorProvider = denominator
	}
	uc := NewSongBatchJobUsecase(backgroundCtx, lockProvider, repo, runner, denominatorProvider, nil)
	uc.now = func() time.Time { return songBatchJobNow }
	return uc
}

func TestSongBatchJobUsecase_RunFromCLI(t *testing.T) {
	tests := []struct {
		name                string
		runner              *fakeSongBatchRunner
		cancelDuringRun     bool
		wantErr             bool
		expectedStatus      entity.SongBatchJobStatus
		expectedWarnings    int
		expectedMessage     string
		expectedInvalidated bool
	}{
		{
			name:                "成功した場合は成功を記録してOVER POWER分母を無効化する",
			runner:              &fakeSongBatchRunner{},
			expectedStatus:      entity.SongBatchJobStatusSucceeded,
			expectedInvalidated: true,
		},
		{
			name:                "補完データソースを除外した場合は警告付き成功を記録する",
			runner:              &fakeSongBatchRunner{result: SongBatchResult{WarningCount: 2}},
			expectedStatus:      entity.SongBatchJobStatusSucceededWithWarnings,
			expectedWarnings:    2,
			expectedInvalidated: true,
		},
		{
			name:             "失敗した場合は失敗理由を記録してエラーを返す",
			runner:           &fakeSongBatchRunner{result: SongBatchResult{WarningCount: 1}, err: errors.New("required datasource official failed")},
			wantErr:          true,
			expectedStatus:   entity.SongBatchJobStatusFailed,
			expectedWarnings: 1,
			expectedMessage:  "required datasource official failed",
		},
		{
			name:             "実行中にキャンセルされた場合は中断までの警告件数とともに中断を記録する",
			runner:           &fakeSongBatchRunner{result: SongBatchResult{WarningCount: 1}},
			cancelDuringRun:  true,
			wantErr:          true,
			expectedStatus:   entity.SongBatchJobStatusInterrupted,
			expectedWarnings: 1,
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
			repo := newFakeSongBatchJobRepository()
			denominator := &fakeOverpowerDenominatorInvalidator{}
			uc := newTestSongBatchJobUsecase(context.Background(), lockProvider, repo, tt.runner, denominator)
			req := songbatch.NewRunRequest(false, true)

			// When
			acquired, err := uc.RunFromCLI(ctx, req)

			// Then
			assert.True(t, acquired)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, req, tt.runner.request)
			assert.Equal(t, []string{info.SongBatchLockName}, lockProvider.names)
			assert.True(t, lockProvider.lock.released)
			job := repo.only(t)
			assert.Equal(t, entity.SongBatchJobTriggerCLI, job.Trigger())
			assert.Equal(t, tt.expectedStatus, job.Status())
			assert.Equal(t, tt.expectedWarnings, job.WarningCount())
			assert.Equal(t, tt.expectedMessage, job.ErrorMessage())
			assert.Equal(t, tt.expectedInvalidated, denominator.invalidated)
		})
	}
}

func TestSongBatchJobUsecase_RunFromCLI_ロックを取得できない場合は実行しない(t *testing.T) {
	// Given
	runner := &fakeSongBatchRunner{}
	repo := newFakeSongBatchJobRepository()
	uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, runner, nil)

	// When
	acquired, err := uc.RunFromCLI(context.Background(), songbatch.NewRunRequest(false, false))

	// Then
	assert.False(t, acquired)
	assert.NoError(t, err)
	assert.False(t, runner.called)
	assert.Empty(t, repo.jobs)
}

func TestSongBatchJobUsecase_RunFromCLI_本処理のpanicを失敗として記録してロックを解放する(t *testing.T) {
	// Given
	lockProvider := &fakeSongBatchLockProvider{acquired: true}
	repo := newFakeSongBatchJobRepository()
	runner := &fakeSongBatchRunner{panicValue: "unexpected source data"}
	uc := newTestSongBatchJobUsecase(context.Background(), lockProvider, repo, runner, nil)

	// When
	acquired, err := uc.RunFromCLI(context.Background(), songbatch.NewRunRequest(false, false))

	// Then
	assert.True(t, acquired)
	assert.Error(t, err)
	assert.True(t, lockProvider.lock.released)
	job := repo.only(t)
	assert.Equal(t, entity.SongBatchJobStatusFailed, job.Status())
	assert.Contains(t, job.ErrorMessage(), "panic")
}

func TestSongBatchJobUsecase_ロック取得後に取り残された実行中ジョブを中断扱いにする(t *testing.T) {
	// Given
	orphan := entity.StartSongBatchJobFromCLI(uuid.NewV4(), songbatch.NewRunRequest(true, false), songBatchJobNow.Add(-time.Hour))
	repo := newFakeSongBatchJobRepository(orphan)
	uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{acquired: true}, repo, &fakeSongBatchRunner{}, nil)

	// When
	_, err := uc.RunFromCLI(context.Background(), songbatch.NewRunRequest(false, false))

	// Then
	require.NoError(t, err)
	found, err := repo.FindByID(context.Background(), orphan.ID())
	require.NoError(t, err)
	assert.Equal(t, entity.SongBatchJobStatusInterrupted, found.Status())
	require.NotNil(t, found.FinishedAt())
	assert.Equal(t, songBatchJobNow, *found.FinishedAt())
}

func TestSongBatchJobUsecase_StartFromAdmin(t *testing.T) {
	// Given
	lockProvider := &fakeSongBatchLockProvider{acquired: true}
	repo := newFakeSongBatchJobRepository()
	runner := &fakeSongBatchRunner{}
	denominator := &fakeOverpowerDenominatorInvalidator{}
	uc := newTestSongBatchJobUsecase(context.Background(), lockProvider, repo, runner, denominator)
	requester := entity.SongBatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}
	req := songbatch.NewRunRequest(true, false)

	// When
	job, err := uc.StartFromAdmin(context.Background(), requester, req)
	uc.Wait()

	// Then
	require.NoError(t, err)
	assert.Equal(t, entity.SongBatchJobStatusRunning, job.Status())
	assert.Equal(t, &requester, job.Requester())
	assert.Equal(t, req, runner.request)
	assert.True(t, lockProvider.lock.released)
	saved, err := repo.FindByID(context.Background(), job.ID())
	require.NoError(t, err)
	assert.Equal(t, entity.SongBatchJobTriggerAdmin, saved.Trigger())
	assert.Equal(t, entity.SongBatchJobStatusSucceeded, saved.Status())
	assert.True(t, denominator.invalidated)
}

func TestSongBatchJobUsecase_StartFromAdmin_実行中の場合は受け付けない(t *testing.T) {
	// Given
	runner := &fakeSongBatchRunner{}
	repo := newFakeSongBatchJobRepository()
	uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, runner, nil)
	requester := entity.SongBatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}

	// When
	_, err := uc.StartFromAdmin(context.Background(), requester, songbatch.NewRunRequest(false, false))
	uc.Wait()

	// Then
	assert.ErrorIs(t, err, ErrSongBatchAlreadyRunning)
	assert.False(t, runner.called)
	assert.Empty(t, repo.jobs)
}

func TestSongBatchJobUsecase_StartFromAdmin_リクエストがキャンセルされても実行を続ける(t *testing.T) {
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
			repo := newFakeSongBatchJobRepository()
			started := make(chan context.Context, 1)
			proceed := make(chan struct{})
			var once sync.Once
			resume := func() { once.Do(func() { close(proceed) }) }
			defer resume()
			runner := &fakeSongBatchRunner{started: started, proceed: proceed}
			locks := &fakeSongBatchLockProvider{acquired: true}
			uc := newTestSongBatchJobUsecase(backgroundCtx, locks, repo, runner, nil)
			job, err := uc.StartFromAdmin(requestCtx, entity.SongBatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}, songbatch.NewRunRequest(false, false))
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
			expected := entity.SongBatchJobStatusSucceeded
			if shutdown {
				expected = entity.SongBatchJobStatusInterrupted
			}
			assert.Equal(t, expected, saved.Status())
			assert.True(t, locks.lock.released, "停止後もロックを解放する")
			assert.True(t, repo.lastSaveHasDeadline, "後処理のI/Oに期限を設定する")
			assert.True(t, locks.lock.releaseHasDeadline, "ロック解放にも期限を設定する")
		})
	}
}

func TestSongBatchJobUsecase_StartFromAdmin_停止処理後は受け付けない(t *testing.T) {
	tests := []struct {
		name  string
		setup func(uc *SongBatchJobUsecase, cancel context.CancelFunc)
	}{
		{name: "停止シグナルを受けた後は受け付けない", setup: func(_ *SongBatchJobUsecase, cancel context.CancelFunc) { cancel() }},
		{name: "完了待ちを始めた後は受け付けない", setup: func(uc *SongBatchJobUsecase, _ context.CancelFunc) { uc.Wait() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			backgroundCtx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			lockProvider := &fakeSongBatchLockProvider{acquired: true}
			runner := &fakeSongBatchRunner{}
			uc := newTestSongBatchJobUsecase(backgroundCtx, lockProvider, newFakeSongBatchJobRepository(), runner, nil)
			tt.setup(uc, cancel)
			requester := entity.SongBatchJobRequester{UserID: 10, Username: usernametest.New(t, "adminuser")}

			// When
			_, err := uc.StartFromAdmin(context.Background(), requester, songbatch.NewRunRequest(false, false))

			// Then
			assert.ErrorIs(t, err, ErrSongBatchUnavailable)
			assert.Empty(t, lockProvider.names)
			assert.False(t, runner.called)
		})
	}
}

func TestSongBatchJobUsecase_ジョブを記録できない場合はロックを解放して実行しない(t *testing.T) {
	// Given
	lockProvider := &fakeSongBatchLockProvider{acquired: true}
	repo := newFakeSongBatchJobRepository()
	repo.saveErr = errors.New("db down")
	runner := &fakeSongBatchRunner{}
	uc := newTestSongBatchJobUsecase(context.Background(), lockProvider, repo, runner, nil)

	// When
	acquired, err := uc.RunFromCLI(context.Background(), songbatch.NewRunRequest(false, false))

	// Then
	assert.False(t, acquired)
	assert.Error(t, err)
	assert.True(t, lockProvider.lock.released)
	assert.False(t, runner.called)
}

func TestSongBatchJobUsecase_List(t *testing.T) {
	// Given
	job := entity.StartSongBatchJobFromCLI(uuid.NewV4(), songbatch.NewRunRequest(false, false), songBatchJobNow)
	repo := newFakeSongBatchJobRepository(job)
	uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, repo, &fakeSongBatchRunner{}, nil)

	// When
	jobs, err := uc.List(context.Background())

	// Then
	require.NoError(t, err)
	assert.Len(t, jobs, 1)
	assert.Equal(t, info.SongBatchJobHistoryLimit, repo.limit)
}

func TestSongBatchJobUsecase_Get(t *testing.T) {
	job := entity.StartSongBatchJobFromCLI(uuid.NewV4(), songbatch.NewRunRequest(false, false), songBatchJobNow)

	tests := []struct {
		name    string
		id      string
		wantErr error
	}{
		{name: "存在するジョブを取得できる", id: job.ID().String()},
		{name: "UUIDでないIDは不正なIDエラー", id: "not-a-uuid", wantErr: ErrInvalidSongBatchJobID},
		{name: "存在しないジョブは未検出エラー", id: uuid.NewV4().String(), wantErr: repository.ErrSongBatchJobNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := newTestSongBatchJobUsecase(context.Background(), &fakeSongBatchLockProvider{}, newFakeSongBatchJobRepository(job), &fakeSongBatchRunner{}, nil)

			// When
			found, err := uc.Get(context.Background(), tt.id)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, job.ID(), found.ID())
		})
	}
}
