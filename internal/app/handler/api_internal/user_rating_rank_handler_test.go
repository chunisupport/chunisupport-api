package api_internal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (m *mockUserUsecase) GetUserRatingRank(ctx context.Context, username string, requester *entity.User) (*int, error) {
	args := m.Called(ctx, username, requester)
	rank, _ := args.Get(0).(*int)
	return rank, args.Error(1)
}

func TestUserHandler_GetUserRatingRank(t *testing.T) {
	tests := []struct {
		name string
		rank *int
		err  error
		body string
	}{
		{name: "順位を返す", rank: new(123), body: `{"rating_rank":123}`},
		{name: "順位がなければnullを返す", body: `{"rating_rank":null}`},
		{name: "非公開プロフィールは404", err: usecase.ErrUserPrivate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEcho()
			request := httptest.NewRequest(http.MethodGet, "/internal/users/player/profile/rating-rank", nil)
			recorder := httptest.NewRecorder()
			c := e.NewContext(request, recorder)
			c.SetPathValues(echo.PathValues{{Name: "username", Value: "player"}})

			uc := new(mockUserUsecase)
			uc.On("GetUserRatingRank", mock.Anything, "player", (*entity.User)(nil)).Return(tt.rank, tt.err).Once()
			defer uc.AssertExpectations(t)

			err := api_internal.NewUserHandler(uc).GetUserRatingRank(c)

			if tt.err != nil {
				assert.ErrorIs(t, err, apierror.ErrUserNotFound)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, recorder.Code)
			assert.Equal(t, "private, no-store", recorder.Header().Get(echo.HeaderCacheControl))
			assert.JSONEq(t, tt.body, recorder.Body.String())
		})
	}
}
