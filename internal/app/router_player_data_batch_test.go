package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	internalhandler "github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	appmiddleware "github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

type stubPlayerDataBatchJobUsecase struct {
	startCalls *int
}

func (s stubPlayerDataBatchJobUsecase) StartFromAdmin(context.Context, entity.PlayerDataBatchJobRequester) (*entity.PlayerDataBatchJob, error) {
	*s.startCalls++
	return nil, context.Canceled
}

func (stubPlayerDataBatchJobUsecase) List(context.Context) ([]*entity.PlayerDataBatchJob, error) {
	return nil, nil
}

func (stubPlayerDataBatchJobUsecase) Get(context.Context, string) (*entity.PlayerDataBatchJob, error) {
	return nil, context.Canceled
}

func TestRegisterRoutes_プレイヤーデータ再計算バッチはADMINだけが操作できる(t *testing.T) {
	tests := []struct {
		name       string
		token      string
		method     string
		path       string
		wantStatus int
	}{
		{name: "ADMINは履歴を取得できる", token: "admin-token", method: http.MethodGet, path: "/internal/admin/player-data-batch/jobs", wantStatus: http.StatusOK},
		{name: "EDITORは履歴を取得できない", token: "editor-token", method: http.MethodGet, path: "/internal/admin/player-data-batch/jobs", wantStatus: http.StatusForbidden},
		{name: "PLAYERは履歴を取得できない", token: "player-token", method: http.MethodGet, path: "/internal/admin/player-data-batch/jobs", wantStatus: http.StatusForbidden},
		{name: "EDITORは実行できない", token: "editor-token", method: http.MethodPost, path: "/internal/admin/player-data-batch/jobs", wantStatus: http.StatusForbidden},
		{name: "PLAYERは実行できない", token: "player-token", method: http.MethodPost, path: "/internal/admin/player-data-batch/jobs", wantStatus: http.StatusForbidden},
		{name: "EDITORはジョブ詳細を取得できない", token: "editor-token", method: http.MethodGet, path: "/internal/admin/player-data-batch/jobs/0199", wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			startCalls := 0
			handlers := newAuthorizationTestHandlers()
			handlers.PlayerDataBatch = internalhandler.NewPlayerDataBatchHandler(stubPlayerDataBatchJobUsecase{startCalls: &startCalls})
			e := echo.New()
			e.HTTPErrorHandler = appmiddleware.CustomHTTPErrorHandler
			registerRoutes(e, handlers, stubFirebaseAuthenticator{}, stubFirebaseAuthenticator{}, nil, stubMaintenanceUsecase{}, config.Config{})
			req := httptest.NewRequestWithContext(context.Background(), tt.method, tt.path, nil)
			req.Header.Set(echo.HeaderAuthorization, "Bearer "+tt.token)
			rec := httptest.NewRecorder()

			// When
			e.ServeHTTP(rec, req)

			// Then
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Zero(t, startCalls)
		})
	}
}
