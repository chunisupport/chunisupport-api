package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	internalhandler "github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	appmiddleware "github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

// stubFriendshipUsecase はフレンドの一覧取得と操作をすべて成功させるスタブです。
type stubFriendshipUsecase struct {
	usecase.FriendshipUsecase
}

func (stubFriendshipUsecase) ListFriends(context.Context, int) ([]*usecase.FriendshipUserOutput, error) {
	return nil, nil
}

func (stubFriendshipUsecase) SendRequest(context.Context, int, string) error { return nil }

func (stubFriendshipUsecase) AcceptRequest(context.Context, int, string) error { return nil }

func (stubFriendshipUsecase) RejectRequest(context.Context, int, string) error { return nil }

func (stubFriendshipUsecase) CancelRequest(context.Context, int, string) error { return nil }

func (stubFriendshipUsecase) Remove(context.Context, int, string) error { return nil }

// friendshipOperation はフレンド関係を変更するAPIの呼び出し方です。
type friendshipOperation struct {
	name   string
	method string
	path   string
	body   string
}

// friendshipOperations は指定した相手に対する、フレンド関係を変更するすべてのAPIを返します。
func friendshipOperations(username string) []friendshipOperation {
	return []friendshipOperation{
		{name: "申請", method: http.MethodPost, path: "/internal/friends/requests", body: `{"username":"` + username + `"}`},
		{name: "承認", method: http.MethodPost, path: "/internal/friends/requests/" + username + "/accept"},
		{name: "拒否", method: http.MethodPost, path: "/internal/friends/requests/" + username + "/reject"},
		{name: "取り消し", method: http.MethodDelete, path: "/internal/friends/requests/" + username},
		{name: "解除", method: http.MethodDelete, path: "/internal/friends/" + username},
	}
}

// newFriendshipTestServer は認証済みの通常アカウントでフレンドAPIを呼び出せるサーバーを返します。
func newFriendshipTestServer(friendshipUsecase usecase.FriendshipUsecase) *echo.Echo {
	handlers := newAuthorizationTestHandlers()
	handlers.Friendship = internalhandler.NewFriendshipHandler(friendshipUsecase)
	e := echo.New()
	e.Validator = NewCustomValidator()
	e.HTTPErrorHandler = appmiddleware.CustomHTTPErrorHandler
	registerRoutes(e, handlers, stubFirebaseAuthenticator{}, stubFirebaseAuthenticator{}, nil, stubMaintenanceUsecase{}, config.Config{})
	return e
}

func sendFriendshipOperation(e *echo.Echo, operation friendshipOperation) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), operation.method, operation.path, strings.NewReader(operation.body))
	req.Header.Set(echo.HeaderAuthorization, "Bearer player-token")
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestRegisterRoutes_フレンド操作はエンドポイントをまたいで回数を制限する(t *testing.T) {
	// Given: 通常アカウントが申請・承認・拒否・取り消し・解除を順に繰り返し、合計で上限まで呼び出す
	e := newFriendshipTestServer(stubFriendshipUsecase{})
	operations := friendshipOperations("frienduser")
	for i := range info.FriendshipOperationRateLimitRequests {
		rec := sendFriendshipOperation(e, operations[i%len(operations)])
		assert.Equal(t, http.StatusNoContent, rec.Code)
	}

	for _, operation := range operations {
		t.Run(operation.name+"は上限を超えると429を返す", func(t *testing.T) {
			// When
			rec := sendFriendshipOperation(e, operation)

			// Then
			assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		})
	}

	t.Run("一覧の取得は操作の上限に影響されない", func(t *testing.T) {
		// When
		rec := sendFriendshipOperation(e, friendshipOperation{method: http.MethodGet, path: "/internal/friends"})

		// Then
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
