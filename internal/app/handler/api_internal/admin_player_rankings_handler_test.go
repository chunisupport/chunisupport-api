package api_internal_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (m *mockUserUsecase) GetAdminRatingRanking(ctx context.Context) ([]repository.RatingNeighbor, error) {
	args := m.Called(ctx)
	result, _ := args.Get(0).([]repository.RatingNeighbor)
	return result, args.Error(1)
}

func (m *mockUserUsecase) GetAdminOverpowerRanking(ctx context.Context) ([]repository.OverpowerNeighbor, error) {
	args := m.Called(ctx)
	result, _ := args.Get(0).([]repository.OverpowerNeighbor)
	return result, args.Error(1)
}

func TestUserHandler_GetAdminRatingRanking(t *testing.T) {
	// Given: 平均が未保存のプレイヤーを含む上位
	e := newTestEcho()
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequest(http.MethodGet, "/internal/admin/rating-rankings", nil), rec)
	uc := new(mockUserUsecase)
	uc.On("GetAdminRatingRanking", mock.Anything).Return([]repository.RatingNeighbor{
		{Rank: 1, Rating: 17.5, BestAverage: new(17.6), NewAverage: new(17.3), Username: new("top"), PlayerName: new("TOP")},
		{Rank: 2, Rating: 16.25, Username: new("second"), PlayerName: new("SECOND")},
	}, nil).Once()

	// When
	require.NoError(t, api_internal.NewUserHandler(uc).GetAdminRatingRanking(c))

	// Then: 近傍順位と同じ行の形式で返す
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "private, no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.JSONEq(t, `{"ranking":[
		{"rank":1,"calculated_rating":"17.5000","best_average":"17.6000","new_average":"17.3000","username":"top","player_name":"TOP"},
		{"rank":2,"calculated_rating":"16.2500","best_average":null,"new_average":null,"username":"second","player_name":"SECOND"}
	]}`, rec.Body.String())
	uc.AssertExpectations(t)
}

func TestUserHandler_GetAdminOverpowerRanking(t *testing.T) {
	tests := []struct {
		name     string
		rows     []repository.OverpowerNeighbor
		err      error
		expected string
		wantErr  error
	}{
		{
			name:     "上位を計算OPの文字列で返す",
			rows:     []repository.OverpowerNeighbor{{Rank: 1, Overpower: 123.45, Username: new("top"), PlayerName: new("TOP")}},
			expected: `{"ranking":[{"rank":1,"calculated_overpower":"123.450","username":"top","player_name":"TOP"}]}`,
		},
		{
			name:     "対象がいない場合は空配列を返す",
			expected: `{"ranking":[]}`,
		},
		{
			name:    "取得に失敗した場合は内部エラーを返す",
			err:     errors.New("db error"),
			wantErr: apierror.ErrInternalError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			e := newTestEcho()
			rec := httptest.NewRecorder()
			c := e.NewContext(httptest.NewRequest(http.MethodGet, "/internal/admin/overpower-rankings", nil), rec)
			uc := new(mockUserUsecase)
			uc.On("GetAdminOverpowerRanking", mock.Anything).Return(tt.rows, tt.err).Once()

			// When
			err := api_internal.NewUserHandler(uc).GetAdminOverpowerRanking(c)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.JSONEq(t, tt.expected, rec.Body.String())
			uc.AssertExpectations(t)
		})
	}
}
