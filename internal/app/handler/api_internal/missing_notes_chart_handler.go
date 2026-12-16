package api_internal

import (
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

type missingNotesChartItem struct {
	JacketImgID string `json:"jacket_img_id"`
	Difficulty  string `json:"difficulty"`
}

type missingNotesChartsResponse struct {
	Charts []missingNotesChartItem `json:"charts"`
}

// MissingNotesChartHandler はノーツ数不足譜面の一覧取得APIを処理します。
type MissingNotesChartHandler struct {
	usecase usecase.MissingNotesChartUsecase
}

// NewMissingNotesChartHandler は MissingNotesChartHandler を生成します。
func NewMissingNotesChartHandler(missingNotesChartUsecase usecase.MissingNotesChartUsecase) *MissingNotesChartHandler {
	return &MissingNotesChartHandler{usecase: missingNotesChartUsecase}
}

// List はノーツ数が未設定または0の譜面一覧を認証不要で返します。
func (h *MissingNotesChartHandler) List(c *echo.Context) error {
	charts, err := h.usecase.List(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	items := make([]missingNotesChartItem, 0, len(charts))
	for _, chart := range charts {
		items = append(items, missingNotesChartItem{
			JacketImgID: chart.JacketImgID,
			Difficulty:  chart.Difficulty,
		})
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, missingNotesChartsResponse{
		Charts: items,
	})
}
