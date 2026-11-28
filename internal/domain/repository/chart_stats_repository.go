package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// ChartStatsRepository は統計データの参照を扱うリポジトリです。
type ChartStatsRepository interface {
	// FindChartStatsByChartIDs は譜面ID一覧に対する統計を返します。
	FindChartStatsByChartIDs(ctx context.Context, exec Executor, chartIDs []int) ([]*entity.ChartStatsByRatingBand, error)
	// FindChartBestSlotStatsByChartIDs は譜面ID一覧に対するベスト枠採用統計を返します。
	FindChartBestSlotStatsByChartIDs(ctx context.Context, exec Executor, chartIDs []int) ([]*entity.ChartBestSlotStatsByRatingBand, error)
	// FindWorldsendChartStatsByChartIDs はWORLD'S END譜面ID一覧に対する統計を返します。
	FindWorldsendChartStatsByChartIDs(ctx context.Context, exec Executor, chartIDs []int) ([]*entity.ChartStatsByRatingBand, error)
}
