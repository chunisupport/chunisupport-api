package api_internal

import (
	"net/http"
	"strconv"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	dto_internal "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/labstack/echo/v5"
)

// GetMyOverpowerNeighbors は他人の順位を起点に一覧をたどれないよう、認証情報から基準を決めます。
func (h *UserHandler) GetMyOverpowerNeighbors(c *echo.Context) error {
	requester := handler.Requester(c)
	if requester == nil {
		return apierror.ErrUnauthorized
	}
	result, err := h.userUsecase.GetMyOverpowerNeighbors(c.Request().Context(), requester.ID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	response := dto_internal.MyOverpowerNeighborsDTO{
		Above: make([]dto_internal.OverpowerNeighborDTO, 0, len(result.Above)),
		Below: make([]dto_internal.OverpowerNeighborDTO, 0, len(result.Below)),
	}
	if result.Self != nil {
		response.Self = new(toOverpowerNeighborDTO(*result.Self))
	}
	for _, row := range result.Above {
		response.Above = append(response.Above, toOverpowerNeighborDTO(row))
	}
	for _, row := range result.Below {
		response.Below = append(response.Below, toOverpowerNeighborDTO(row))
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
	return c.JSON(http.StatusOK, response)
}

func toOverpowerNeighborDTO(row repository.OverpowerNeighbor) dto_internal.OverpowerNeighborDTO {
	return dto_internal.OverpowerNeighborDTO{
		Rank:                row.Rank,
		CalculatedOverpower: strconv.FormatFloat(row.Overpower, 'f', info.OverpowerDecimalPlaces, 64),
		Username:            row.Username,
		PlayerName:          row.PlayerName,
	}
}
