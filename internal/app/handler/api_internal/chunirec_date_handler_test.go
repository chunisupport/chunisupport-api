package api_internal

import (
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

func TestMapChunirecDateError_chunirecの状態を利用者が対処できるエラーに変換する(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantCode       string
		wantStatus     int
		wantRetryAfter string
	}{
		{name: "不正なユーザー名は400", err: entity.ErrChunirecDateUserName, wantCode: apierror.CodeBadRequest, wantStatus: http.StatusBadRequest},
		{name: "存在しないユーザーは404", err: entity.ErrChunirecDateUserNotFound, wantCode: apierror.CodeChunirecUserNotFound, wantStatus: http.StatusNotFound},
		{name: "非公開ユーザーは403", err: entity.ErrChunirecDateUserProtected, wantCode: apierror.CodeChunirecUserProtected, wantStatus: http.StatusForbidden},
		{name: "運営者トークン未設定は503", err: entity.ErrChunirecDateUnavailable, wantCode: apierror.CodeServiceUnavailable, wantStatus: http.StatusServiceUnavailable},
		{name: "取得失敗は502", err: entity.ErrChunirecDateSource, wantCode: apierror.CodeInternalError, wantStatus: http.StatusBadGateway},
		{
			name:           "chunirecのレート制限は429とリセットまでの秒数",
			err:            &entity.ChunirecDateRateLimitError{RetryAt: time.Now().Add(90*time.Second + 900*time.Millisecond)},
			wantCode:       apierror.CodeTooManyRequests,
			wantStatus:     http.StatusTooManyRequests,
			wantRetryAfter: "91",
		},
		{
			name:           "リセット時刻を過ぎていても1秒待たせる",
			err:            &entity.ChunirecDateRateLimitError{RetryAt: time.Now().Add(-time.Minute)},
			wantCode:       apierror.CodeTooManyRequests,
			wantStatus:     http.StatusTooManyRequests,
			wantRetryAfter: "1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/internal/me/chunirec-date-correction/preview", nil)
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)

			err := mapChunirecDateError(c, tt.err)

			var apiErr *apierror.APIError
			require.True(t, errors.As(err, &apiErr))
			assert.Equal(t, tt.wantCode, apiErr.Code)
			assert.Equal(t, tt.wantStatus, apiErr.HTTPStatus)
			assert.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.wantRetryAfter, c.Response().Header().Get(echo.HeaderRetryAfter))
		})
	}
}
