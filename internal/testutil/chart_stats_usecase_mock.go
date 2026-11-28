package testutil

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// MockChartStatsUsecase は譜面統計ユースケースのテスト用モックです。
type MockChartStatsUsecase struct {
	SingleStats   *entity.SingleChartStats
	BestSlotStats *entity.SingleChartBestSlotStats
	Err           error
}

func (m *MockChartStatsUsecase) GetChartStatsByDisplayIDAndDifficulty(ctx context.Context, displayID, difficultyName string, requesterAccountTypeID *int) (*entity.SingleChartStats, error) {
	return m.SingleStats, m.Err
}

func (m *MockChartStatsUsecase) GetChartBestSlotStatsByDisplayIDAndDifficulty(ctx context.Context, displayID, difficultyName string, requesterAccountTypeID *int) (*entity.SingleChartBestSlotStats, error) {
	return m.BestSlotStats, m.Err
}
