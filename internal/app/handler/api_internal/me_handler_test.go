package api_internal_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app"
	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username/usernametest"
	dto_internal "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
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

// compressAndEncodeGzipBase64 はJSONデータをgzip圧縮してbase64エンコードします。
func compressAndEncodeGzipBase64(data []byte) (string, error) {
	var buf bytes.Buffer
	gzipWriter := gzip.NewWriter(&buf)
	if _, err := gzipWriter.Write(data); err != nil {
		return "", err
	}
	if err := gzipWriter.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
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

func TestMeHandler_RegisterData(t *testing.T) {
	e := echo.New()
	e.Validator = app.NewCustomValidator()

	mockUsecase := new(mockPlayerDataUsecase)

	testPayload := &usecase.PlayerDataPayload{
		AppVersion: "1.0.0",
		Name:       "テストプレイヤー",
		Level:      100,
	}

	possession := "gold"
	classEmblem := "MEDAL_V"
	expectedResult := &playerdataresult.Result{
		PlayerID:   1,
		AppVersion: "1.0.0",
		Profile: playerdataresult.Profile{
			PlayerID: 1, ClassEmblemID: new(int), PossessionID: 3,
			ClassEmblem: &classEmblem, Possession: possession,
		},
	}

	testUser := &entity.User{
		ID:       1,
		Username: usernametest.New(t, "testuser"),
	}

	mockUsecase.On("Register", mock.Anything, testUser, mock.Anything, mock.Anything).Return(expectedResult, nil)

	h := api_internal.NewMeHandler(mockUsecase)

	t.Run("ハッピーパス: base64+gzip形式でのデータ登録", func(t *testing.T) {
		jsonData, err := json.Marshal(testPayload)
		assert.NoError(t, err)

		base64Data, err := compressAndEncodeGzipBase64(jsonData)
		assert.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data", bytes.NewBufferString(base64Data))
		req.Header.Set(echo.HeaderContentType, "application/octet-stream")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		c.Set("userEntity", testUser)

		err = h.RegisterData(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		// レスポンス確認
		var result dto_internal.PlayerDataResult
		err = json.Unmarshal(rec.Body.Bytes(), &result)
		assert.NoError(t, err)
		assert.NotContains(t, rec.Body.String(), "player_id")
		assert.Equal(t, expectedResult.AppVersion, result.AppVersion)
		// マスタ参照はDBの数値IDではなく名称で返す
		assert.Equal(t, &classEmblem, result.Profile.ClassEmblem)
		assert.Nil(t, result.Profile.ClassEmblemBase)
		assert.Equal(t, possession, result.Profile.Possession)
		for _, key := range []string{"class_emblem_id", "class_emblem_base_id", "possession_id"} {
			assert.NotContains(t, rec.Body.String(), key)
		}
	})

	t.Run("ハッピーパス: format=jsonでの生JSON形式データ登録", func(t *testing.T) {
		jsonData, err := json.Marshal(testPayload)
		assert.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBuffer(jsonData))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		c.Set("userEntity", testUser)

		err = h.RegisterData(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		// レスポンス確認
		var result dto_internal.PlayerDataResult
		err = json.Unmarshal(rec.Body.Bytes(), &result)
		assert.NoError(t, err)
		assert.NotContains(t, rec.Body.String(), "player_id")
		assert.Equal(t, expectedResult.AppVersion, result.AppVersion)
	})

	t.Run("ハッピーパス: 未知のフィールドを含むJSON（エラーにならず無視される）", func(t *testing.T) {
		// 既知のフィールドと未知のフィールドを含むJSONを作成
		payloadWithUnknownFields := map[string]any{
			"app_ver":     "1.0.0",
			"name":        "テストプレイヤー",
			"level":       100,
			"extra_field": "この値は無視される",
			"debug_info":  map[string]any{"timestamp": "2024-01-01", "version": "1.0"},
			"bookmarklet": true,
		}

		jsonData, err := json.Marshal(payloadWithUnknownFields)
		assert.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBuffer(jsonData))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		c.Set("userEntity", testUser)

		err = h.RegisterData(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		// レスポンス確認（正常に処理されている）
		var result dto_internal.PlayerDataResult
		err = json.Unmarshal(rec.Body.Bytes(), &result)
		assert.NoError(t, err)
		assert.NotContains(t, rec.Body.String(), "player_id")
		assert.Equal(t, expectedResult.AppVersion, result.AppVersion)
	})

	t.Run("アンハッピーパス: 認証なし", func(t *testing.T) {
		jsonData, err := json.Marshal(testPayload)
		assert.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBuffer(jsonData))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		// ユーザー情報をセットしない

		err = h.RegisterData(c)
		assert.Error(t, err)
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusUnauthorized, apiErr.HTTPStatus)
	})

	t.Run("アンハッピーパス: 空のボディ", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBufferString(""))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err := h.RegisterData(c)
		assert.Error(t, err)
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	})

	t.Run("アンハッピーパス: 不正なbase64データ", func(t *testing.T) {
		invalidBase64 := "これは不正なbase64データです!!!"
		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data", bytes.NewBufferString(invalidBase64))
		req.Header.Set(echo.HeaderContentType, "application/octet-stream")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err := h.RegisterData(c)
		assert.Error(t, err)
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	})

	t.Run("アンハッピーパス: 不正なgzip圧縮データ", func(t *testing.T) {
		// 正しくないgzipデータをbase64エンコード
		invalidGzipData := base64.StdEncoding.EncodeToString([]byte("これはgzipではありません"))
		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data", bytes.NewBufferString(invalidGzipData))
		req.Header.Set(echo.HeaderContentType, "application/octet-stream")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err := h.RegisterData(c)
		assert.Error(t, err)
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	})

	t.Run("アンハッピーパス: 不正なJSON（format=json）", func(t *testing.T) {
		invalidJSON := `{"invalid_json": }`
		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBufferString(invalidJSON))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err := h.RegisterData(c)
		assert.Error(t, err)
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	})

	t.Run("アンハッピーパス: 不正なJSON（base64+gzip）", func(t *testing.T) {
		// 不正なJSONをgzip圧縮してbase64エンコード
		invalidJSON := `{"invalid_json": }`
		base64Data, err := compressAndEncodeGzipBase64([]byte(invalidJSON))
		assert.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data", bytes.NewBufferString(base64Data))
		req.Header.Set(echo.HeaderContentType, "application/octet-stream")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err = h.RegisterData(c)
		assert.Error(t, err)
		apiErr, ok := err.(*apierror.APIError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
	})

	t.Run("アンハッピーパス: usecaseエラー", func(t *testing.T) {
		mockUsecaseWithError := new(mockPlayerDataUsecase)
		mockUsecaseWithError.On("Register", mock.Anything, testUser, mock.Anything, mock.Anything).Return(nil, errors.New("usecase error"))

		hWithError := api_internal.NewMeHandler(mockUsecaseWithError)

		jsonData, err := json.Marshal(testPayload)
		assert.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBuffer(jsonData))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", testUser)

		err = hWithError.RegisterData(c)
		assert.Error(t, err)
	})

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

