package middleware

import (
	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/labstack/echo/v5"
)

// IPAndUsernameRateLimitMiddleware はShields.ioの共有送信元IPで別ユーザーのバッジが制限を奪い合わないようにします。
// キーはユーザー名ごとに増えるため、少数の送信元からでも保持キーの上限まで埋められます。
// 上限到達時に新しい組み合わせを拒否すると全利用者のバッジが429になるため、記録せずに通します。
// 送信元ごとの総量は前段の IPRateLimitMiddleware で制限してください。
func IPAndUsernameRateLimitMiddleware(config RateLimitConfig) echo.MiddlewareFunc {
	store := NewFixedWindowStore(config.Window)
	store.allowUntrackedWhenFull = true

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			key := ClientIPKey(c) + "\x00" + c.Param("username")
			allowed, _, _ := store.Allow(key, config.Requests)
			if !allowed {
				return apierror.ErrTooManyRequests
			}
			return next(c)
		}
	}
}
