package api_internal

import (
	"context"
	"net/http"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

type chartConstantResearchSettingUsecase interface {
	usecase.ChartConstantResearchSettingProvider
	Update(ctx context.Context, actorUserID int, enabled bool) (usecase.ChartConstantResearchSettingState, error)
}

type chartConstantResearchSettingRequest struct {
	Enabled *bool `json:"enabled"`
}

type chartConstantResearchSettingResponse struct {
	Enabled   bool      `json:"enabled"`
	Available bool      `json:"available"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChartConstantResearchSettingHandler はADMINによる譜面定数調査の送信設定の参照と切り替えを処理します。
type ChartConstantResearchSettingHandler struct {
	usecase chartConstantResearchSettingUsecase
}

// NewChartConstantResearchSettingHandler は ChartConstantResearchSettingHandler を生成します。
func NewChartConstantResearchSettingHandler(settingUsecase chartConstantResearchSettingUsecase) *ChartConstantResearchSettingHandler {
	return &ChartConstantResearchSettingHandler{usecase: settingUsecase}
}

// Get は現在の送信設定を返します。
func (h *ChartConstantResearchSettingHandler) Get(c *echo.Context) error {
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toChartConstantResearchSettingResponse(h.usecase.Current()))
}

// Update はADMINが指定した送信の有効・無効を保存します。
func (h *ChartConstantResearchSettingHandler) Update(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	var request chartConstantResearchSettingRequest
	if err := apphandler.BindStrictJSON(c, &request); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if request.Enabled == nil {
		return apierror.ErrBadRequest
	}

	state, err := h.usecase.Update(c.Request().Context(), user.ID, *request.Enabled)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toChartConstantResearchSettingResponse(state))
}

func toChartConstantResearchSettingResponse(state usecase.ChartConstantResearchSettingState) *chartConstantResearchSettingResponse {
	return &chartConstantResearchSettingResponse{
		Enabled:   state.Enabled,
		Available: state.Available,
		UpdatedAt: state.UpdatedAt,
	}
}
