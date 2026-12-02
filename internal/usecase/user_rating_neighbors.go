package usecase

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

type MyRatingNeighborsOutput struct {
	Self  *repository.RatingNeighbor
	Above []repository.RatingNeighbor
	Below []repository.RatingNeighbor
}

// GetMyRatingNeighbors は下側の行数から末尾が分からないよう、足りない行を表示用の値で補います。
func (s *userUsecase) GetMyRatingNeighbors(ctx context.Context, userID int) (*MyRatingNeighborsOutput, error) {
	rows, err := s.playerRepo.FindRatingNeighbors(ctx, s.db, userID, info.PlayerRankNeighborLimit)
	if err != nil {
		return nil, err
	}

	result := &MyRatingNeighborsOutput{}
	self := slices.IndexFunc(rows, func(row repository.RatingNeighbor) bool { return row.IsSelf })
	if self < 0 {
		return result, nil
	}
	result.Self = &rows[self]
	result.Above = rows[:self:self]
	result.Below = rows[self+1:]

	last := rows[len(rows)-1]
	ratingSeed := uint64(math.Round(last.Rating * info.RatingDecimalScale))
	random := rand.New(rand.NewPCG(uint64(last.Position), ratingSeed)) // #nosec G115 G404 -- PositionはSQLで算出した正の行番号。補完行の表示を固定するための乱数です。
	for len(result.Below) < info.PlayerRankNeighborLimit {
		last.Position++
		stats := service.PaddingRatingStatsBelow(last.Rating, last.BestAverage, last.NewAverage, random.IntN(info.PlayerRankNeighborLimit))
		if stats.PlayerRating < last.Rating {
			last.Rank = last.Position
		}
		last.Rating = stats.PlayerRating
		result.Below = append(result.Below, repository.RatingNeighbor{
			Rank:        last.Rank,
			Position:    last.Position,
			Rating:      stats.PlayerRating,
			BestAverage: new(stats.BestAverage),
			NewAverage:  new(stats.NewAverage),
		})
	}
	return result, nil
}
