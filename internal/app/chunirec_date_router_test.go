package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	internalhandler "github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	appmiddleware "github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/chunirecimport"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

type blockingChunirecDateSource struct {
	entered chan struct{}
	release chan struct{}
}

func (s *blockingChunirecDateSource) Fetch(ctx context.Context, _ string) ([]entity.ChunirecDateRecord, error) {
	s.entered <- struct{}{}
	select {
	case <-s.release:
	case <-ctx.Done():
	}
	return nil, errors.New("stopped")
}

func TestRegisterRoutesChunirecDateCorrectionSharesPerUserRateLimit(t *testing.T) {
	handlers := newAuthorizationTestHandlers()
	// 空トークンは chunirec を呼ばずに400を返すため、制限枠だけを確かめられる。
	handlers.ChunirecDate = internalhandler.NewChunirecDateHandler(usecase.NewChunirecDateUsecase(nil, nil, nil, nil, chunirecimport.NewClient(), nil))
	e := echo.New()
	e.HTTPErrorHandler = appmiddleware.CustomHTTPErrorHandler
	registerRoutes(e, handlers, stubFirebaseAuthenticator{}, stubFirebaseAuthenticator{}, nil, stubMaintenanceUsecase{}, config.Config{})

	for index := range info.ChunirecDateRateLimitRequests + 1 {
		path := "/internal/me/chunirec-date-correction/preview"
		body := `{"token":""}`
		if index%2 == 1 {
			path = "/internal/me/chunirec-date-correction/apply"
			body = `{"token":"","preview_id":"x"}`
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

func TestRegisterRoutesChunirecDateCorrectionDoesNotExhaustDataTransferConcurrency(t *testing.T) {
	// Given: chunirec日付補正が全体の同時実行枠を使い切っている状態
	source := &blockingChunirecDateSource{
		entered: make(chan struct{}, info.ChunirecDateConcurrencyGlobal),
		release: make(chan struct{}),
	}
	handlers := newAuthorizationTestHandlers()
	handlers.ChunirecDate = internalhandler.NewChunirecDateHandler(usecase.NewChunirecDateUsecase(nil, nil, nil, nil, source, nil))
	handlers.DataTransfer = internalhandler.NewDataTransferHandler(stubDataTransferUsecase{})
	e := echo.New()
	e.HTTPErrorHandler = appmiddleware.CustomHTTPErrorHandler
	registerRoutes(e, handlers, stubFirebaseAuthenticator{}, stubFirebaseAuthenticator{}, nil, stubMaintenanceUsecase{}, config.Config{})

	var wg sync.WaitGroup
	for i := range info.ChunirecDateConcurrencyGlobal {
		wg.Go(func() {
			req := httptest.NewRequest(http.MethodPost, "/internal/me/chunirec-date-correction/preview", bytes.NewBufferString(`{"token":"valid-token"}`))
			req.RemoteAddr = fmt.Sprintf("203.0.113.%d:12345", i+1)
			req.Header.Set(echo.HeaderAuthorization, "Bearer player-token")
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			e.ServeHTTP(httptest.NewRecorder(), req)
		})
		<-source.entered
	}
	defer func() {
		close(source.release)
		wg.Wait()
	}()

	// When: chunirec日付補正の追加リクエストと、データ移行エクスポートをそれぞれ送る
	chunirecOverflowReq := httptest.NewRequest(http.MethodPost, "/internal/me/chunirec-date-correction/preview", bytes.NewBufferString(`{"token":"valid-token"}`))
	chunirecOverflowReq.RemoteAddr = "203.0.113.99:12345"
	chunirecOverflowReq.Header.Set(echo.HeaderAuthorization, "Bearer player-token")
	chunirecOverflowReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	chunirecOverflowRec := httptest.NewRecorder()
	e.ServeHTTP(chunirecOverflowRec, chunirecOverflowReq)

	transferReq := httptest.NewRequest(http.MethodPost, "/internal/me/data-transfer/export", bytes.NewBufferString(`{}`))
	transferReq.RemoteAddr = "203.0.113.100:12345"
	transferReq.Header.Set(echo.HeaderAuthorization, "Bearer player-token")
	transferRec := httptest.NewRecorder()
	e.ServeHTTP(transferRec, transferReq)

	// Then: chunirec日付補正の上限超過は429になるが、データ移行は巻き添えで429にならない
	assert.Equal(t, http.StatusTooManyRequests, chunirecOverflowRec.Code)
	assert.NotEqual(t, http.StatusTooManyRequests, transferRec.Code)
}
