package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupEchoWithErrorHandler はテスト用にエラーハンドラーを設定したEchoインスタンスを作成します
func setupEchoWithErrorHandler(t *testing.T) *echo.Echo {
	t.Helper()

	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		if response, _ := echo.UnwrapResponse(c.Response()); response != nil && response.Committed {
			return
		}
		if apiErr, ok := err.(*apierror.APIError); ok {
			c.JSON(apiErr.HTTPStatus, map[string]any{
				"error": map[string]any{
					"status": apiErr.HTTPStatus,
					"code":   apiErr.Code,
				},
			})
			return
		}
		echo.DefaultHTTPErrorHandler(true)(c, err)
	}
	return e
}

// setupUserRateLimitTest はユーザーIDベースのレートリミットテスト用に共通のセットアップを行います
func setupUserRateLimitTest(t *testing.T) (*echo.Echo, echo.HandlerFunc) {
	t.Helper()

	e := setupEchoWithErrorHandler(t)
	config := RateLimitConfig{
		Requests: 1,
		Window:   1 * time.Second,
	}
	middleware := UserRateLimitMiddleware(config)
	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})
	return e, handler
}

// performUserRateLimitRequest はユーザーIDベースのレートリミット用にリクエストを実行します
func performUserRateLimitRequest(t *testing.T, e *echo.Echo, handler echo.HandlerFunc, userEntity any) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	if userEntity != nil {
		c.Set("userEntity", userEntity)
	}

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	return rec
}

func TestAPIRateLimitMiddleware_ADMINには管理者用上限を適用する(t *testing.T) {
	e := setupEchoWithErrorHandler(t)

	const adminLimit = 3
	middleware := APIRateLimitMiddleware(2, 50, adminLimit, 1*time.Minute)

	adminUser := &entity.User{
		ID:            1,
		AccountTypeID: info.AccountTypeAdmin,
	}

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	performRequest := func() *httptest.ResponseRecorder {
		t.Helper()

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", adminUser)

		if err := handler(c); err != nil {
			e.HTTPErrorHandler(c, err)
		}
		return rec
	}

	for i, expectedRemaining := range []string{"2", "1", "0"} {
		rec := performRequest()
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
		assert.Equal(t, expectedRemaining, rec.Header().Get("X-RateLimit-Remaining"), "リクエスト回数: %d", i+1)
		assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Reset"))
	}

	rec := performRequest()
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
}

func TestAPIRateLimitMiddleware_NonAdminLimited(t *testing.T) {
	// ADMIN以外のユーザーはレートリミットを受ける
	e := setupEchoWithErrorHandler(t)

	middleware := APIRateLimitMiddleware(3, 50, 10000, 1*time.Minute)

	playerUser := &entity.User{
		ID:            100, // 他のテストと衝突しないIDを使用
		AccountTypeID: info.AccountTypePlayer,
	}

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	// 制限回数までは成功
	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", playerUser)

		err := handler(c)
		if err != nil {
			e.HTTPErrorHandler(c, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)

		// ヘッダーが設定されていることを確認
		assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
		assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Remaining"))
		assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Reset"))
	}

	// 制限を超えると429エラー
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", playerUser)

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// 429エラー時もヘッダーが設定されていることを確認
	assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
	assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Reset"))
}

