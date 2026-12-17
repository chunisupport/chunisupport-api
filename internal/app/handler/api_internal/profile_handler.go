package api_internal

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/reauthtoken"
	dto_internal "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

const reauthTokenHeader = "X-Reauth-Token" // #nosec G101 -- HTTPヘッダー名であり、認証情報（シークレット）ではないため

// ProfileHandler は認証済みユーザーのプロフィール関連リクエストを処理します。
type ProfileHandler struct {
	userCredentialUsecase usecase.UserCredentialUsecase
}

// NewProfileHandler は新しいProfileHandlerを生成します。
func NewProfileHandler(userCredentialUsecase usecase.UserCredentialUsecase) *ProfileHandler {
	return &ProfileHandler{
		userCredentialUsecase: userCredentialUsecase,
	}
}

// Me は認証済みユーザー自身の情報を取得するリクエストを処理します。
func (h *ProfileHandler) Me(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	userDTO, err := h.userCredentialUsecase.GetUser(c.Request().Context(), user.ID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusOK, dto_internal.UserDTO{Username: userDTO.Username, AccountType: userDTO.AccountType, IsPrivate: userDTO.IsPrivate, LastScoreUpdate: userDTO.LastScoreUpdate})
}

type updatePrivacyRequest struct {
	IsPrivate bool `json:"is_private"`
}

type updateUsernameRequest struct {
	Username string `json:"username"`
}

type changeFirebaseAccountRequest struct {
	IDToken string `json:"id_token"`
}

// UpdateUsername は再認証済みユーザーのユーザー名変更を処理します。
func (h *ProfileHandler) UpdateUsername(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	reauthToken, err := reauthtoken.New(c.Request().Header.Get(reauthTokenHeader))
	if err != nil {
		return apierror.ErrRecentSignInRequired
	}
	req := new(updateUsernameRequest)
	if err := apphandler.BindStrictJSON(c, req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	updatedUsername, err := h.userCredentialUsecase.UpdateUsername(c.Request().Context(), user.ID, req.Username, reauthToken)
	if err != nil {
		apiErr := apierror.FromUsecaseError(err)
		logProfileUpdateFailure(c.Request().Context(), "Failed to update username", user.ID, apiErr)
		return apiErr
	}
	return c.JSON(http.StatusOK, map[string]string{"username": updatedUsername})
}

// UpdatePrivacy は認証済みユーザーの非公開設定を更新するリクエストを処理します。
func (h *ProfileHandler) UpdatePrivacy(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	req := new(updatePrivacyRequest)
	if err := apphandler.BindStrictJSON(c, req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}

	if err := h.userCredentialUsecase.UpdatePrivacy(c.Request().Context(), user.ID, req.IsPrivate); err != nil {
		apiErr := apierror.FromUsecaseError(err)
		logProfileUpdateFailure(c.Request().Context(), "Failed to update privacy setting", user.ID, apiErr)
		return apiErr
	}

	return c.JSON(http.StatusOK, map[string]any{"is_private": req.IsPrivate})
}

// DeleteAccount は認証済みユーザーの物理削除を行うリクエストを処理します。
func (h *ProfileHandler) DeleteAccount(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	reauthToken, err := reauthtoken.New(c.Request().Header.Get(reauthTokenHeader))
	if err != nil {
		return apierror.ErrRecentSignInRequired
	}

	if err := h.userCredentialUsecase.DeleteOwnAccount(c.Request().Context(), user.ID, reauthToken); err != nil {
		apiErr := apierror.FromUsecaseError(err)
		logProfileUpdateFailure(c.Request().Context(), "Failed to delete user", user.ID, apiErr)
		return apiErr
	}

	return c.NoContent(http.StatusNoContent)
}

// ChangeFirebaseAccount はログインに使う Firebase アカウントの変更を処理します。
// 現在のアカウントの再認証トークンをヘッダーで、変更先アカウントの ID トークンをボディで受け取ります。
func (h *ProfileHandler) ChangeFirebaseAccount(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	reauthToken, err := reauthtoken.New(c.Request().Header.Get(reauthTokenHeader))
	if err != nil {
		return apierror.ErrRecentSignInRequired
	}
	req := new(changeFirebaseAccountRequest)
	if err := apphandler.BindStrictJSON(c, req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	newAccountToken, err := reauthtoken.New(req.IDToken)
	if err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := h.userCredentialUsecase.ChangeFirebaseAccount(c.Request().Context(), user.ID, reauthToken, newAccountToken); err != nil {
		apiErr := apierror.FromUsecaseError(err)
		logProfileUpdateFailure(c.Request().Context(), "Failed to change firebase account", user.ID, apiErr)
		return apiErr
	}
	return c.NoContent(http.StatusNoContent)
}

// logProfileUpdateFailure はプロフィール更新系の失敗をログに出力します。
// 禁止語・使用済み・バリデーションなどの想定内クライアントエラー（4xx系）は
// Error通知の対象にしないためInfoに落とし、想定外のサーバーエラー（5xx系）のみErrorとします。
// 4xx系の詳細は共通エラーハンドラー側でもWarnログとして記録されます。
// クライアント切断は内部エラーに変換されていてもサーバー障害ではなく、共通エラーハンドラーも499として扱うため、Errorにしません。
func logProfileUpdateFailure(ctx context.Context, message string, userID int, apiErr *apierror.APIError) {
	if apiErr.HTTPStatus >= http.StatusInternalServerError && !errors.Is(apiErr, context.Canceled) {
		slog.ErrorContext(ctx, message, "user_id", userID, "code", apiErr.Code, "error", apiErr.Internal)
		return
	}
	slog.InfoContext(ctx, message, "user_id", userID, "code", apiErr.Code, "status", apiErr.HTTPStatus)
}
