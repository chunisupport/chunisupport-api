package api_internal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (m *mockUserUsecase) GetMyRatingNeighbors(ctx context.Context, userID int) (*usecase.MyRatingNeighborsOutput, error) {
	args := m.Called(ctx, userID)
	result, _ := args.Get(0).(*usecase.MyRatingNeighborsOutput)
	return result, args.Error(1)
}

func TestUserHandler_GetMyRatingNeighbors(t *testing.T) {
	e := newTestEcho()
	req := httptest.NewRequest(http.MethodGet, "/internal/me/rating-rank/neighbors?username=someone", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	uc := new(mockUserUsecase)
	h := api_internal.NewUserHandler(uc)

	assert.ErrorIs(t, h.GetMyRatingNeighbors(c), apierror.ErrUnauthorized)

	c.Set("userEntity", &entity.User{ID: 42})
	uc.On("GetMyRatingNeighbors", mock.Anything, 42).Return(&usecase.MyRatingNeighborsOutput{
		Self:  &repository.RatingNeighbor{Rank: 5, Position: 5, Rating: 16.42, Username: new("self")},
		Below: []repository.RatingNeighbor{{Rank: 6, Position: 6, Rating: 16.4101, BestAverage: new(16.5), NewAverage: new(16.275)}},
	}, nil).Once()

	require.NoError(t, h.GetMyRatingNeighbors(c))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "private, no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.JSONEq(t, `{"self":{"rank":5,"calculated_rating":"16.4200","best_average":null,"new_average":null,"username":"self"},"above":[],"below":[{"rank":6,"calculated_rating":"16.4101","best_average":"16.5000","new_average":"16.2750"}]}`, rec.Body.String())
	uc.AssertExpectations(t)
}
