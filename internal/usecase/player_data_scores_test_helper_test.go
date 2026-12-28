package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	api_internal "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

// applyScores は既存テストが保存前レコード取得を含む旧呼び出し形を使えるようにするテスト専用ヘルパーです。
func (us *playerDataUsecase) applyScores(ctx context.Context, tx repository.Executor, playerID int, scores PlayerDataScorePayload, masters *playerDataMaster, updatedAt time.Time, beforeStatistics service.PlayerRecordStatisticsSnapshot) (api_internal.PlayerDataCounts, []api_internal.SkippedRecord, []api_internal.PlayerDataRecordChange, api_internal.PlayerDataStatistics, calculatedOverpowerSummary, error) {
	beforeRecords, err := us.playerRecRepo.FindByPlayerID(ctx, tx, playerID)
	if err != nil {
		return api_internal.PlayerDataCounts{}, nil, nil, api_internal.PlayerDataStatistics{}, calculatedOverpowerSummary{}, fmt.Errorf("failed to fetch player records before registration: %w", err)
	}
	counts, skipped, changes, statistics, overpower, _, err := us.applyScoresWithNewRecordTimes(ctx, tx, playerID, scores, masters, updatedAt, beforeRecords, beforeStatistics, nil)
	return counts, skipped, changes, statistics, overpower, err
}
