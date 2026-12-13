package middleware

import (
	"strconv"
	"sync"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/labstack/echo/v5"
)

// RateLimitConfig はレートリミットの設定を保持します
type RateLimitConfig struct {
	// Requests は時間枠内に許可されるリクエスト数です
	Requests int
	// Window は時間枠です
	Window time.Duration
	// RefundWhenMarked が true の場合、ハンドラーが MarkRateLimitRefund を呼んだリクエストの消費を取り消します。
	// 本人確認を求めるだけで処理を行わなかった応答のように、続けて送られる正規の再送を締め出さないために使います。
	// 取り消せる経路では取り消しを乱用されないよう、同じ経路に取り消さない別の制限を重ねてください。
	RefundWhenMarked bool
}

// MarkRateLimitRefund は、このリクエストで消費した回数を RefundWhenMarked のレートリミットへ返すよう印を付けます。
func MarkRateLimitRefund(c *echo.Context) {
	c.Set(contextKeyRateLimitRefund, true)
}

// isRateLimitRefundMarked は MarkRateLimitRefund で印が付いたリクエストかを返します。
func isRateLimitRefundMarked(c *echo.Context) bool {
	marked, _ := c.Get(contextKeyRateLimitRefund).(bool)
	return marked
}

// rateLimitEntry はFixed Window方式のレートリミット情報を保持します
type rateLimitEntry struct {
	Count       int
	WindowStart time.Time
	Limit       int
}

// FixedWindowStore はFixed Window方式のレートリミットストアです
type FixedWindowStore struct {
	mu          sync.RWMutex
	entries     map[string]*rateLimitEntry
	window      time.Duration
	maxKeys     int
	nextCleanup time.Time
	// allowUntrackedWhenFull が true のストアは、保持キー数が上限に達したとき新しい識別子を記録せずに通します。
	// 上限到達時に新規キーを拒否すると、キーを大量に作れる相手に全利用者を締め出されるためです。
	// より粗い単位の制限やTurnstileなど、別の歯止めが同じ経路にある場合に限って使います。
	allowUntrackedWhenFull bool
}

// NewFixedWindowStore は新しいFixedWindowStoreを作成します
func NewFixedWindowStore(window time.Duration) *FixedWindowStore {
	return &FixedWindowStore{
		entries:     make(map[string]*rateLimitEntry),
		window:      window,
		maxKeys:     info.RateLimitStoreMaxKeys,
		nextCleanup: time.Now().Add(window),
	}
}

// Allow はリクエストを許可するか判定し、残り回数とリセット時刻を返します
func (s *FixedWindowStore) Allow(identifier string, limit int) (allowed bool, remaining int, resetTime time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if !now.Before(s.nextCleanup) {
		s.cleanupExpired(now)
		s.nextCleanup = now.Add(s.window)
	}
	entry, exists := s.entries[identifier]

	if !exists && len(s.entries) >= s.maxKeys {
		if s.allowUntrackedWhenFull {
			return true, limit, s.nextCleanup
		}
		return false, 0, s.nextCleanup
	}
	if !exists || now.Sub(entry.WindowStart) >= s.window {
		entry = &rateLimitEntry{
			Count:       0,
			WindowStart: now,
			Limit:       limit,
		}
		s.entries[identifier] = entry
	} else {
		// 権限変更で上限だけが変わった場合も、同一時間枠の消費済み回数と開始時刻は維持する。
		// 枠を作り直すと降格直後にカウントが消え、制限を回避できてしまう。
		entry.Limit = limit
	}

	resetTime = entry.WindowStart.Add(s.window)

	if entry.Count >= entry.Limit {
		return false, 0, resetTime
	}

	entry.Count++
	remaining = entry.Limit - entry.Count

	return true, remaining, resetTime
}

// Refund は Allow で消費した1回分を取り消します。
// resetTime には Allow が返したリセット時刻を渡し、時間枠が切り替わっていた場合は新しい枠の回数を減らしません。
func (s *FixedWindowStore) Refund(identifier string, resetTime time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, exists := s.entries[identifier]
	if !exists || entry.Count == 0 || !entry.WindowStart.Add(s.window).Equal(resetTime) {
		return
	}
	entry.Count--
}

func (s *FixedWindowStore) cleanupExpired(now time.Time) {
	for key, entry := range s.entries {
		if now.Sub(entry.WindowStart) >= s.window {
			delete(s.entries, key)
		}
	}
}

