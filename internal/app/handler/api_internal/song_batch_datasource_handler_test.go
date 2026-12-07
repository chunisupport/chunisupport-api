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
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type songBatchDatasourceUsecaseStub struct {
	datasources []*entity.SongBatchDatasource
	err         error
	updateCalls int
	actorUserID int
	sourceType  songbatch.DataSourceType
	enabled     bool
	location    string
}

func (s *songBatchDatasourceUsecaseStub) List(context.Context) ([]*entity.SongBatchDatasource, error) {
	return s.datasources, s.err
}

func (s *songBatchDatasourceUsecaseStub) Update(_ context.Context, actorUserID int, sourceType songbatch.DataSourceType, enabled bool, location string) (*entity.SongBatchDatasource, error) {
	s.updateCalls++
	s.actorUserID = actorUserID
	s.sourceType = sourceType
	s.enabled = enabled
	s.location = location
	if s.err != nil {
		return nil, s.err
	}
	return s.datasources[0], nil
}

func newSongBatchDatasourceContext(method, sourceType, body string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(context.Background(), method, "/internal/admin/song-batch/datasources/"+sourceType, bytes.NewBufferString(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "type", Value: sourceType}})
	c.Set("userEntity", &entity.User{ID: 42})
	return c, rec
}

func TestSongBatchDatasourceHandler_List(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	stub := &songBatchDatasourceUsecaseStub{datasources: []*entity.SongBatchDatasource{
		{Type: songbatch.DataSourceOfficial, Enabled: true, UpdatedAt: updatedAt},
		{Type: songbatch.DataSourceMainframe, Enabled: false, Location: "sheet-id", UpdatedAt: updatedAt},
	}}
	c, rec := newSongBatchDatasourceContext(http.MethodGet, "", "")

	// When
	err := NewSongBatchDatasourceHandler(stub).List(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))
	assert.JSONEq(t, `{"datasources":[
		{"type":"official","enabled":true,"can_disable":false,"location_kind":"URL","location":null,"updated_at":"2026-12-07T00:00:00Z"},
		{"type":"mainframe","enabled":false,"can_disable":true,"location_kind":"SHEET_ID","location":"sheet-id","updated_at":"2026-12-07T00:00:00Z"}
	]}`, rec.Body.String())
}

func TestSongBatchDatasourceHandler_Update(t *testing.T) {
	// Given
	stub := &songBatchDatasourceUsecaseStub{datasources: []*entity.SongBatchDatasource{
		{Type: songbatch.DataSourceMainframe, Enabled: false, Location: "new-sheet", UpdatedAt: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)},
	}}
	c, rec := newSongBatchDatasourceContext(http.MethodPut, "mainframe", `{"enabled":false,"location":"new-sheet"}`)

	// When
	err := NewSongBatchDatasourceHandler(stub).Update(c)

	// Then
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 42, stub.actorUserID)
	assert.Equal(t, songbatch.DataSourceMainframe, stub.sourceType)
	assert.False(t, stub.enabled)
	assert.Equal(t, "new-sheet", stub.location)
	assert.JSONEq(t, `{"type":"mainframe","enabled":false,"can_disable":true,"location_kind":"SHEET_ID","location":"new-sheet","updated_at":"2026-12-07T00:00:00Z"}`, rec.Body.String())
}

func TestSongBatchDatasourceHandler_Update_エラー(t *testing.T) {
	tests := []struct {
		name       string
		sourceType string
		body       string
		err        error
		wantCode   int
		wantCalls  int
	}{
		{name: "未定義のデータソースは404", sourceType: "unknown", body: `{"enabled":true,"location":"x"}`, wantCode: http.StatusNotFound},
		{name: "enabled未指定は400", sourceType: "mainframe", body: `{"location":"x"}`, wantCode: http.StatusBadRequest},
		{name: "location未指定は400", sourceType: "mainframe", body: `{"enabled":true}`, wantCode: http.StatusBadRequest},
		{name: "未知のフィールドは400", sourceType: "mainframe", body: `{"enabled":true,"location":"x","x":1}`, wantCode: http.StatusBadRequest},
		{name: "不正な取得先は400", sourceType: "mainframe", body: `{"enabled":true,"location":"a/b"}`, err: entity.ErrSongBatchDatasourceLocationInvalid, wantCode: http.StatusBadRequest, wantCalls: 1},
		{name: "保存の失敗は500", sourceType: "mainframe", body: `{"enabled":true,"location":"x"}`, err: errors.New("save failed"), wantCode: http.StatusInternalServerError, wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			stub := &songBatchDatasourceUsecaseStub{err: tt.err}
			c, _ := newSongBatchDatasourceContext(http.MethodPut, tt.sourceType, tt.body)

			// When
			err := NewSongBatchDatasourceHandler(stub).Update(c)

			// Then
			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tt.wantCode, apiErr.HTTPStatus)
			assert.Equal(t, tt.wantCalls, stub.updateCalls)
		})
	}
}
