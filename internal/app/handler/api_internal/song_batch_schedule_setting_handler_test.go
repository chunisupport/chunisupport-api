package api_internal

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type songBatchScheduleSettingUsecaseStub struct {
	setting     *entity.SongBatchScheduleSetting
	err         error
	updateCalls int
	actorUserID int
	paused      bool
}

func (s *songBatchScheduleSettingUsecaseStub) Get(context.Context) (*entity.SongBatchScheduleSetting, error) {
	return s.setting, s.err
}

func (s *songBatchScheduleSettingUsecaseStub) Update(_ context.Context, actorUserID int, paused bool) (*entity.SongBatchScheduleSetting, error) {
	s.updateCalls++
	s.actorUserID = actorUserID
	s.paused = paused
	return s.setting, s.err
}

func newSongBatchScheduleSettingContext(method, body string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(context.Background(), method, "/internal/admin/song-batch/schedule", bytes.NewBufferString(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("userEntity", &entity.User{ID: 42})
	return c, rec
}

func newTestSongBatchScheduleSetting(t *testing.T, paused bool) *entity.SongBatchScheduleSetting {
	t.Helper()
	setting, err := entity.RestoreSongBatchScheduleSetting(entity.SongBatchScheduleSettingID, paused, nil, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return setting
}

func TestSongBatchScheduleSettingHandler_Get(t *testing.T) {
	// Given
	stub := &songBatchScheduleSettingUsecaseStub{setting: newTestSongBatchScheduleSetting(t, true)}
	c, rec := newSongBatchScheduleSettingContext(http.MethodGet, "")

	// When
	err := NewSongBatchScheduleSettingHandler(stub).Get(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.JSONEq(t, `{"paused":true,"updated_at":"2026-12-07T00:00:00Z"}`, rec.Body.String())
}

func TestSongBatchScheduleSettingHandler_Update(t *testing.T) {
	// Given
	stub := &songBatchScheduleSettingUsecaseStub{setting: newTestSongBatchScheduleSetting(t, true)}
	c, rec := newSongBatchScheduleSettingContext(http.MethodPut, `{"paused":true}`)

	// When
	err := NewSongBatchScheduleSettingHandler(stub).Update(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 42, stub.actorUserID)
	assert.True(t, stub.paused)
	assert.JSONEq(t, `{"paused":true,"updated_at":"2026-12-07T00:00:00Z"}`, rec.Body.String())
}

func TestSongBatchScheduleSettingHandler_Update_エラー(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		err       error
		wantCode  int
		wantCalls int
	}{
		{name: "paused未指定は400", body: `{}`, wantCode: http.StatusBadRequest},
		{name: "未知のフィールドは400", body: `{"paused":true,"x":1}`, wantCode: http.StatusBadRequest},
		{name: "保存の失敗は500", body: `{"paused":true}`, err: errors.New("save failed"), wantCode: http.StatusInternalServerError, wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			stub := &songBatchScheduleSettingUsecaseStub{err: tt.err}
			c, _ := newSongBatchScheduleSettingContext(http.MethodPut, tt.body)

			// When
			err := NewSongBatchScheduleSettingHandler(stub).Update(c)

			// Then
			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tt.wantCode, apiErr.HTTPStatus)
			assert.Equal(t, tt.wantCalls, stub.updateCalls)
		})
	}
}
