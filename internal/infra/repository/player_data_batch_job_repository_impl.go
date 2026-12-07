package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

// playerDataBatchJobSelect は要求者のユーザー名を JOIN して取得する共通の SELECT 句です。
const playerDataBatchJobSelect = `
SELECT
	j.id, j.trigger_type, j.status,
	j.requested_by_user_id, u.username AS requested_by_username,
	j.started_at, j.finished_at, j.error_message
FROM player_data_batch_jobs j
LEFT JOIN users u ON u.id = j.requested_by_user_id
`

type playerDataBatchJobRepository struct {
	batchJobQueries[entity.PlayerDataBatchJob, models.PlayerDataBatchJobModel]
}

func NewPlayerDataBatchJobRepository(db *sqlx.DB) domainrepo.PlayerDataBatchJobRepository {
	return &playerDataBatchJobRepository{batchJobQueries[entity.PlayerDataBatchJob, models.PlayerDataBatchJobModel]{
		db:           db,
		table:        "player_data_batch_jobs",
		selectSQL:    playerDataBatchJobSelect,
		running:      string(entity.PlayerDataBatchJobStatusRunning),
		notFound:     domainrepo.ErrPlayerDataBatchJobNotFound,
		historyLimit: info.PlayerDataBatchJobHistoryLimit,
		toEntity:     (*models.PlayerDataBatchJobModel).ToEntity,
	}}
}

func (r *playerDataBatchJobRepository) Save(ctx context.Context, job *entity.PlayerDataBatchJob) error {
	model := models.FromPlayerDataBatchJobEntity(job)
	return r.save(ctx, `
UPDATE player_data_batch_jobs
SET status = ?, finished_at = ?, error_message = ?
WHERE id = ? AND status = ?
`, []any{model.Status, model.FinishedAt, model.ErrorMessage, model.ID, string(entity.PlayerDataBatchJobStatusRunning)}, `
INSERT INTO player_data_batch_jobs (
	id, trigger_type, status, requested_by_user_id, started_at, finished_at, error_message
) VALUES (?, ?, ?, ?, ?, ?, ?)
`, []any{model.ID, model.TriggerType, model.Status, model.RequestedByUserID, model.StartedAt, model.FinishedAt, model.ErrorMessage})
}
