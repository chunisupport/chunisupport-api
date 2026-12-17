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
		{name: "不正なトークンは400", err: entity.ErrChunirecDateToken, wantCode: apierror.CodeBadRequest, wantStatus: http.StatusBadRequest},
		{name: "取得失敗は502", err: entity.ErrChunirecDateSource, wantCode: apierror.CodeInternalError, wantStatus: http.StatusBadGateway},
		{
			// 秒数の計算は TestRetryAfterSeconds で固定時刻を使って確かめる。
			name:           "chunirecのレート制限は429とRetry-After",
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

func TestRetryAfterSeconds_リセットまでの秒数を切り上げ最小1秒にする(t *testing.T) {
	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		retryAt time.Time
		want    int
	}{
		{name: "端数は切り上げる", retryAt: now.Add(90*time.Second + 500*time.Millisecond), want: 91},
		{name: "ちょうどの秒数はそのまま", retryAt: now.Add(90 * time.Second), want: 90},
		{name: "リセット時刻を過ぎていても1秒待たせる", retryAt: now.Add(-time.Minute), want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, retryAfterSeconds(tt.retryAt, now))
		})
	}
}

func TestToChunirecDateHistoryDTO_ランプがなければnullにする(t *testing.T) {
	updatedAt := time.Date(2021, 3, 4, 5, 6, 7, 0, time.UTC)
	tests := []struct {
		name string
		// Given: 追加する履歴のランプ
		comboLamp, fullChain string
		// Then: 応答のランプ
		wantComboLamp, wantFullChain *string
	}{
		{name: "NONEはnullにする", comboLamp: "NONE", fullChain: "NONE"},
		{name: "ランプがあれば名前を返す", comboLamp: "FULL COMBO", fullChain: "FULL CHAIN GOLD", wantComboLamp: new("FULL COMBO"), wantFullChain: new("FULL CHAIN GOLD")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got := toChunirecDateHistoryDTO(entity.ChunirecDateHistory{
				ID: "song", Title: "曲", Difficulty: "MASTER", Score: 1000000,
				ClearLamp: "CLEAR", ComboLamp: tt.comboLamp, FullChain: tt.fullChain, UpdatedAt: updatedAt,
			})

			// Then
			assert.Equal(t, chunirecDateHistoryDTO{
				ID: "song", Title: "曲", Difficulty: "MASTER", Score: 1000000,
				ClearLamp: "CLEAR", ComboLamp: tt.wantComboLamp, FullChain: tt.wantFullChain, UpdatedAt: updatedAt,
			}, got)
		})
	}
}
