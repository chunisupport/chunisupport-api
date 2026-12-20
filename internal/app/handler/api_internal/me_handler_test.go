package api_internal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app"
	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// mockPlayerDataUsecase は usecase.PlayerDataUsecase のモックです。
type mockPlayerDataUsecase struct {
	mock.Mock
}

func (m *mockPlayerDataUsecase) Register(ctx context.Context, user *entity.User, payload *usecase.PlayerDataPayload, hash string) (*playerdataresult.Result, error) {
	args := m.Called(ctx, user, payload, hash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*playerdataresult.Result), args.Error(1)
}

func (m *mockPlayerDataUsecase) Delete(ctx context.Context, user *entity.User) error {
	args := m.Called(ctx, user)
	return args.Error(0)
}

func (m *mockPlayerDataUsecase) GetLatestUpdate(ctx context.Context, user *entity.User) (json.RawMessage, error) {
	args := m.Called(ctx, user)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(json.RawMessage), args.Error(1)
}

func (m *mockPlayerDataUsecase) GetRecentUpdates(ctx context.Context, user *entity.User) ([]json.RawMessage, error) {
	args := m.Called(ctx, user)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]json.RawMessage), args.Error(1)
}

func TestMeHandler_GetRecentPlayerUpdates_本人の履歴を配列で返す(t *testing.T) {
	// Given
	e := echo.New()
	e.JSONSerializer = app.NewTimezoneJSONSerializer(time.FixedZone("Asia/Tokyo", 9*60*60))
	testUser := &entity.User{ID: 1, Username: usernametest.New(t, "testuser")}
	mockUsecase := new(mockPlayerDataUsecase)
	mockUsecase.On("GetRecentUpdates", mock.Anything, testUser).Return([]json.RawMessage{
		json.RawMessage(`{"schema_version":1,"player_id":12,"app_ver":"1.2.3","imported_at":"2026-07-16T02:03:04Z","profile":{},"summary":{},"statistics":{},"counts":{},"changes":[]}`),
	}, nil).Once()
	h := api_internal.NewMeHandler(mockUsecase)
	req := httptest.NewRequest(http.MethodGet, "/internal/me/player-data/updates", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", testUser)

	// When
	err := h.GetRecentPlayerUpdates(c)

	// Then
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	var response []map[string]any
	assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	if assert.Len(t, response, 1) {
		assert.Equal(t, "2026-07-16T11:03:04+09:00", response[0]["imported_at"])
	}
	mockUsecase.AssertExpectations(t)
}

func TestMeHandler_GetLatestPlayerUpdate(t *testing.T) {
	testUser := &entity.User{ID: 1, Username: usernametest.New(t, "testuser")}

	t.Run("保存済みの最新登録結果を返す", func(t *testing.T) {
		// Given
		e := echo.New()
		e.JSONSerializer = app.NewTimezoneJSONSerializer(time.FixedZone("Asia/Tokyo", 9*60*60))
		mockUsecase := new(mockPlayerDataUsecase)
		raw := json.RawMessage(`{"schema_version":1,"player_id":12,"app_ver":"1.2.3","imported_at":"2026-07-16T02:03:04Z","profile":{"player_id":12,"name":"TEST","level":99,"rating":null,"class_emblem_id":null,"class_emblem_base_id":null,"last_played_at":"2026-07-16T01:00:00Z","overpower_value":null,"overpower_percent":null},"summary":{"name":"TEST","level":99,"rating":null,"last_played_at":"2026-07-16T01:00:00Z","overpower_value":null,"overpower_percentage":null},"statistics":{"overall":{"total_high_score":{"before":0,"after":0,"delta":0},"record_statistics":{}},"by_difficulty":{}},"counts":{},"changes":[]}`)
		mockUsecase.On("GetLatestUpdate", mock.Anything, testUser).Return(raw, nil).Once()
		h := api_internal.NewMeHandler(mockUsecase)
		req := httptest.NewRequest(http.MethodGet, "/internal/me/player-data/latest-update", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		// When
		err := h.GetLatestPlayerUpdate(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		var response map[string]any
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		assert.Equal(t, float64(1), response["schema_version"])
		assert.Equal(t, "1.2.3", response["app_ver"])
		assert.Equal(t, "2026-07-16T11:03:04+09:00", response["imported_at"])
		assert.NotContains(t, response, "metric_diffs")
		profile := response["profile"].(map[string]any)
		assert.Equal(t, "2026-07-16T10:00:00+09:00", profile["last_played_at"])
		assert.NotContains(t, response, "skipped_records")
		// usecase が内部IDを含む値を返しても、公開DTOに無い項目は出力しない
		assert.NotContains(t, response, "player_id")
		assert.NotContains(t, profile, "player_id")
		assert.NotContains(t, profile, "class_emblem_id")
		mockUsecase.AssertExpectations(t)
	})

	t.Run("連携済みだが最新結果がない場合は204", func(t *testing.T) {
		// Given
		e := echo.New()
		mockUsecase := new(mockPlayerDataUsecase)
		mockUsecase.On("GetLatestUpdate", mock.Anything, testUser).Return(nil, usecase.ErrPlayerLatestUpdateNotFound).Once()
		h := api_internal.NewMeHandler(mockUsecase)
		req := httptest.NewRequest(http.MethodGet, "/internal/me/player-data/latest-update", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		// When
		err := h.GetLatestPlayerUpdate(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Body.String())
	})

	t.Run("プレイヤー未連携は404", func(t *testing.T) {
		// Given
		e := echo.New()
		mockUsecase := new(mockPlayerDataUsecase)
		mockUsecase.On("GetLatestUpdate", mock.Anything, testUser).Return(nil, usecase.ErrPlayerNotLinked).Once()
		h := api_internal.NewMeHandler(mockUsecase)
		req := httptest.NewRequest(http.MethodGet, "/internal/me/player-data/latest-update", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		// When
		err := h.GetLatestPlayerUpdate(c)

		// Then
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, apierror.ErrPlayerNotLinked.Code, apiErr.Code)
		assert.Equal(t, http.StatusNotFound, apiErr.HTTPStatus)
	})

	t.Run("認証ユーザーがなければ401", func(t *testing.T) {
		// Given
		e := echo.New()
		h := api_internal.NewMeHandler(new(mockPlayerDataUsecase))
		req := httptest.NewRequest(http.MethodGet, "/internal/me/player-data/latest-update", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		// When
		err := h.GetLatestPlayerUpdate(c)

		// Then
		assert.Equal(t, apierror.ErrUnauthorized, err)
	})

	t.Run("schema2ではOP割合差分を補完せず返す", func(t *testing.T) {
		// Given
		e := echo.New()
		mockUsecase := new(mockPlayerDataUsecase)
		raw := json.RawMessage(`{"schema_version":2,"metric_diffs":{"rating":{"before":null,"after":null,"delta":null},"overpower_value":{"before":null,"after":null,"delta":null}}}`)
		mockUsecase.On("GetLatestUpdate", mock.Anything, testUser).Return(raw, nil).Once()
		h := api_internal.NewMeHandler(mockUsecase)
		req := httptest.NewRequest(http.MethodGet, "/internal/me/player-data/latest-update", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		// When
		err := h.GetLatestPlayerUpdate(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		var response struct {
			MetricDiffs map[string]any `json:"metric_diffs"`
		}
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		assert.NotContains(t, response.MetricDiffs, "overpower_percent")
		mockUsecase.AssertExpectations(t)
	})
}

func TestMeHandler_DeletePlayerData(t *testing.T) {
	e := echo.New()
	testUser := &entity.User{
		ID:       1,
		Username: usernametest.New(t, "testuser"),
	}

	t.Run("ハッピーパス: プレイヤーデータ削除", func(t *testing.T) {
		mockUsecaseWithDelete := new(mockPlayerDataUsecase)
		mockUsecaseWithDelete.On("Delete", mock.Anything, testUser).Return(nil)

		deleteHandler := api_internal.NewMeHandler(mockUsecaseWithDelete)

		req := httptest.NewRequest(http.MethodDelete, "/internal/me/player-data", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err := deleteHandler.DeletePlayerData(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, rec.Code)
	})

	t.Run("アンハッピーパス: 認証なし", func(t *testing.T) {
		mockUsecaseWithDelete := new(mockPlayerDataUsecase)
		deleteHandler := api_internal.NewMeHandler(mockUsecaseWithDelete)

		req := httptest.NewRequest(http.MethodDelete, "/internal/me/player-data", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := deleteHandler.DeletePlayerData(c)
		assert.Error(t, err)
		assert.Equal(t, apierror.ErrUnauthorized, err)
	})
}
