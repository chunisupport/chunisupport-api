package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	internalhandler "github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	appmiddleware "github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/chunirecimport"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func TestRegisterRoutesChunirecDateCorrectionSharesPerUserRateLimit(t *testing.T) {
	handlers := newAuthorizationTestHandlers()
	// トークン未設定のクライアントは chunirec を呼ばずに503を返すため、制限枠だけを確かめられる。
	handlers.ChunirecDate = internalhandler.NewChunirecDateHandler(usecase.NewChunirecDateUsecase(nil, nil, nil, nil, chunirecimport.NewClient(""), nil))
	e := echo.New()
	e.HTTPErrorHandler = appmiddleware.CustomHTTPErrorHandler
	registerRoutes(e, handlers, stubFirebaseAuthenticator{}, stubFirebaseAuthenticator{}, nil, stubMaintenanceUsecase{}, config.Config{})

	for index := range info.ChunirecDateRateLimitRequests + 1 {
		path := "/internal/me/chunirec-date-correction/preview"
		body := `{"user_name":"chunirec-user"}`
		if index%2 == 1 {
			path = "/internal/me/chunirec-date-correction/apply"
			body = `{"user_name":"chunirec-user","preview_id":"x"}`
		}
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderAuthorization, "Bearer player-token")
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if index < info.ChunirecDateRateLimitRequests {
			assert.NotEqual(t, http.StatusTooManyRequests, rec.Code, index)
		} else {
			assert.Equal(t, http.StatusTooManyRequests, rec.Code, index)
		}
	}
}
