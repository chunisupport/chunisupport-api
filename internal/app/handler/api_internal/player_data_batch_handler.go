package api_internal

import (
	"context"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	internaldto "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/labstack/echo/v5"
)

type playerDataBatchJobUsecase interface {
	StartFromAdmin(ctx context.Context, requester entity.PlayerDataBatchJobRequester) (*entity.PlayerDataBatchJob, error)
	List(ctx context.Context) ([]*entity.PlayerDataBatchJob, error)
	Get(ctx context.Context, id string) (*entity.PlayerDataBatchJob, error)
}

// PlayerDataBatchHandler は管理画面からのプレイヤーデータ再計算バッチ実行と実行履歴の参照を処理します。
type PlayerDataBatchHandler struct {
	usecase playerDataBatchJobUsecase
}

// NewPlayerDataBatchHandler は PlayerDataBatchHandler を生成します。
func NewPlayerDataBatchHandler(jobUsecase playerDataBatchJobUsecase) *PlayerDataBatchHandler {
	return &PlayerDataBatchHandler{usecase: jobUsecase}
}

// Start はプレイヤーデータ再計算バッチの実行を受け付けます。
// 全プレイヤーの再計算には時間がかかるためバックグラウンドで実行し、開始したジョブを 202 で返します。
// 実行条件はないため、リクエストボディは参照しません。
func (h *PlayerDataBatchHandler) Start(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	job, err := h.usecase.StartFromAdmin(
		c.Request().Context(),
		entity.PlayerDataBatchJobRequester{UserID: user.ID, Username: user.Username},
	)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusAccepted, internaldto.ToPlayerDataBatchJobDTO(job))
}

// List は直近の実行履歴を返します。
func (h *PlayerDataBatchHandler) List(c *echo.Context) error {
	jobs, err := h.usecase.List(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, internaldto.ToPlayerDataBatchJobListDTO(jobs))
}

// Get は指定したジョブを返します。
func (h *PlayerDataBatchHandler) Get(c *echo.Context) error {
	job, err := h.usecase.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, internaldto.ToPlayerDataBatchJobDTO(job))
}
