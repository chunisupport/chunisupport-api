package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIPAndUsernameRateLimitMiddleware(t *testing.T) {
	e := setupEchoWithErrorHandler(t)
	limit := IPAndUsernameRateLimitMiddleware(RateLimitConfig{Requests: 1, Window: time.Minute})
	handler := limit(func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	request := func(ip, username string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/badges/users/"+username+"/rating", nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "username", Value: username}})
		if err := handler(c); err != nil {
			e.HTTPErrorHandler(c, err)
		}
		return rec.Code
	}

	assert.Equal(t, http.StatusOK, request("192.0.2.1", "alice"))
	assert.Equal(t, http.StatusTooManyRequests, request("192.0.2.1", "alice"))
	assert.Equal(t, http.StatusOK, request("192.0.2.1", "bob"))
	assert.Equal(t, http.StatusOK, request("192.0.2.2", "alice"))
}

func TestIPAndUsernameRateLimitMiddleware_保持キーが上限に達しても新しい組み合わせは拒否しない(t *testing.T) {
	// Given: 1つの送信元から別々のユーザー名を要求し、保持キーを上限まで埋める
	e := setupEchoWithErrorHandler(t)
	limit := IPAndUsernameRateLimitMiddleware(RateLimitConfig{Requests: 1, Window: time.Minute})
	handler := limit(func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	request := func(ip, username string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/badges/users/"+username+"/rating", nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "username", Value: username}})
		if err := handler(c); err != nil {
			e.HTTPErrorHandler(c, err)
		}
		return rec.Code
	}
	for i := range info.RateLimitStoreMaxKeys {
		require.Equal(t, http.StatusOK, request("192.0.2.1", fmt.Sprintf("user%d", i)))
	}

	// When / Then: 別の送信元の新しい組み合わせは通し、記録済みの組み合わせの制限は維持する
	assert.Equal(t, http.StatusOK, request("192.0.2.2", "victim"))
	assert.Equal(t, http.StatusTooManyRequests, request("192.0.2.1", "user0"))
}
