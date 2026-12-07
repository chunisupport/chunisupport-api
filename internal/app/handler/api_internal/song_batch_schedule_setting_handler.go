package api_internal

import (
	"context"
	"net/http"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/labstack/echo/v5"
)

type songBatchScheduleSettingUsecase interface {
	Get(ctx context.Context) (*entity.SongBatchScheduleSetting, error)
	Update(ctx context.Context, actorUserID int, paused bool) (*entity.SongBatchScheduleSetting, error)
}

type songBatchScheduleSettingRequest struct {
	Paused *bool `json:"paused"`
}

type songBatchScheduleSettingResponse struct {
	Paused    bool      `json:"paused"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SongBatchScheduleSettingHandler はADMINによる楽曲バッチの定期実行設定の参照と切り替えを処理します。
type SongBatchScheduleSettingHandler struct {
	usecase songBatchScheduleSettingUsecase
}

// NewSongBatchScheduleSettingHandler は SongBatchScheduleSettingHandler を生成します。
func NewSongBatchScheduleSettingHandler(settingUsecase songBatchScheduleSettingUsecase) *SongBatchScheduleSettingHandler {
	return &SongBatchScheduleSettingHandler{usecase: settingUsecase}
}

// Get は現在の定期実行設定を返します。
func (h *SongBatchScheduleSettingHandler) Get(c *echo.Context) error {
	setting, err := h.usecase.Get(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toSongBatchScheduleSettingResponse(setting))
}

// Update はADMINが指定した定期実行の停止・再開を保存します。
func (h *SongBatchScheduleSettingHandler) Update(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	var request songBatchScheduleSettingRequest
	if err := apphandler.BindStrictJSON(c, &request); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if request.Paused == nil {
		return apierror.ErrBadRequest
	}

	setting, err := h.usecase.Update(c.Request().Context(), user.ID, *request.Paused)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toSongBatchScheduleSettingResponse(setting))
}

func toSongBatchScheduleSettingResponse(setting *entity.SongBatchScheduleSetting) *songBatchScheduleSettingResponse {
	return &songBatchScheduleSettingResponse{
		Paused:    setting.Paused,
		UpdatedAt: setting.UpdatedAt,
	}
}
