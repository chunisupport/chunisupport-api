package repository

import (
	"context"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

// batchJobRepository は実行条件を取らないバッチのジョブを保存します。
// 譜面統計バッチとプレイヤーデータ再計算バッチのジョブテーブルは同じ列を持つため、テーブル名だけを切り替えて共有します。
type batchJobRepository struct {
	batchJobQueries[entity.BatchJob, models.BatchJobModel]
	updateSQL string
	insertSQL string
}

// NewChartStatsBatchJobRepository は譜面統計バッチのジョブリポジトリを生成します。
func NewChartStatsBatchJobRepository(db *sqlx.DB) domainrepo.BatchJobRepository {
	return newBatchJobRepository(db, "chart_stats_batch_jobs", domainrepo.ErrChartStatsBatchJobNotFound, info.ChartStatsBatchJobHistoryLimit)
}

// NewPlayerDataBatchJobRepository はプレイヤーデータ再計算バッチのジョブリポジトリを生成します。
func NewPlayerDataBatchJobRepository(db *sqlx.DB) domainrepo.BatchJobRepository {
	return newBatchJobRepository(db, "player_data_batch_jobs", domainrepo.ErrPlayerDataBatchJobNotFound, info.PlayerDataBatchJobHistoryLimit)
}

// newBatchJobRepository は table のジョブリポジトリを生成します。
// table はコード内の固定値だけを渡すため、SQL へ直接埋め込みます。
func newBatchJobRepository(db *sqlx.DB, table string, notFound error, historyLimit int) *batchJobRepository {
	return &batchJobRepository{
		batchJobQueries: batchJobQueries[entity.BatchJob, models.BatchJobModel]{
			db:    db,
			table: table,
			// 要求者のユーザー名を JOIN して取得する共通の SELECT 句です。
			selectSQL: fmt.Sprintf(`
SELECT
	j.id, j.trigger_type, j.status,
	j.requested_by_user_id, u.username AS requested_by_username,
	j.started_at, j.finished_at, j.error_message
FROM %s j
LEFT JOIN users u ON u.id = j.requested_by_user_id
`, table),
			running:      string(entity.BatchJobStatusRunning),
			notFound:     notFound,
			historyLimit: historyLimit,
			toEntity:     (*models.BatchJobModel).ToEntity,
		},
		updateSQL: fmt.Sprintf(`
UPDATE %s
SET status = ?, finished_at = ?, error_message = ?
WHERE id = ? AND status = ?
`, table),
		insertSQL: fmt.Sprintf(`
INSERT INTO %s (
	id, trigger_type, status, requested_by_user_id, started_at, finished_at, error_message
) VALUES (?, ?, ?, ?, ?, ?, ?)
`, table),
	}
}

func (r *batchJobRepository) Save(ctx context.Context, job *entity.BatchJob) error {
	model := models.FromBatchJobEntity(job)
	return r.save(ctx,
		r.updateSQL, []any{model.Status, model.FinishedAt, model.ErrorMessage, model.ID, string(entity.BatchJobStatusRunning)},
		r.insertSQL, []any{model.ID, model.TriggerType, model.Status, model.RequestedByUserID, model.StartedAt, model.FinishedAt, model.ErrorMessage},
	)
}
