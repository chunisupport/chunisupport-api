package api_internal

import (
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	dto_internal "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/labstack/echo/v5"
)

// GetAdminRatingRanking は近傍順位と同じ行の形式で、計算レートの上位を返します。
func (h *UserHandler) GetAdminRatingRanking(c *echo.Context) error {
	rows, err := h.userUsecase.GetAdminRatingRanking(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	response := dto_internal.AdminRatingRankingDTO{Ranking: make([]dto_internal.RatingNeighborDTO, 0, len(rows))}
	for _, row := range rows {
		response.Ranking = append(response.Ranking, toRatingNeighborDTO(row))
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
	return c.JSON(http.StatusOK, response)
}

// GetAdminOverpowerRanking は近傍順位と同じ行の形式で、計算OPの上位を返します。
func (h *UserHandler) GetAdminOverpowerRanking(c *echo.Context) error {
	rows, err := h.userUsecase.GetAdminOverpowerRanking(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	response := dto_internal.AdminOverpowerRankingDTO{Ranking: make([]dto_internal.OverpowerNeighborDTO, 0, len(rows))}
	for _, row := range rows {
		response.Ranking = append(response.Ranking, toOverpowerNeighborDTO(row))
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
	return c.JSON(http.StatusOK, response)
}
