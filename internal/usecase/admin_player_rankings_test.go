package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type adminPlayerRankingRepoStub struct {
	repository.PlayerRepository
	limits    *[]int
	rating    []repository.RatingNeighbor
	overpower []repository.OverpowerNeighbor
}

func (s adminPlayerRankingRepoStub) FindTopRatingRanking(_ context.Context, _ repository.Executor, limit int) ([]repository.RatingNeighbor, error) {
	*s.limits = append(*s.limits, limit)
	return s.rating, nil
}

func (s adminPlayerRankingRepoStub) FindTopOverpowerRanking(_ context.Context, _ repository.Executor, limit int) ([]repository.OverpowerNeighbor, error) {
	*s.limits = append(*s.limits, limit)
	return s.overpower, nil
}

func TestUserUsecase_GetAdminPlayerRankings(t *testing.T) {
	// Given: 両指標の上位を返すリポジトリ
	var limits []int
	repo := adminPlayerRankingRepoStub{
		limits:    &limits,
		rating:    []repository.RatingNeighbor{{Rank: 1, Rating: 17.5, Username: new("top")}},
		overpower: []repository.OverpowerNeighbor{{Rank: 1, Overpower: 123.45, Username: new("top")}},
	}
	uc := &userUsecase{playerRepo: repo}

	// When
	rating, err := uc.GetAdminRatingRanking(t.Context())
	require.NoError(t, err)
	overpower, err := uc.GetAdminOverpowerRanking(t.Context())
	require.NoError(t, err)

	// Then: 管理者向けランキングの件数で取得した結果をそのまま返す
	assert.Equal(t, repo.rating, rating)
	assert.Equal(t, repo.overpower, overpower)
	assert.Equal(t, []int{info.AdminRankingLimit, info.AdminRankingLimit}, limits)
}