// APIRateLimitMiddleware は外部API向けのレートリミットミドルウェアを提供します。
// ADMINアカウントはadminLimit、EDITOR/EXTDEVアカウントはeditorLimit、それ以外はnormalLimitが適用されます。
// レスポンスにX-RateLimit-*ヘッダーを追加します。
// このミドルウェアはAPITokenMiddlewareの後に使用することを想定しています。
func APIRateLimitMiddleware(normalLimit, editorLimit, adminLimit int, window time.Duration) echo.MiddlewareFunc {
	store := NewFixedWindowStore(window)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			userObj := c.Get(contextKeyUserEntity)
			if userObj == nil {
				return apierror.ErrUnauthorized
			}
			user, ok := userObj.(*entity.User)
			if !ok {
				return apierror.ErrUnauthorized
			}

			identifier := strconv.Itoa(user.ID)

			limit := normalLimit
			switch user.AccountTypeID {
			case info.AccountTypeAdmin:
				limit = adminLimit
			case info.AccountTypeEditor, info.AccountTypeExtDev:
				limit = editorLimit
			}

			allowed, remaining, resetTime := store.Allow(identifier, limit)

			c.Response().Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
			c.Response().Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			c.Response().Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetTime.Unix(), 10))

			if !allowed {
				return apierror.ErrTooManyRequests
			}

			return next(c)
		}
	}
}

// IPRateLimitMiddleware はIPアドレスベースのレートリミットミドルウェアを提供します。
// 未認証ユーザーのエンドポイント保護などに使用します。
// このミドルウェアはヘッダーを追加しません（外部APIのみヘッダー追加）。
// 送信元は大量に用意できるため、保持キーが上限に達しても新しい送信元を拒否しません（全利用者の締め出しを防ぐため）。
// 適用先はTurnstile、一時データの件数・容量上限、同時実行数の上限など別の歯止めを持つ経路に限ります。
func IPRateLimitMiddleware(config RateLimitConfig) echo.MiddlewareFunc {
	store := NewFixedWindowStore(config.Window)
	store.allowUntrackedWhenFull = true

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			identifier := ClientIPKey(c)

			allowed, _, _ := store.Allow(identifier, config.Requests)

			if !allowed {
				return apierror.ErrTooManyRequests
			}

			return next(c)
		}
	}
}

// UserRateLimitMiddleware はユーザーIDベースのレートリミットミドルウェアを提供します。
// 認証済みユーザー向けエンドポイントの保護に使用します。
// config.RefundWhenMarked が true の場合、ハンドラーが MarkRateLimitRefund を呼んだリクエストは回数に数えません。
func UserRateLimitMiddleware(config RateLimitConfig) echo.MiddlewareFunc {
	store := NewFixedWindowStore(config.Window)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			user, ok := c.Get(contextKeyUserEntity).(*entity.User)
			if !ok || user == nil {
				return apierror.ErrUnauthorized
			}

			identifier := strconv.Itoa(user.ID)

			allowed, _, resetTime := store.Allow(identifier, config.Requests)
			if !allowed {
				return apierror.ErrTooManyRequests
			}

			err := next(c)
			if config.RefundWhenMarked && isRateLimitRefundMarked(c) {
				store.Refund(identifier, resetTime)
			}
			return err
		}
	}
}

// AnonymousIPRateLimitMiddleware は未認証ユーザーにのみIPベースのレートリミットを適用します。
// 保持キーが上限に達したときの扱いは IPRateLimitMiddleware と同じです。
func AnonymousIPRateLimitMiddleware(config RateLimitConfig) echo.MiddlewareFunc {
	store := NewFixedWindowStore(config.Window)
	store.allowUntrackedWhenFull = true

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			userObj := c.Get(contextKeyUserEntity)
			if userObj != nil {
				if _, ok := userObj.(*entity.User); !ok {
					return apierror.ErrUnauthorized
				}
				return next(c)
			}

			identifier := ClientIPKey(c)

			allowed, _, _ := store.Allow(identifier, config.Requests)
			if !allowed {
				return apierror.ErrTooManyRequests
			}

			return next(c)
		}
	}
}

// AuthenticatedUserRateLimitMiddleware は認証済みユーザーにのみユーザーIDベースのレートリミットを適用します。
// Bearer任意の公開GETでは未認証時の制限をAnonymousIPRateLimitMiddlewareが担うため、未認証リクエストは数えません。
// 内部APIの参照系で1つのインスタンスを共有し、エンドポイントをまたいだユーザー単位の上限とします。
func AuthenticatedUserRateLimitMiddleware(config RateLimitConfig) echo.MiddlewareFunc {
	store := NewFixedWindowStore(config.Window)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			userObj := c.Get(contextKeyUserEntity)
			if userObj == nil {
				return next(c)
			}
			user, ok := userObj.(*entity.User)
			if !ok {
				return apierror.ErrUnauthorized
			}

			allowed, _, _ := store.Allow(strconv.Itoa(user.ID), config.Requests)
			if !allowed {
				return apierror.ErrTooManyRequests
			}

			return next(c)
		}
	}
}
