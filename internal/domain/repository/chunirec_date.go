package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

type ChunirecDateRepository interface {
	Load(ctx context.Context, tx Executor, playerID int) (entity.ChunirecDateSnapshot, error)
	// Apply は計画の日時補正と履歴の追加を保存し、初回同期の秒を記録する。
	Apply(ctx context.Context, tx Executor, playerID int, plan entity.ChunirecDatePlan) error
}
