package repository

import (
	"context"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// BatchJobRepository は実行条件を取らないバッチジョブ集約の保存と復元を担当します。
// 譜面統計バッチとプレイヤーデータ再計算バッチで、それぞれのジョブテーブルを扱う実装を使い分けます。
type BatchJobRepository interface {
	// Save はジョブを新規作成または更新します。
	Save(ctx context.Context, job *entity.BatchJob) error
	// FindByID はジョブを取得します。存在しない場合は種類ごとの ErrChartStatsBatchJobNotFound または ErrPlayerDataBatchJobNotFound を返します。
	FindByID(ctx context.Context, id uuid.UUID) (*entity.BatchJob, error)
	// FindRunning は実行中として記録されているジョブを返します。
	FindRunning(ctx context.Context) ([]*entity.BatchJob, error)
	// ListRecent は開始日時の新しい順に最大 limit 件のジョブを返します。
	ListRecent(ctx context.Context, limit int) ([]*entity.BatchJob, error)
}
