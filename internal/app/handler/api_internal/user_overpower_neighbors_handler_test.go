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

func (m *mockUserUsecase) GetMyOverpowerNeighbors(ctx context.Context, userID int) (*usecase.MyOverpowerNeighborsOutput, error) {
	args := m.Called(ctx, userID)
	result, _ := args.Get(0).(*usecase.MyOverpowerNeighborsOutput)
	return result, args.Error(1)
}

func TestUserHandler_GetMyOverpowerNeighbors(t *testing.T) {
	e := newTestEcho()
	req := httptest.NewRequest(http.MethodGet, "/internal/me/overpower-rank/neighbors?username=someone", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	uc := new(mockUserUsecase)
	h := api_internal.NewUserHandler(uc)

	assert.ErrorIs(t, h.GetMyOverpowerNeighbors(c), apierror.ErrUnauthorized)

	c.Set("userEntity", &entity.User{ID: 42})
	uc.On("GetMyOverpowerNeighbors", mock.Anything, 42).Return(&usecase.MyOverpowerNeighborsOutput{
		Self:  &repository.OverpowerNeighbor{Rank: 5, Position: 5, Overpower: 123.45, Username: new("self")},
		Below: []repository.OverpowerNeighbor{{Rank: 6, Position: 6, Overpower: 0}},
	}, nil).Once()

	require.NoError(t, h.GetMyOverpowerNeighbors(c))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "private, no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.JSONEq(t, `{"self":{"rank":5,"calculated_overpower":"123.450","username":"self"},"above":[],"below":[{"rank":6,"calculated_overpower":"0.000"}]}`, rec.Body.String())
	uc.AssertExpectations(t)
}
