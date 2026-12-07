package repository

import (
	"context"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// PlayerDataBatchJobRepository はプレイヤーデータ再計算バッチジョブ集約の保存と復元を担当します。
type PlayerDataBatchJobRepository interface {
	// Save はジョブを新規作成または更新します。
	Save(ctx context.Context, job *entity.PlayerDataBatchJob) error
	// FindByID はジョブを取得します。存在しない場合は ErrPlayerDataBatchJobNotFound を返します。
	FindByID(ctx context.Context, id uuid.UUID) (*entity.PlayerDataBatchJob, error)
	// FindRunning は実行中として記録されているジョブを返します。
	FindRunning(ctx context.Context) ([]*entity.PlayerDataBatchJob, error)
	// ListRecent は開始日時の新しい順に最大 limit 件のジョブを返します。
	ListRecent(ctx context.Context, limit int) ([]*entity.PlayerDataBatchJob, error)
}
