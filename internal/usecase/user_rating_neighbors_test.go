package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ratingNeighborsPlayerRepoStub struct {
	repository.PlayerRepository
	rows []repository.RatingNeighbor
}

func (s ratingNeighborsPlayerRepoStub) FindRatingNeighbors(_ context.Context, _ repository.Executor, userID, limit int) ([]repository.RatingNeighbor, error) {
	return s.rows, nil
}

func TestUserUsecase_GetMyRatingNeighbors(t *testing.T) {
	rows := []repository.RatingNeighbor{
		{Rank: 6, Position: 6, Rating: 16.4312, Username: new("above")},
		{Rank: 7, Position: 7, Rating: 16.4217, Username: new("self"), IsSelf: true},
		{Rank: 7, Position: 8, Rating: 16.4217, BestAverage: new(16.5), NewAverage: new(16.304)},
	}
	service := &userUsecase{playerRepo: ratingNeighborsPlayerRepoStub{rows: rows}}

	result, err := service.GetMyRatingNeighbors(t.Context(), 1)
	require.NoError(t, err)
	require.NotNil(t, result.Self)
	assert.Equal(t, 7, result.Self.Rank)
	assert.Len(t, result.Above, 1)
	require.Len(t, result.Below, 5)
	assert.Equal(t, rows[2], result.Below[0])
	for i := 1; i < len(result.Below); i++ {
		assert.Equal(t, 8+i, result.Below[i].Rank)
		assert.Less(t, result.Below[i].Rating, result.Below[i-1].Rating)
		assert.Nil(t, result.Below[i].Username)
		assert.Nil(t, result.Below[i].PlayerName)
		require.NotNil(t, result.Below[i].BestAverage)
		require.NotNil(t, result.Below[i].NewAverage)
		best := *result.Below[i].BestAverage
		newest := *result.Below[i].NewAverage
		assert.Greater(t, best, newest)
		assert.InDelta(t, result.Below[i].Rating, (30*best+20*newest)/50, 0.0001)
	}

	again, err := service.GetMyRatingNeighbors(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, result.Below, again.Below)

	service.playerRepo = ratingNeighborsPlayerRepoStub{rows: []repository.RatingNeighbor{
		{Rank: 8, Position: 9, IsSelf: true},
	}}
	zero, err := service.GetMyRatingNeighbors(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, zero.Below, 5)
	for _, row := range zero.Below {
		assert.Zero(t, row.Rating)
		assert.Equal(t, new(0.0), row.BestAverage)
		assert.Equal(t, new(0.0), row.NewAverage)
		assert.Equal(t, 8, row.Rank)
	}

	service.playerRepo = ratingNeighborsPlayerRepoStub{}
	empty, err := service.GetMyRatingNeighbors(t.Context(), 1)
	require.NoError(t, err)
	assert.Nil(t, empty.Self)
	assert.Empty(t, empty.Above)
	assert.Empty(t, empty.Below)
}
