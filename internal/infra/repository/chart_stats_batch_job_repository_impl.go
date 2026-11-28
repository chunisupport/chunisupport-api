package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

// chartStatsBatchJobSelect は要求者のユーザー名を JOIN して取得する共通の SELECT 句です。
const chartStatsBatchJobSelect = `
SELECT
	j.id, j.trigger_type, j.status,
	j.requested_by_user_id, u.username AS requested_by_username,
	j.started_at, j.finished_at, j.error_message
FROM chart_stats_batch_jobs j
LEFT JOIN users u ON u.id = j.requested_by_user_id
`

type chartStatsBatchJobRepository struct {
	batchJobQueries[entity.ChartStatsBatchJob, models.ChartStatsBatchJobModel]
}

func NewChartStatsBatchJobRepository(db *sqlx.DB) domainrepo.ChartStatsBatchJobRepository {
	return &chartStatsBatchJobRepository{batchJobQueries[entity.ChartStatsBatchJob, models.ChartStatsBatchJobModel]{
		db:           db,
		table:        "chart_stats_batch_jobs",
		selectSQL:    chartStatsBatchJobSelect,
		running:      string(entity.ChartStatsBatchJobStatusRunning),
		notFound:     domainrepo.ErrChartStatsBatchJobNotFound,
		historyLimit: info.ChartStatsBatchJobHistoryLimit,
		toEntity:     (*models.ChartStatsBatchJobModel).ToEntity,
	}}
}

func (r *chartStatsBatchJobRepository) Save(ctx context.Context, job *entity.ChartStatsBatchJob) error {
	model := models.FromChartStatsBatchJobEntity(job)
	return r.save(ctx, `
UPDATE chart_stats_batch_jobs
SET status = ?, finished_at = ?, error_message = ?
WHERE id = ? AND status = ?
`, []any{model.Status, model.FinishedAt, model.ErrorMessage, model.ID, string(entity.ChartStatsBatchJobStatusRunning)}, `
INSERT INTO chart_stats_batch_jobs (
	id, trigger_type, status, requested_by_user_id, started_at, finished_at, error_message
) VALUES (?, ?, ?, ?, ?, ?, ?)
`, []any{model.ID, model.TriggerType, model.Status, model.RequestedByUserID, model.StartedAt, model.FinishedAt, model.ErrorMessage})
}
