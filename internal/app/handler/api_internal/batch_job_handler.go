package api_internal

import (
	"context"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	internaldto "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/labstack/echo/v5"
)

type batchJobUsecase interface {
	StartFromAdmin(ctx context.Context, requester entity.BatchJobRequester) (*entity.BatchJob, error)
	List(ctx context.Context) ([]*entity.BatchJob, error)
	Get(ctx context.Context, id string) (*entity.BatchJob, error)
}

// BatchJobHandler は管理画面からの、実行条件を取らないバッチ（譜面統計・プレイヤーデータ再計算）の実行と実行履歴の参照を処理します。
// バッチの種類ごとに異なるのはユースケースだけのため、種類ごとにユースケースを渡して生成します。
type BatchJobHandler struct {
	usecase batchJobUsecase
}

// NewBatchJobHandler は BatchJobHandler を生成します。
func NewBatchJobHandler(jobUsecase batchJobUsecase) *BatchJobHandler {
	return &BatchJobHandler{usecase: jobUsecase}
}

// Start はバッチの実行を受け付けます。
// 全記録・全プレイヤーの処理には時間がかかるためバックグラウンドで実行し、開始したジョブを 202 で返します。
// 実行条件はないため、リクエストボディは参照しません。
func (h *BatchJobHandler) Start(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	job, err := h.usecase.StartFromAdmin(
		c.Request().Context(),
		entity.BatchJobRequester{UserID: user.ID, Username: user.Username},
	)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusAccepted, internaldto.ToBatchJobDTO(job))
}

// List は直近の実行履歴を返します。
func (h *BatchJobHandler) List(c *echo.Context) error {
	jobs, err := h.usecase.List(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, internaldto.ToBatchJobListDTO(jobs))
}

// Get は指定したジョブを返します。
func (h *BatchJobHandler) Get(c *echo.Context) error {
	job, err := h.usecase.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, internaldto.ToBatchJobDTO(job))
}
