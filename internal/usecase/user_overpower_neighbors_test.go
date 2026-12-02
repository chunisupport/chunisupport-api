package usecase

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type overpowerNeighborsPlayerRepoStub struct {
	repository.PlayerRepository
	rows []repository.OverpowerNeighbor
}

func (s overpowerNeighborsPlayerRepoStub) FindOverpowerNeighbors(_ context.Context, _ repository.Executor, userID, limit int) ([]repository.OverpowerNeighbor, error) {
	return s.rows, nil
}

func TestUserUsecase_GetMyOverpowerNeighbors(t *testing.T) {
	rows := []repository.OverpowerNeighbor{
		{Rank: 6, Position: 6, Overpower: 100.015, Username: new("above")},
		{Rank: 7, Position: 7, Overpower: 100.005, Username: new("self"), IsSelf: true},
		{Rank: 7, Position: 8, Overpower: 100.005},
	}
	uc := &userUsecase{playerRepo: overpowerNeighborsPlayerRepoStub{rows: rows}}

	result, err := uc.GetMyOverpowerNeighbors(t.Context(), 1)
	require.NoError(t, err)
	require.NotNil(t, result.Self)
	assert.Equal(t, rows[1], *result.Self)
	assert.Equal(t, rows[:1], result.Above)
	require.Len(t, result.Below, 5)
	assert.Equal(t, rows[2], result.Below[0])
	for i := 1; i < len(result.Below); i++ {
		assert.Equal(t, 8+i, result.Below[i].Rank)
		assert.Less(t, result.Below[i].Overpower, result.Below[i-1].Overpower)
		assert.Nil(t, result.Below[i].Username)
		assert.Nil(t, result.Below[i].PlayerName)
	}

	again, err := uc.GetMyOverpowerNeighbors(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, result.Below, again.Below)

	uc.playerRepo = overpowerNeighborsPlayerRepoStub{rows: []repository.OverpowerNeighbor{
		{Rank: 8, Position: 9, Overpower: 0.005, IsSelf: true},
	}}
	bottom, err := uc.GetMyOverpowerNeighbors(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, bottom.Below, 5)
	for _, row := range bottom.Below {
		assert.Zero(t, row.Overpower)
		assert.Equal(t, 10, row.Rank)
	}

	uc.playerRepo = overpowerNeighborsPlayerRepoStub{}
	empty, err := uc.GetMyOverpowerNeighbors(t.Context(), 1)
	require.NoError(t, err)
	assert.Nil(t, empty.Self)
	assert.Empty(t, empty.Above)
	assert.Empty(t, empty.Below)
}
