package api_internal_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/reauthtoken/reauthtokentest"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestProfileHandler_Me(t *testing.T) {
	e := newTestEcho()
	h, userCredentialMock := newProfileHandlerWithMocks()

	t.Run("正常系: 自分のユーザー情報を取得できる", func(t *testing.T) {
		// Given
		user := &entity.User{ID: 1}
		expected := &usecase.UserOutput{Username: "tester", AccountType: "PLAYER", IsPrivate: true}
		userCredentialMock.On("GetUser", mock.Anything, 1).Return(expected, nil).Once()

		req := httptest.NewRequest(http.MethodGet, "/internal/me", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.Me(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		// UserDTO全体を固定値で確かめる。文字列包含では null やキー名のリグレッションを見逃すため。
		// 内部の数値IDは含めない契約であり、期待JSONにも含めていない。
		assert.JSONEq(t, `{"username":"tester","account_type":"PLAYER","is_private":true,"last_score_update":null}`, rec.Body.String())
		userCredentialMock.AssertExpectations(t)
	})
}

func TestProfileHandler_UpdatePrivacy(t *testing.T) {
	e := newTestEcho()
	h, userCredentialMock := newProfileHandlerWithMocks()

	t.Run("公開設定更新時にユースケースを呼び出して成功レスポンスを返す", func(t *testing.T) {
		// Given
		user := &entity.User{ID: 10, IsPrivate: false}
		userCredentialMock.On("UpdatePrivacy", mock.Anything, 10, true).Return(nil).Once()

		body := `{"is_private": true}`
		req := httptest.NewRequest(http.MethodPut, "/internal/me/privacy", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.UpdatePrivacy(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		// 公開設定の応答本文を固定値で確かめる。ステータスだけでは null やキー名のリグレッションを見逃すため。
		assert.JSONEq(t, `{"is_private":true}`, rec.Body.String())
		userCredentialMock.AssertExpectations(t)
	})

	t.Run("ユーザーが存在しない場合はuser_not_foundを返す", func(t *testing.T) {
		// Given
		user := &entity.User{ID: 11, IsPrivate: false}
		userCredentialMock.On("UpdatePrivacy", mock.Anything, 11, true).Return(usecase.ErrUserNotFound).Once()

		body := `{"is_private": true}`
		req := httptest.NewRequest(http.MethodPut, "/internal/me/privacy", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.UpdatePrivacy(c)

		// Then
		var apiErr *apierror.APIError
		if assert.ErrorAs(t, err, &apiErr) {
			assert.Equal(t, apierror.CodeUserNotFound, apiErr.Code)
			assert.Equal(t, http.StatusNotFound, apiErr.HTTPStatus)
		}
		userCredentialMock.AssertExpectations(t)
	})
}

func TestProfileHandler_UpdateUsername(t *testing.T) {
	// Given
	e := newTestEcho()
	h, userCredentialMock := newProfileHandlerWithMocks()
	userCredentialMock.On("UpdateUsername", mock.Anything, 10, "newname", reauthtokentest.New(t, "reauth-token")).Return("newname", nil).Once()
	req := httptest.NewRequest(http.MethodPut, "/internal/me/username", bytes.NewBufferString(`{"username":"newname"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("X-Reauth-Token", "reauth-token")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("userEntity", &entity.User{ID: 10})

	// When
	err := h.UpdateUsername(c)

	// Then
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"username":"newname"}`, rec.Body.String())
	userCredentialMock.AssertExpectations(t)

	t.Run("再認証トークンがなければユースケースを呼ばない", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/internal/me/username", bytes.NewBufferString(`{"username":"newname"}`))
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", &entity.User{ID: 10})

		err := h.UpdateUsername(c)

		assert.ErrorIs(t, err, apierror.ErrRecentSignInRequired)
		userCredentialMock.AssertNumberOfCalls(t, "UpdateUsername", 1)
	})
}

func TestProfileHandler_UpdatePrivacy_不正JSONは400(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "Content-Typeなし", body: `{"is_private":true}`},
		{name: "未知フィールド", contentType: echo.MIMEApplicationJSON, body: `{"is_private":true,"unknown":1}`},
		{name: "複数JSON値", contentType: echo.MIMEApplicationJSON, body: `{"is_private":true} {}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEcho()
			h, userCredentialMock := newProfileHandlerWithMocks()
			req := httptest.NewRequest(http.MethodPut, "/internal/me/privacy", bytes.NewBufferString(tt.body))
			if tt.contentType != "" {
				req.Header.Set(echo.HeaderContentType, tt.contentType)
			}
			c := e.NewContext(req, httptest.NewRecorder())
			c.Set("userEntity", &entity.User{ID: 10})

			err := h.UpdatePrivacy(c)

			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
			assert.Equal(t, apierror.CodeBadRequest, apiErr.Code)
			userCredentialMock.AssertNotCalled(t, "UpdatePrivacy", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestProfileHandler_UpdateUsername_不正JSONは400(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "Content-Typeなし", body: `{"username":"newname"}`},
		{name: "未知フィールド", contentType: echo.MIMEApplicationJSON, body: `{"username":"newname","unknown":1}`},
		{name: "複数JSON値", contentType: echo.MIMEApplicationJSON, body: `{"username":"newname"} {}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEcho()
			h, userCredentialMock := newProfileHandlerWithMocks()
			req := httptest.NewRequest(http.MethodPut, "/internal/me/username", bytes.NewBufferString(tt.body))
			if tt.contentType != "" {
				req.Header.Set(echo.HeaderContentType, tt.contentType)
			}
			req.Header.Set("X-Reauth-Token", "reauth-token")
			c := e.NewContext(req, httptest.NewRecorder())
			c.Set("userEntity", &entity.User{ID: 10})

			err := h.UpdateUsername(c)

			var apiErr *apierror.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.HTTPStatus)
			assert.Equal(t, apierror.CodeBadRequest, apiErr.Code)
			userCredentialMock.AssertNotCalled(t, "UpdateUsername", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestProfileHandler_DeleteAccount(t *testing.T) {
	e := newTestEcho()

	t.Run("アカウント削除時に204 No Contentを返す", func(t *testing.T) {
		h, userCredentialMock := newProfileHandlerWithMocks()
		// Given
		user := &entity.User{ID: 20}
		userCredentialMock.On("DeleteOwnAccount", mock.Anything, 20, reauthtokentest.New(t, "reauth-token")).Return(nil).Once()

		req := httptest.NewRequest(http.MethodDelete, "/internal/me", nil)
		req.Header.Set("X-Reauth-Token", "reauth-token")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.DeleteAccount(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		userCredentialMock.AssertExpectations(t)
	})

	t.Run("再認証トークンがなければ recent sign-in required を返す", func(t *testing.T) {
		h, userCredentialMock := newProfileHandlerWithMocks()
		// Given
		user := &entity.User{ID: 21}
		req := httptest.NewRequest(http.MethodDelete, "/internal/me", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.DeleteAccount(c)

		// Then
		assert.ErrorIs(t, err, apierror.ErrRecentSignInRequired)
		userCredentialMock.AssertNotCalled(t, "DeleteOwnAccount", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("ユーザー未設定時は認証エラー", func(t *testing.T) {
		h, _ := newProfileHandlerWithMocks()
		// Given
		req := httptest.NewRequest(http.MethodDelete, "/internal/me", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		// When
		err := h.DeleteAccount(c)

		// Then
		assert.ErrorIs(t, err, apierror.ErrUnauthorized)
	})

	t.Run("UID不一致系はクライアントへ汎用認証エラーを返す", func(t *testing.T) {
		h, userCredentialMock := newProfileHandlerWithMocks()
		// Given
		user := &entity.User{ID: 22}
		userCredentialMock.On(
			"DeleteOwnAccount",
			mock.Anything,
			22,
			reauthtokentest.New(t, "reauth-token"),
		).Return(usecase.ErrInvalidCredentials).Once()

		req := httptest.NewRequest(http.MethodDelete, "/internal/me", nil)
		req.Header.Set("X-Reauth-Token", "reauth-token")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.DeleteAccount(c)

		// Then
		var apiErr *apierror.APIError
		if assert.ErrorAs(t, err, &apiErr) {
			assert.Equal(t, apierror.CodeInvalidCredentials, apiErr.Code)
			assert.Equal(t, apierror.ErrInvalidCredentials.HTTPStatus, apiErr.HTTPStatus)
		}
		userCredentialMock.AssertExpectations(t)
	})

	t.Run("再認証トークンを正規化して204 No Contentを返す", func(t *testing.T) {
		h, userCredentialMock := newProfileHandlerWithMocks()
		// Given
		user := &entity.User{ID: 23}
		userCredentialMock.On("DeleteOwnAccount", mock.Anything, 23, reauthtokentest.New(t, "reauth-token")).Return(nil).Once()

		req := httptest.NewRequest(http.MethodDelete, "/internal/me", nil)
		req.Header.Set("X-Reauth-Token", "  reauth-token  ")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", user)

		// When
		err := h.DeleteAccount(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		userCredentialMock.AssertExpectations(t)
	})
}

func TestProfileHandler_ChangeFirebaseAccount(t *testing.T) {
	e := newTestEcho()

	t.Run("両アカウントのトークンでFirebaseアカウントを変更し204を返す", func(t *testing.T) {
		// Given
		h, userCredentialMock := newProfileHandlerWithMocks()
		userCredentialMock.On("ChangeFirebaseAccount", mock.Anything, 30, reauthtokentest.New(t, "reauth-token"), reauthtokentest.New(t, "new-account-token")).Return(nil).Once()
		req := httptest.NewRequest(http.MethodPut, "/internal/me/firebase-account", bytes.NewBufferString(`{"id_token":"new-account-token"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("X-Reauth-Token", "reauth-token")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("userEntity", &entity.User{ID: 30})

		// When
		err := h.ChangeFirebaseAccount(c)

		// Then
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		userCredentialMock.AssertExpectations(t)
	})

	t.Run("再認証トークンがなければ recent sign-in required を返す", func(t *testing.T) {
		// Given
		h, userCredentialMock := newProfileHandlerWithMocks()
		req := httptest.NewRequest(http.MethodPut, "/internal/me/firebase-account", bytes.NewBufferString(`{"id_token":"new-account-token"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set("userEntity", &entity.User{ID: 30})

		// When
		err := h.ChangeFirebaseAccount(c)

		// Then
		assert.ErrorIs(t, err, apierror.ErrRecentSignInRequired)
		userCredentialMock.AssertNotCalled(t, "ChangeFirebaseAccount", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("変更先トークンが空なら400を返す", func(t *testing.T) {
		// Given
		h, userCredentialMock := newProfileHandlerWithMocks()
		req := httptest.NewRequest(http.MethodPut, "/internal/me/firebase-account", bytes.NewBufferString(`{"id_token":"  "}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("X-Reauth-Token", "reauth-token")
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set("userEntity", &entity.User{ID: 30})

		// When
		err := h.ChangeFirebaseAccount(c)

		// Then
		var apiErr *apierror.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, apierror.CodeBadRequest, apiErr.Code)
		userCredentialMock.AssertNotCalled(t, "ChangeFirebaseAccount", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("変更先が連携済みなら409を返す", func(t *testing.T) {
		// Given
		h, userCredentialMock := newProfileHandlerWithMocks()
		userCredentialMock.On("ChangeFirebaseAccount", mock.Anything, 30, reauthtokentest.New(t, "reauth-token"), reauthtokentest.New(t, "new-account-token")).Return(usecase.ErrFirebaseUIDAlreadyLinked).Once()
		req := httptest.NewRequest(http.MethodPut, "/internal/me/firebase-account", bytes.NewBufferString(`{"id_token":"new-account-token"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("X-Reauth-Token", "reauth-token")
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set("userEntity", &entity.User{ID: 30})

		// When
		err := h.ChangeFirebaseAccount(c)

		// Then
		var apiErr *apierror.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusConflict, apiErr.HTTPStatus)
		assert.Equal(t, apierror.CodeFirebaseUIDAlreadyLinked, apiErr.Code)
	})
}

func TestProfileHandler_UpdateUsername_失敗ログの出力レベル(t *testing.T) {
	tests := []struct {
		name          string
		cause         error
		wantLevel     string
		unwantedLevel string
	}{
		{
			name:          "クライアント切断はサーバー障害ではないためERRORで記録しない",
			cause:         errors.Join(usecase.ErrInternalError, context.Canceled),
			wantLevel:     "level=INFO",
			unwantedLevel: "level=ERROR",
		},
		{
			name:          "想定外のサーバーエラーはERRORで記録する",
			cause:         errors.Join(usecase.ErrInternalError, errors.New("database unavailable")),
			wantLevel:     "level=ERROR",
			unwantedLevel: "level=INFO",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var output bytes.Buffer
			original := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
			t.Cleanup(func() { slog.SetDefault(original) })
			e := newTestEcho()
			h, userCredentialMock := newProfileHandlerWithMocks()
			userCredentialMock.On("UpdateUsername", mock.Anything, 10, "newname", reauthtokentest.New(t, "reauth-token")).Return("", tt.cause).Once()
			req := httptest.NewRequest(http.MethodPut, "/internal/me/username", bytes.NewBufferString(`{"username":"newname"}`))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.Header.Set("X-Reauth-Token", "reauth-token")
			c := e.NewContext(req, httptest.NewRecorder())
			c.Set("userEntity", &entity.User{ID: 10})

			// When
			err := h.UpdateUsername(c)

			// Then
			require.ErrorIs(t, err, tt.cause)
			assert.Contains(t, output.String(), "Failed to update username")
			assert.Contains(t, output.String(), tt.wantLevel)
			assert.NotContains(t, output.String(), tt.unwantedLevel)
			userCredentialMock.AssertExpectations(t)
		})
	}
}
