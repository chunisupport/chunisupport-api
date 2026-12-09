package api_internal

import (
	"bytes"
	"context"
	"encoding/json"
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

type systemMaintenanceUsecaseStub struct {
	state         usecase.MaintenanceState
	updateErr     error
	updateCalls   int
	scheduleCalls int
	cancelCalls   int
	actorUserID   int
	enabled       bool
	comment       string
	startAt       time.Time
}

func (s *systemMaintenanceUsecaseStub) Current() usecase.MaintenanceState {
	return s.state
}

func (s *systemMaintenanceUsecaseStub) Update(
	_ context.Context,
	actorUserID int,
	enabled bool,
	comment string,
) (usecase.MaintenanceState, error) {
	s.updateCalls++
	s.actorUserID = actorUserID
	s.enabled = enabled
	s.comment = comment
	return s.state, s.updateErr
}

func (s *systemMaintenanceUsecaseStub) Schedule(
	_ context.Context,
	actorUserID int,
	comment string,
	startAt time.Time,
) (usecase.MaintenanceState, error) {
	s.scheduleCalls++
	s.actorUserID = actorUserID
	s.comment = comment
	s.startAt = startAt
	return s.state, s.updateErr
}

func (s *systemMaintenanceUsecaseStub) CancelSchedule(_ context.Context, actorUserID int) (usecase.MaintenanceState, error) {
	s.cancelCalls++
	s.actorUserID = actorUserID
	return s.state, s.updateErr
}

func TestSystemMaintenanceHandler_Status(t *testing.T) {
	updatedAt := time.Date(2026, 7, 26, 3, 30, 0, 0, time.UTC)
	tests := []struct {
		name       string
		state      usecase.MaintenanceState
		wantStatus string
	}{
		{
			name:       "通常時",
			state:      usecase.MaintenanceState{UpdatedAt: updatedAt},
			wantStatus: "operational",
		},
		{
			name:       "メンテナンス中",
			state:      usecase.MaintenanceState{Enabled: true, Comment: "データ更新中です", UpdatedAt: updatedAt},
			wantStatus: "maintenance",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			handler := NewSystemMaintenanceHandler(&systemMaintenanceUsecaseStub{state: tt.state})
			e := echo.New()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/system/status", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			// When
			err := handler.Status(c)

			// Then
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))

			var response systemMaintenanceResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			assert.Equal(t, tt.wantStatus, response.Status)
			assert.Equal(t, tt.state.Comment, response.Comment)
			assert.Equal(t, updatedAt, response.UpdatedAt)
			assert.NotContains(t, rec.Body.String(), "updated_by_user_id")
		})
	}
}

func TestSystemMaintenanceHandler_Update_ADMINの操作をユースケースへ渡す(t *testing.T) {
	updatedAt := time.Date(2026, 7, 26, 3, 30, 0, 0, time.UTC)
	tests := []struct {
		name string
		// Given: 前提条件
		body  string
		state usecase.MaintenanceState
		// Then: 期待する結果
		wantEnabled bool
		wantComment string
		wantStatus  string
	}{
		{
			name:        "開始",
			body:        `{"enabled":true,"comment":"データ更新中です"}`,
			state:       usecase.MaintenanceState{Enabled: true, Comment: "データ更新中です", UpdatedAt: updatedAt},
			wantEnabled: true,
			wantComment: "データ更新中です",
			wantStatus:  "maintenance",
		},
		{
			name:        "終了",
			body:        `{"enabled":false,"comment":""}`,
			state:       usecase.MaintenanceState{UpdatedAt: updatedAt},
			wantEnabled: false,
			wantComment: "",
			wantStatus:  "operational",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenanceUsecase := &systemMaintenanceUsecaseStub{state: tt.state}
			handler := NewSystemMaintenanceHandler(maintenanceUsecase)
			e := echo.New()
			req := httptest.NewRequestWithContext(
				context.Background(),
				http.MethodPut,
				"/internal/admin/maintenance",
				bytes.NewBufferString(tt.body),
			)
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set("userEntity", &entity.User{ID: 42})

			// When
			err := handler.Update(c)

			// Then
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))
			assert.Equal(t, 1, maintenanceUsecase.updateCalls)
			assert.Equal(t, 42, maintenanceUsecase.actorUserID)
			assert.Equal(t, tt.wantEnabled, maintenanceUsecase.enabled)
			assert.Equal(t, tt.wantComment, maintenanceUsecase.comment)

			var response systemMaintenanceResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			assert.Equal(t, tt.wantStatus, response.Status)
			assert.Equal(t, tt.state.Comment, response.Comment)
			assert.Equal(t, tt.state.UpdatedAt, response.UpdatedAt)
		})
	}
}

