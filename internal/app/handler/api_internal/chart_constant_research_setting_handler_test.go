package api_internal

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type chartConstantResearchSettingUsecaseStub struct {
	state       usecase.ChartConstantResearchSettingState
	updateErr   error
	updateCalls int
	actorUserID int
	enabled     bool
}

func (s *chartConstantResearchSettingUsecaseStub) Current() usecase.ChartConstantResearchSettingState {
	return s.state
}

func (s *chartConstantResearchSettingUsecaseStub) Update(_ context.Context, actorUserID int, enabled bool) (usecase.ChartConstantResearchSettingState, error) {
	s.updateCalls++
	s.actorUserID = actorUserID
	s.enabled = enabled
	return s.state, s.updateErr
}

func newChartConstantResearchSettingContext(method, body string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(context.Background(), method, "/internal/admin/chart-constant-research", bytes.NewBufferString(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("userEntity", &entity.User{ID: 42})
	return c, rec
}

func TestChartConstantResearchSettingHandler_Get(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	stub := &chartConstantResearchSettingUsecaseStub{state: usecase.ChartConstantResearchSettingState{Enabled: true, Available: true, UpdatedAt: updatedAt}}
	c, rec := newChartConstantResearchSettingContext(http.MethodGet, "")

	// When
	err := NewChartConstantResearchSettingHandler(stub).Get(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.JSONEq(t, `{"enabled":true,"available":true,"updated_at":"2026-12-04T00:00:00Z"}`, rec.Body.String())
}

func TestChartConstantResearchSettingHandler_Update(t *testing.T) {
	// Given
	stub := &chartConstantResearchSettingUsecaseStub{state: usecase.ChartConstantResearchSettingState{Enabled: true, Available: true, UpdatedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}}
	c, rec := newChartConstantResearchSettingContext(http.MethodPut, `{"enabled":true}`)

	// When
	err := NewChartConstantResearchSettingHandler(stub).Update(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 42, stub.actorUserID)
	assert.True(t, stub.enabled)
	assert.JSONEq(t, `{"enabled":true,"available":true,"updated_at":"2026-12-04T00:00:00Z"}`, rec.Body.String())
}

func TestChartConstantResearchSettingHandler_Update_エラー(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		updateErr error
		wantCode  int
		wantCalls int
	}{
		{name: "enabled未指定は400", body: `{}`, wantCode: http.StatusBadRequest},
		{name: "未知のフィールドは400", body: `{"enabled":true,"x":1}`, wantCode: http.StatusBadRequest},
		{name: "送信先未設定での有効化は409", body: `{"enabled":true}`, updateErr: usecase.ErrChartConstantResearchUnavailable, wantCode: http.StatusConflict, wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			stub := &chartConstantResearchSettingUsecaseStub{updateErr: tt.updateErr}
			c, _ := newChartConstantResearchSettingContext(http.MethodPut, tt.body)

			// When
			err := NewChartConstantResearchSettingHandler(stub).Update(c)

			// Then
			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tt.wantCode, apiErr.HTTPStatus)
			assert.Equal(t, tt.wantCalls, stub.updateCalls)
		})
	}
}
