package usecase

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// GetAdminRatingRanking は譜面ランキングと同じ件数まで、計算レートの上位を返します。
func (s *userUsecase) GetAdminRatingRanking(ctx context.Context) ([]repository.RatingNeighbor, error) {
	return s.playerRepo.FindTopRatingRanking(ctx, s.db, info.AdminRankingLimit)
}

// GetAdminOverpowerRanking は譜面ランキングと同じ件数まで、計算OPの上位を返します。
func (s *userUsecase) GetAdminOverpowerRanking(ctx context.Context) ([]repository.OverpowerNeighbor, error) {
	return s.playerRepo.FindTopOverpowerRanking(ctx, s.db, info.AdminRankingLimit)
}