func TestSystemMaintenanceHandler_Update_enabled未指定は400(t *testing.T) {
	// Given
	maintenanceUsecase := new(systemMaintenanceUsecaseStub)
	handler := NewSystemMaintenanceHandler(maintenanceUsecase)
	e := echo.New()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPut,
		"/internal/admin/maintenance",
		bytes.NewBufferString(`{"comment":"データ更新中です"}`),
	)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", &entity.User{ID: 42})

	// When
	err := handler.Update(c)

	// Then
	var apiErr *apierror.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	assert.Zero(t, maintenanceUsecase.updateCalls)
}

func TestSystemMaintenanceHandler_Update_不正JSONは400(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "Content-Typeなし", body: `{"enabled":true,"comment":"更新中"}`},
		{name: "未知フィールド", contentType: echo.MIMEApplicationJSON, body: `{"enabled":true,"comment":"更新中","unknown":1}`},
		{name: "複数JSON値", contentType: echo.MIMEApplicationJSON, body: `{"enabled":true,"comment":"更新中"} {}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenanceUsecase := new(systemMaintenanceUsecaseStub)
			handler := NewSystemMaintenanceHandler(maintenanceUsecase)
			e := echo.New()
			req := httptest.NewRequestWithContext(
				context.Background(),
				http.MethodPut,
				"/internal/admin/maintenance",
				bytes.NewBufferString(tt.body),
			)
			if tt.contentType != "" {
				req.Header.Set(echo.HeaderContentType, tt.contentType)
			}
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set("userEntity", &entity.User{ID: 42})

			// When
			err := handler.Update(c)

			// Then
			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
			assert.Zero(t, maintenanceUsecase.updateCalls)
		})
	}
}

func TestSystemMaintenanceHandler_Update_不正コメントを400へ変換する(t *testing.T) {
	// Given
	maintenanceUsecase := &systemMaintenanceUsecaseStub{updateErr: usecase.ErrInvalidMaintenanceComment}
	handler := NewSystemMaintenanceHandler(maintenanceUsecase)
	e := echo.New()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPut,
		"/internal/admin/maintenance",
		bytes.NewBufferString(`{"enabled":true,"comment":"更新中"}`),
	)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", &entity.User{ID: 42})

	// When
	err := handler.Update(c)

	// Then
	var apiErr *apierror.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	assert.Equal(t, apierror.CodeBadRequest, apiErr.Code)
	assert.ErrorIs(t, apiErr.Internal, usecase.ErrInvalidMaintenanceComment)
}

func TestSystemMaintenanceHandler_Update_認証済みユーザーがなければ401(t *testing.T) {
	// Given
	handler := NewSystemMaintenanceHandler(new(systemMaintenanceUsecaseStub))
	e := echo.New()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPut,
		"/internal/admin/maintenance",
		bytes.NewBufferString(`{"enabled":false,"comment":""}`),
	)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// When
	err := handler.Update(c)

	// Then
	assert.ErrorIs(t, err, apierror.ErrUnauthorized)
}

func TestSystemMaintenanceHandler_Status_開始予約を返す(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 7, 26, 3, 30, 0, 0, time.UTC)
	startAt := time.Date(2026, 7, 26, 6, 0, 0, 0, time.UTC)
	handler := NewSystemMaintenanceHandler(&systemMaintenanceUsecaseStub{state: usecase.MaintenanceState{
		Comment:          "データ更新予定です",
		ScheduledStartAt: startAt,
		UpdatedAt:        updatedAt,
	}})
	e := echo.New()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/system/status", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// When
	err := handler.Status(c)

	// Then
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"status": "operational",
		"comment": "データ更新予定です",
		"scheduled_start_at": "2026-07-26T06:00:00Z",
		"updated_at": "2026-07-26T03:30:00Z"
	}`, rec.Body.String())
}

