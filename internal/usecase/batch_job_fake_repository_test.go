package usecase

import (
	"context"
	"sync"
	"testing"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/stretchr/testify/require"
)

// fakeBatchJobRepository は実行条件を取らないバッチのジョブリポジトリの偽物です。
// 譜面統計バッチとプレイヤーデータ再計算バッチのユースケーステストで共有します。
type fakeBatchJobRepository struct {
	beforeSave          func()
	lastSaveHasDeadline bool
	mu                  sync.Mutex
	jobs                map[uuid.UUID]entity.BatchJob
	limit               int
	saveErr             error
	// notFound は FindByID で対象がないときに返す、バッチの種類ごとのエラーです。
	notFound error
}

func newFakeBatchJobRepository(notFound error, jobs ...*entity.BatchJob) *fakeBatchJobRepository {
	repo := &fakeBatchJobRepository{jobs: make(map[uuid.UUID]entity.BatchJob), notFound: notFound}
	for _, job := range jobs {
		repo.jobs[job.ID()] = *job
	}
	return repo
}

func (r *fakeBatchJobRepository) Save(ctx context.Context, job *entity.BatchJob) error {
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

func (r *fakeBatchJobRepository) FindByID(_ context.Context, id uuid.UUID) (*entity.BatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return nil, r.notFound
	}
	return &job, nil
}

func (r *fakeBatchJobRepository) FindRunning(context.Context) ([]*entity.BatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var running []*entity.BatchJob
	for _, job := range r.jobs {
		if job.IsRunning() {
			running = append(running, &job)
		}
	}
	return running, nil
}

func (r *fakeBatchJobRepository) ListRecent(_ context.Context, limit int) ([]*entity.BatchJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limit = limit
	jobs := make([]*entity.BatchJob, 0, len(r.jobs))
	for _, job := range r.jobs {
		jobs = append(jobs, &job)
	}
	return jobs, nil
}

func (r *fakeBatchJobRepository) only(t *testing.T) entity.BatchJob {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.Len(t, r.jobs, 1)
	for _, job := range r.jobs {
		return job
	}
	return entity.BatchJob{}
}