func TestAPIRateLimitMiddleware_EditorHasSeparateLimit(t *testing.T) {
	// EDITORユーザーはeditorLimitが適用され、超過時に429を返す
	e := setupEchoWithErrorHandler(t)

	// normalLimit=2, editorLimit=3, adminLimit=10000
	middleware := APIRateLimitMiddleware(2, 3, 10000, 1*time.Minute)

	editorUser := &entity.User{
		ID:            200,
		AccountTypeID: info.AccountTypeEditor,
	}

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	// 通常の制限（2回）を超えてもeditorLimit（3回）までは成功
	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", editorUser)

		err := handler(c)
		if err != nil {
			e.HTTPErrorHandler(c, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	// editorLimit（3回）を超えると429エラー
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", editorUser)

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
}

func TestAPIRateLimitMiddleware_ExtDevHasEditorLimit(t *testing.T) {
	// EXTDEVユーザーもeditorLimitが適用され、超過時に429を返す
	e := setupEchoWithErrorHandler(t)

	middleware := APIRateLimitMiddleware(2, 3, 10000, 1*time.Minute)

	extDevUser := &entity.User{
		ID:            210,
		AccountTypeID: info.AccountTypeExtDev,
	}

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", extDevUser)

		err := handler(c)
		if err != nil {
			e.HTTPErrorHandler(c, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", extDevUser)

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
}

func TestAPIRateLimitMiddleware_DifferentUsersHaveSeparateLimits(t *testing.T) {
	// 異なるユーザーは別々のレートリミットを持つ
	e := setupEchoWithErrorHandler(t)

	middleware := APIRateLimitMiddleware(2, 50, 10000, 1*time.Minute)

	user1 := &entity.User{
		ID:            300, // 他のテストと衝突しないIDを使用
		AccountTypeID: info.AccountTypePlayer,
	}
	user2 := &entity.User{
		ID:            400, // 他のテストと衝突しないIDを使用
		AccountTypeID: info.AccountTypePlayer,
	}

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	// ユーザー1が制限回数までリクエスト
	for range 2 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user1)

		err := handler(c)
		if err != nil {
			e.HTTPErrorHandler(c, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	// ユーザー1は制限超過
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", user1)

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// ユーザー2はまだリクエスト可能
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	c.Set("userEntity", user2)

	err = handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestAPIRateLimitMiddleware_NoUserEntity(t *testing.T) {
	// ユーザー情報がない場合は認証エラー
	e := setupEchoWithErrorHandler(t)

	middleware := APIRateLimitMiddleware(10, 50, 10000, 1*time.Minute)

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	// userEntityを設定しない

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAPIRateLimitMiddleware_InvalidUserEntity(t *testing.T) {
	// ユーザー情報が不正な型の場合は認証エラー
	e := setupEchoWithErrorHandler(t)

	middleware := APIRateLimitMiddleware(10, 50, 10000, 1*time.Minute)

	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", "invalid_type")

	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestUserRateLimitMiddleware_SameUserLimited(t *testing.T) {
	e, handler := setupUserRateLimitTest(t)

	user := &entity.User{
		ID:            500,
		AccountTypeID: info.AccountTypePlayer,
	}

	rec := performUserRateLimitRequest(t, e, handler, user)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = performUserRateLimitRequest(t, e, handler, user)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestUserRateLimitMiddleware_DifferentUsersHaveSeparateLimits(t *testing.T) {
	e, handler := setupUserRateLimitTest(t)

	user1 := &entity.User{
		ID:            600,
		AccountTypeID: info.AccountTypePlayer,
	}
	user2 := &entity.User{
		ID:            700,
		AccountTypeID: info.AccountTypePlayer,
	}

	rec := performUserRateLimitRequest(t, e, handler, user1)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = performUserRateLimitRequest(t, e, handler, user1)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	rec = performUserRateLimitRequest(t, e, handler, user2)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestUserRateLimitMiddleware_返却の印が付いたリクエスト(t *testing.T) {
	tests := []struct {
		name string
		// Given: 前提条件
		refundWhenMarked bool
		// Then: 期待する結果
		wantSecondStatus int
	}{
		{
			name:             "返却を有効にした制限では回数に数えない",
			refundWhenMarked: true,
			wantSecondStatus: http.StatusOK,
		},
		{
			name:             "返却を有効にしていない制限では回数に数える",
			refundWhenMarked: false,
			wantSecondStatus: http.StatusTooManyRequests,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 1回目だけ返却の印を付けるハンドラー
			e := setupEchoWithErrorHandler(t)
			calls := 0
			handler := UserRateLimitMiddleware(RateLimitConfig{
				Requests:         1,
				Window:           time.Minute,
				RefundWhenMarked: tt.refundWhenMarked,
			})(func(c *echo.Context) error {
				calls++
				if calls == 1 {
					MarkRateLimitRefund(c)
				}
				return c.String(http.StatusOK, "OK")
			})
			user := &entity.User{ID: 800, AccountTypeID: info.AccountTypePlayer}

			// When
			first := performUserRateLimitRequest(t, e, handler, user)
			second := performUserRateLimitRequest(t, e, handler, user)
			third := performUserRateLimitRequest(t, e, handler, user)

			// Then: 返却されるのは印を付けたリクエストの1回分だけ
			assert.Equal(t, http.StatusOK, first.Code)
			assert.Equal(t, tt.wantSecondStatus, second.Code)
			assert.Equal(t, http.StatusTooManyRequests, third.Code)
		})
	}
}

func TestUserRateLimitMiddleware_NoUserEntity(t *testing.T) {
	e, handler := setupUserRateLimitTest(t)

	rec := performUserRateLimitRequest(t, e, handler, nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestUserRateLimitMiddleware_InvalidUserEntity(t *testing.T) {
	e, handler := setupUserRateLimitTest(t)

	rec := performUserRateLimitRequest(t, e, handler, "invalid")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestIPRateLimitMiddleware(t *testing.T) {
	e := setupEchoWithErrorHandler(t)

	// 1秒間に3回までのリクエストを許可する設定
	config := RateLimitConfig{
		Requests: 3,
		Window:   1 * time.Second,
	}
	middleware := IPRateLimitMiddleware(config)
	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	// IPアドレスを設定 (RemoteAddr)
	testIP := "192.0.2.100:1234"

	// 1回目: OK
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = testIP
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusOK, rec.Code)

	// 2回目: OK
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = testIP
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	err = handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusOK, rec.Code)

	// 3回目: OK
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = testIP
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	err = handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusOK, rec.Code)

	// 4回目: NG (Too Many Requests)
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = testIP
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	err = handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// 別のIPからのリクエスト: OK
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "192.0.2.200:1234"
	rec2 := httptest.NewRecorder()
	c2 := e.NewContext(req2, rec2)
	err = handler(c2)
	if err != nil {
		e.HTTPErrorHandler(c2, err)
	}
	assert.Equal(t, http.StatusOK, rec2.Code)
}

func TestIPRateLimitMiddleware_IPExtractor未設定ではRemoteAddrを使用する(t *testing.T) {
	e := setupEchoWithErrorHandler(t)

	config := RateLimitConfig{
		Requests: 1,
		Window:   1 * time.Minute,
	}
	middleware := IPRateLimitMiddleware(config)
	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	performRequest := func(remoteAddr, forwardedFor string) *httptest.ResponseRecorder {
		t.Helper()

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remoteAddr
		req.Header.Set("X-Forwarded-For", forwardedFor)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := handler(c); err != nil {
			e.HTTPErrorHandler(c, err)
		}
		return rec
	}

	first := performRequest("192.0.2.1:10001", "203.0.113.100")
	second := performRequest("192.0.2.2:10002", "203.0.113.100")
	sameRemoteAddr := performRequest("192.0.2.1:10003", "203.0.113.200")

	assert.Equal(t, http.StatusOK, first.Code)
	assert.Equal(t, http.StatusOK, second.Code)
	assert.Equal(t, http.StatusTooManyRequests, sameRemoteAddr.Code)
}

func TestIPRateLimitMiddlewares_保持キーが上限に達しても新しい送信元は拒否しない(t *testing.T) {
	tests := []struct {
		name       string
		middleware func(RateLimitConfig) echo.MiddlewareFunc
	}{
		{name: "IPRateLimitMiddleware", middleware: IPRateLimitMiddleware},
		{name: "AnonymousIPRateLimitMiddleware", middleware: AnonymousIPRateLimitMiddleware},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 別々の送信元からのアクセスで保持キーを上限まで埋める
			e := setupEchoWithErrorHandler(t)
			handler := tt.middleware(RateLimitConfig{Requests: 1, Window: time.Minute})(func(c *echo.Context) error {
				return c.NoContent(http.StatusOK)
			})
			request := func(ip string) int {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.RemoteAddr = ip + ":1234"
				rec := httptest.NewRecorder()
				c := e.NewContext(req, rec)
				if err := handler(c); err != nil {
					e.HTTPErrorHandler(c, err)
				}
				return rec.Code
			}
			for i := range info.RateLimitStoreMaxKeys {
				require.Equal(t, http.StatusOK, request(fmt.Sprintf("10.%d.%d.%d", i>>16&0xff, i>>8&0xff, i&0xff)))
			}

			// When / Then: 新しい送信元は通し、記録済みの送信元の制限は維持する
			assert.Equal(t, http.StatusOK, request("192.0.2.200"))
			assert.Equal(t, http.StatusTooManyRequests, request("10.0.0.0"))
		})
	}
}

func TestAnonymousIPRateLimitMiddleware_AnonymousLimited(t *testing.T) {
	e := setupEchoWithErrorHandler(t)

	config := RateLimitConfig{
		Requests: 2,
		Window:   1 * time.Minute,
	}
	middleware := AnonymousIPRateLimitMiddleware(config)
	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	testIP := "192.0.2.100:1234"

	for range 2 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = testIP
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		err := handler(c)
		if err != nil {
			e.HTTPErrorHandler(c, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = testIP
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := handler(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestAnonymousIPRateLimitMiddleware_AuthenticatedSkipsLimit(t *testing.T) {
	e := setupEchoWithErrorHandler(t)

	config := RateLimitConfig{
		Requests: 1,
		Window:   1 * time.Minute,
	}
	middleware := AnonymousIPRateLimitMiddleware(config)
	handler := middleware(func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	user := &entity.User{
		ID:            1,
		AccountTypeID: info.AccountTypePlayer,
	}

	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.0.2.100:1234"
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		err := handler(c)
		if err != nil {
			e.HTTPErrorHandler(c, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}
}

func TestFixedWindowStore_Allow_同一時間枠で上限が変わってもカウントと開始時刻を維持する(t *testing.T) {
	// Given: 高い上限で2回消費した時間枠
	store := NewFixedWindowStore(time.Minute)
	const identifier = "rate-limit-user"

	allowed, remaining, resetTime := store.Allow(identifier, 10)
	require.True(t, allowed)
	assert.Equal(t, 9, remaining)

	allowed, remaining, sameReset := store.Allow(identifier, 10)
	require.True(t, allowed)
	assert.Equal(t, 8, remaining)
	assert.Equal(t, resetTime, sameReset)

	// When: 消費済み回数まで上限を引き下げる
	allowed, remaining, demotedReset := store.Allow(identifier, 2)

	// Then: 拒否し、拒否したリクエストではカウントを増やさない。時間枠も維持する
	assert.False(t, allowed)
	assert.Equal(t, 0, remaining)
	assert.Equal(t, resetTime, demotedReset)

	allowed, remaining, deniedAgainReset := store.Allow(identifier, 2)
	assert.False(t, allowed)
	assert.Equal(t, 0, remaining)
	assert.Equal(t, resetTime, deniedAgainReset)

	// When: 上限を引き上げる
	allowed, remaining, promotedReset := store.Allow(identifier, 4)

	// Then: 拒否分はカウントされず、残りは新しい上限から計算される
	assert.True(t, allowed)
	assert.Equal(t, 1, remaining)
	assert.Equal(t, resetTime, promotedReset)
}

func TestFixedWindowStore_Refund(t *testing.T) {
	tests := []struct {
		name string
		// Given: 前提条件
		identifier string
		resetShift time.Duration
		// Then: 期待する結果
		wantAllowed bool
	}{
		{
			name:        "同じ時間枠なら消費した1回分を戻す",
			identifier:  "user",
			wantAllowed: true,
		},
		{
			name:        "時間枠が切り替わっていれば新しい枠の回数を減らさない",
			identifier:  "user",
			resetShift:  time.Second,
			wantAllowed: false,
		},
		{
			name:        "記録のない識別子は何もしない",
			identifier:  "other",
			wantAllowed: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 上限まで消費した時間枠
			store := NewFixedWindowStore(time.Minute)
			allowed, _, resetTime := store.Allow("user", 1)
			require.True(t, allowed)

			// When
			store.Refund(tt.identifier, resetTime.Add(tt.resetShift))

			// Then
			allowed, _, _ = store.Allow("user", 1)
			assert.Equal(t, tt.wantAllowed, allowed)
		})
	}
}

func TestFixedWindowStore_Allow_キー数上限を超えても辞書が増え続けない(t *testing.T) {
	// Given: 2キーまで保持するストア
	store := NewFixedWindowStore(time.Minute)
	store.maxKeys = 2

	// When: 3つの送信元からアクセスする
	store.Allow("first", 10)
	store.Allow("second", 10)
	allowed, _, _ := store.Allow("third", 10)

	// Then: 既存キーを追い出さず、新規キーだけを拒否して上限内に収める
	assert.False(t, allowed)
	assert.Len(t, store.entries, 2)
	_, _, _ = store.Allow("first", 10)
	assert.Len(t, store.entries, 2)
}

func TestAPIRateLimitMiddleware_権限変更後は同一時間枠の現在の上限を適用する(t *testing.T) {
	tests := []struct {
		name         string
		normalLimit  int
		editorLimit  int
		adminLimit   int
		accountTypes []int
		wantStatuses []int
		wantLimits   []string
		wantRemains  []string
	}{
		{
			name:         "ADMINからPLAYERへ降格すると消費済み回数を超えた新しい上限で拒否する",
			normalLimit:  2,
			editorLimit:  50,
			adminLimit:   5,
			accountTypes: []int{info.AccountTypeAdmin, info.AccountTypeAdmin, info.AccountTypeAdmin, info.AccountTypePlayer},
			wantStatuses: []int{http.StatusOK, http.StatusOK, http.StatusOK, http.StatusTooManyRequests},
			wantLimits:   []string{"5", "5", "5", "2"},
			wantRemains:  []string{"4", "3", "2", "0"},
		},
		{
			name:         "EDITORからPLAYERへ降格すると残り回数を新しい上限で計算する",
			normalLimit:  4,
			editorLimit:  10,
			adminLimit:   100,
			accountTypes: []int{info.AccountTypeEditor, info.AccountTypeEditor, info.AccountTypePlayer, info.AccountTypePlayer, info.AccountTypePlayer},
			wantStatuses: []int{http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK, http.StatusTooManyRequests},
			wantLimits:   []string{"10", "10", "4", "4", "4"},
			wantRemains:  []string{"9", "8", "1", "0", "0"},
		},
		{
			name:         "PLAYERからEDITORへ昇格すると残りの枠を新しい上限まで使える",
			normalLimit:  2,
			editorLimit:  4,
			adminLimit:   100,
			accountTypes: []int{info.AccountTypePlayer, info.AccountTypePlayer, info.AccountTypeEditor, info.AccountTypeEditor, info.AccountTypeEditor},
			wantStatuses: []int{http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK, http.StatusTooManyRequests},
			wantLimits:   []string{"2", "2", "4", "4", "4"},
			wantRemains:  []string{"1", "0", "1", "0", "0"},
		},
		{
			name:         "PLAYERからADMINへ昇格すると残りの枠を新しい上限まで使える",
			normalLimit:  2,
			editorLimit:  4,
			adminLimit:   5,
			accountTypes: []int{info.AccountTypePlayer, info.AccountTypePlayer, info.AccountTypeAdmin, info.AccountTypeAdmin, info.AccountTypeAdmin, info.AccountTypeAdmin},
			wantStatuses: []int{http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK, http.StatusTooManyRequests},
			wantLimits:   []string{"2", "2", "5", "5", "5", "5"},
			wantRemains:  []string{"1", "0", "2", "1", "0", "0"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, len(tt.accountTypes), len(tt.wantStatuses))
			require.Equal(t, len(tt.accountTypes), len(tt.wantLimits))
			require.Equal(t, len(tt.accountTypes), len(tt.wantRemains))

			e := setupEchoWithErrorHandler(t)
			middleware := APIRateLimitMiddleware(tt.normalLimit, tt.editorLimit, tt.adminLimit, time.Minute)
			user := &entity.User{ID: 800}
			handler := middleware(func(c *echo.Context) error {
				return c.String(http.StatusOK, "OK")
			})

			var windowReset string
			for i, accountTypeID := range tt.accountTypes {
				user.AccountTypeID = accountTypeID

				req := httptest.NewRequest(http.MethodGet, "/", nil)
				rec := httptest.NewRecorder()
				c := e.NewContext(req, rec)
				c.Set("userEntity", user)

				err := handler(c)
				if err != nil {
					e.HTTPErrorHandler(c, err)
				}

				assert.Equal(t, tt.wantStatuses[i], rec.Code, "リクエスト回数: %d", i+1)
				assert.Equal(t, tt.wantLimits[i], rec.Header().Get("X-RateLimit-Limit"), "リクエスト回数: %d", i+1)
				assert.Equal(t, tt.wantRemains[i], rec.Header().Get("X-RateLimit-Remaining"), "リクエスト回数: %d", i+1)

				reset := rec.Header().Get("X-RateLimit-Reset")
				require.NotEmpty(t, reset, "リクエスト回数: %d", i+1)
				if i == 0 {
					windowReset = reset
					continue
				}
				// 権限変更で時間枠を作り直すと、降格直後に消費済み回数を回避できる
				assert.Equal(t, windowReset, reset, "リクエスト回数: %d", i+1)
			}
		})
	}
}

func TestAuthenticatedUserRateLimitMiddleware(t *testing.T) {
	tests := []struct {
		name string
		// Given: 上限2回の設定で送るリクエストのユーザー
		users []any
		// Then: 各リクエストの期待ステータス
		expected []int
	}{
		{
			name:     "同じ認証済みユーザーは上限を超えると429になる",
			users:    []any{&entity.User{ID: 1}, &entity.User{ID: 1}, &entity.User{ID: 1}},
			expected: []int{http.StatusOK, http.StatusOK, http.StatusTooManyRequests},
		},
		{
			name:     "異なる認証済みユーザーは別々に数える",
			users:    []any{&entity.User{ID: 1}, &entity.User{ID: 1}, &entity.User{ID: 2}},
			expected: []int{http.StatusOK, http.StatusOK, http.StatusOK},
		},
		{
			name:     "未認証リクエストは数えない",
			users:    []any{nil, nil, nil},
			expected: []int{http.StatusOK, http.StatusOK, http.StatusOK},
		},
		{
			name:     "不正なユーザー情報は401になる",
			users:    []any{"invalid"},
			expected: []int{http.StatusUnauthorized},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			e := setupEchoWithErrorHandler(t)
			handler := AuthenticatedUserRateLimitMiddleware(RateLimitConfig{
				Requests: 2,
				Window:   time.Minute,
			})(func(c *echo.Context) error {
				return c.String(http.StatusOK, "OK")
			})

			for i, user := range tt.users {
				// When
				rec := performUserRateLimitRequest(t, e, handler, user)

				// Then
				assert.Equal(t, tt.expected[i], rec.Code)
			}
		})
	}
}
