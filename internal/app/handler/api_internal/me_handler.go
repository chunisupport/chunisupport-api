package api_internal

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	dto_internal "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// MeHandler は認証済みユーザー向けエンドポイントを扱います。
type MeHandler struct {
	playerDataUsecase usecase.PlayerDataUsecase
}

// GetLatestPlayerUpdate は認証済みユーザーの最新プレイヤーデータ登録結果を返します。
func (h *MeHandler) GetLatestPlayerUpdate(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	raw, err := h.playerDataUsecase.GetLatestUpdate(c.Request().Context(), user)
	if errors.Is(err, usecase.ErrPlayerLatestUpdateNotFound) {
		return c.NoContent(http.StatusNoContent)
	}
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	var response dto_internal.PlayerLatestUpdateResult
	if err := json.Unmarshal(raw, &response); err != nil {
		return apierror.ErrInternalError.WithInternal(err)
	}
	return c.JSON(http.StatusOK, &response)
}

// GetRecentPlayerUpdates は本人の直近5件の登録結果を返します。
func (h *MeHandler) GetRecentPlayerUpdates(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	updates, err := h.playerDataUsecase.GetRecentUpdates(c.Request().Context(), user)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	responses := make([]dto_internal.PlayerLatestUpdateResult, 0, len(updates))
	for _, raw := range updates {
		var response dto_internal.PlayerLatestUpdateResult
		if err := json.Unmarshal(raw, &response); err != nil {
			return apierror.ErrInternalError.WithInternal(err)
		}
		responses = append(responses, response)
	}
	return c.JSON(http.StatusOK, responses)
}

// NewMeHandler は MeHandler のインスタンスを生成します。
func NewMeHandler(playerDataUsecase usecase.PlayerDataUsecase) *MeHandler {
	return &MeHandler{playerDataUsecase: playerDataUsecase}
}

// DeletePlayerData はプレイヤーデータの削除（連携解除）を扱います。
func (h *MeHandler) DeletePlayerData(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	if err := h.playerDataUsecase.Delete(c.Request().Context(), user); err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.NoContent(http.StatusNoContent)
}