func TestSystemMaintenanceHandler_Status_予約がなければ開始予約はnull(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 7, 26, 3, 30, 0, 0, time.UTC)
	handler := NewSystemMaintenanceHandler(&systemMaintenanceUsecaseStub{state: usecase.MaintenanceState{UpdatedAt: updatedAt}})
	e := echo.New()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/system/status", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// When
	err := handler.Status(c)

	// Then
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"status": "operational",
		"comment": "",
		"scheduled_start_at": null,
		"updated_at": "2026-07-26T03:30:00Z"
	}`, rec.Body.String())
}

func TestSystemMaintenanceHandler_Update_開始予約をユースケースへ渡す(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 7, 26, 3, 30, 0, 0, time.UTC)
	startAt := time.Date(2026, 7, 26, 6, 0, 0, 0, time.UTC)
	maintenanceUsecase := &systemMaintenanceUsecaseStub{state: usecase.MaintenanceState{
		Comment:          "データ更新予定です",
		ScheduledStartAt: startAt,
		UpdatedAt:        updatedAt,
	}}
	handler := NewSystemMaintenanceHandler(maintenanceUsecase)
	e := echo.New()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPut,
		"/internal/admin/maintenance",
		bytes.NewBufferString(`{"enabled":true,"comment":"データ更新予定です","scheduled_start_at":"2026-07-26T15:00:00+09:00"}`),
	)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", &entity.User{ID: 42})

	// When
	err := handler.Update(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.Equal(t, 1, maintenanceUsecase.scheduleCalls)
	assert.Zero(t, maintenanceUsecase.updateCalls)
	assert.Equal(t, 42, maintenanceUsecase.actorUserID)
	assert.Equal(t, "データ更新予定です", maintenanceUsecase.comment)
	assert.True(t, startAt.Equal(maintenanceUsecase.startAt))
	assert.JSONEq(t, `{
		"status": "operational",
		"comment": "データ更新予定です",
		"scheduled_start_at": "2026-07-26T06:00:00Z",
		"updated_at": "2026-07-26T03:30:00Z"
	}`, rec.Body.String())
}

func TestSystemMaintenanceHandler_Update_不正な開始予約は400(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "終了操作との組み合わせ", body: `{"enabled":false,"comment":"","scheduled_start_at":"2026-07-26T15:00:00+09:00"}`},
		{name: "RFC3339以外の日時", body: `{"enabled":true,"comment":"更新予定","scheduled_start_at":"2026-07-26 15:00"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenanceUsecase := new(systemMaintenanceUsecaseStub)
			handler := NewSystemMaintenanceHandler(maintenanceUsecase)
			e := echo.New()
			req := httptest.NewRequestWithContext(
				context.Background(),
				http.MethodPut,
				"/internal/admin/maintenance",
				bytes.NewBufferString(tt.body),
			)
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set("userEntity", &entity.User{ID: 42})

			// When
			err := handler.Update(c)

			// Then
			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
			assert.Zero(t, maintenanceUsecase.updateCalls)
			assert.Zero(t, maintenanceUsecase.scheduleCalls)
		})
	}
}

func TestSystemMaintenanceHandler_Update_予約できない状態をエラーへ変換する(t *testing.T) {
	tests := []struct {
		name       string
		updateErr  error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "開始日時が現在以前",
			updateErr:  usecase.ErrInvalidMaintenanceSchedule,
			wantStatus: http.StatusBadRequest,
			wantCode:   apierror.CodeBadRequest,
		},
		{
			name:       "メンテナンス中",
			updateErr:  usecase.ErrMaintenanceAlreadyStarted,
			wantStatus: http.StatusConflict,
			wantCode:   apierror.CodeConflict,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenanceUsecase := &systemMaintenanceUsecaseStub{updateErr: tt.updateErr}
			handler := NewSystemMaintenanceHandler(maintenanceUsecase)
			e := echo.New()
			req := httptest.NewRequestWithContext(
				context.Background(),
				http.MethodPut,
				"/internal/admin/maintenance",
				bytes.NewBufferString(`{"enabled":true,"comment":"更新予定","scheduled_start_at":"2026-07-26T15:00:00+09:00"}`),
			)
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set("userEntity", &entity.User{ID: 42})

			// When
			err := handler.Update(c)

			// Then
			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tt.wantStatus, apiErr.HTTPStatus)
			assert.Equal(t, tt.wantCode, apiErr.Code)
			assert.ErrorIs(t, apiErr.Internal, tt.updateErr)
		})
	}
}

func TestSystemMaintenanceHandler_CancelSchedule(t *testing.T) {
	updatedAt := time.Date(2026, 7, 26, 3, 30, 0, 0, time.UTC)
	tests := []struct {
		name string
		// Given: 前提条件
		updateErr error
		// Then: 期待する結果
		wantStatus int
	}{
		{name: "開始前の予約を取り消す", wantStatus: http.StatusOK},
		{name: "開始前の予約がなければ409", updateErr: usecase.ErrNoPendingMaintenanceSchedule, wantStatus: http.StatusConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			maintenanceUsecase := &systemMaintenanceUsecaseStub{
				state:     usecase.MaintenanceState{UpdatedAt: updatedAt},
				updateErr: tt.updateErr,
			}
			handler := NewSystemMaintenanceHandler(maintenanceUsecase)
			e := echo.New()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodDelete, "/internal/admin/maintenance/schedule", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.Set("userEntity", &entity.User{ID: 42})

			// When
			err := handler.CancelSchedule(c)

			// Then
			assert.Equal(t, 1, maintenanceUsecase.cancelCalls)
			assert.Equal(t, 42, maintenanceUsecase.actorUserID)
			assert.Zero(t, maintenanceUsecase.updateCalls)
			if tt.updateErr != nil {
				var apiErr *apierror.APIError
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tt.wantStatus, apiErr.HTTPStatus)
				assert.Equal(t, apierror.CodeConflict, apiErr.Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))
			assert.JSONEq(t, `{
				"status": "operational",
				"comment": "",
				"scheduled_start_at": null,
				"updated_at": "2026-07-26T03:30:00Z"
			}`, rec.Body.String())
		})
	}
}

var _ systemMaintenanceUsecase = (*systemMaintenanceUsecaseStub)(nil)