func TestMeHandler_RegisterData_登録元アカウント不一致は409のplayer_account_mismatchを返す(t *testing.T) {
	// Given
	e := echo.New()
	e.Validator = app.NewCustomValidator()
	mockUsecase := new(mockPlayerDataUsecase)
	testUser := &entity.User{ID: 1, Username: usernametest.New(t, "testuser")}
	mismatchErr := fmt.Errorf("player data registration failed (user_id=1, player_id=1): %w", entity.ErrPlayerAccountMismatch)
	mockUsecase.On("Register", mock.Anything, testUser, mock.Anything, mock.Anything).Return(nil, mismatchErr)
	h := api_internal.NewMeHandler(mockUsecase)
	jsonData, err := json.Marshal(map[string]any{"name": "テストプレイヤー", "level": 100})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/internal/me/register-data?format=json", bytes.NewBuffer(jsonData))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	c := e.NewContext(req, httptest.NewRecorder())
	c.Set("userEntity", testUser)

	// When
	err = h.RegisterData(c)

	// Then
	apiErr, ok := errors.AsType[*apierror.APIError](err)
	require.True(t, ok)
	assert.Equal(t, http.StatusConflict, apiErr.HTTPStatus)
	assert.Equal(t, apierror.CodePlayerAccountMismatch, apiErr.Code)
	assert.ErrorIs(t, err, entity.ErrPlayerAccountMismatch)
}
