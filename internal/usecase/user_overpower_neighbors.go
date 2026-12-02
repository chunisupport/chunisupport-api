package usecase

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

type MyOverpowerNeighborsOutput struct {
	Self  *repository.OverpowerNeighbor
	Above []repository.OverpowerNeighbor
	Below []repository.OverpowerNeighbor
}

// GetMyOverpowerNeighbors は計算レートと同様に、ランキング末尾が分からないように表示行を補います。
func (s *userUsecase) GetMyOverpowerNeighbors(ctx context.Context, userID int) (*MyOverpowerNeighborsOutput, error) {
	rows, err := s.playerRepo.FindOverpowerNeighbors(ctx, s.db, userID, info.PlayerRankNeighborLimit)
	if err != nil {
		return nil, err
	}

	result := &MyOverpowerNeighborsOutput{}
	self := slices.IndexFunc(rows, func(row repository.OverpowerNeighbor) bool { return row.IsSelf })
	if self < 0 {
		return result, nil
	}
	result.Self = &rows[self]
	result.Above = rows[:self:self]
	result.Below = rows[self+1:]

	last := rows[len(rows)-1]
	thousandths := int64(math.Round(last.Overpower * info.OverpowerDecimalScale))
	random := rand.New(rand.NewPCG(uint64(last.Position), math.Float64bits(last.Overpower))) // #nosec G115 G404 -- PositionはSQLで算出した正の行番号。補完行の表示を固定するための乱数です。
	for len(result.Below) < info.PlayerRankNeighborLimit {
		last.Position++
		decrement := int64(random.IntN(info.PlayerRankNeighborLimit)+1) * info.OverpowerMinStep
		next := max(thousandths-decrement, 0)
		if next < thousandths {
			last.Rank = last.Position
		}
		result.Below = append(result.Below, repository.OverpowerNeighbor{
			Rank:      last.Rank,
			Position:  last.Position,
			Overpower: float64(next) / info.OverpowerDecimalScale,
		})
		thousandths = next
	}
	return result, nil
}
