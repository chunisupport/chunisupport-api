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
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/testutil"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterRoutes_ULTIMAの追加と削除の権限と応答(t *testing.T) {
	const songID = "1234567890abcdef"
	for _, tt := range []struct {
		name   string
		token  string
		add    bool
		err    error
		status int
		code   string
	}{
		{name: "EDITORは追加できる", token: "editor-token", add: true, status: http.StatusNoContent},
		{name: "重複する追加は拒否する", token: "editor-token", add: true, err: entity.ErrUltimaAlreadyExists, status: http.StatusConflict, code: "ultima_already_exists"},
		{name: "EDITORは物理削除できない", token: "editor-token", status: http.StatusForbidden, code: "forbidden"},
		{name: "ADMINは物理削除できる", token: "admin-token", status: http.StatusNoContent},
		{name: "参照されている譜面は削除できない", token: "admin-token", err: repository.ErrUltimaInUse, status: http.StatusConflict, code: "ultima_in_use"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = NewCustomValidator()
			e.HTTPErrorHandler = appmiddleware.CustomHTTPErrorHandler
			called := false
			handlers := newAuthorizationTestHandlers()
			handlers.Song = internalhandler.NewSongHandler(&testutil.MockSongUsecase{
				UpdateSongsFunc: func(_ context.Context, requests []*usecase.UpdateSongInput) error {
					called = true
					require.Len(t, requests, 1)
					assert.Equal(t, songID, requests[0].DisplayID)
					assert.True(t, requests[0].CreateUltima)
					require.Contains(t, requests[0].Charts, "ULTIMA")
					assert.Equal(t, 14.5, requests[0].Charts["ULTIMA"].Const)
					return tt.err
				},
				DeleteUltimaChartFunc: func(_ context.Context, id string) error {
					called = true
					assert.Equal(t, songID, id)
					return tt.err
				},
			}, nil, nil, nil)
			registerRoutes(e, handlers, stubFirebaseAuthenticator{}, stubFirebaseAuthenticator{}, nil, stubMaintenanceUsecase{}, config.Config{})

			req := httptest.NewRequest(http.MethodDelete, "/internal/songs/"+songID+"/charts/ULTIMA", nil)
			if tt.add {
				body := `[{"id":"` + songID + `","title":"曲","artist":"作曲者","create_ultima":true,"charts":{"ULTIMA":{"const":14.5}}}]`
				req = httptest.NewRequest(http.MethodPut, "/internal/songs", strings.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			}
			req.Header.Set(echo.HeaderAuthorization, "Bearer "+tt.token)

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			require.Equal(t, tt.status, rec.Code)
			assert.Equal(t, tt.status != http.StatusForbidden, called)
			if tt.code != "" {
				assert.Contains(t, rec.Body.String(), tt.code)
			}
		})
	}
}
