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

// GetMyRatingNeighbors は他人の順位を起点に一覧をたどれないよう、認証情報から基準を決めます。
func (h *UserHandler) GetMyRatingNeighbors(c *echo.Context) error {
	requester := handler.Requester(c)
	if requester == nil {
		return apierror.ErrUnauthorized
	}
	result, err := h.userUsecase.GetMyRatingNeighbors(c.Request().Context(), requester.ID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	response := dto_internal.MyRatingNeighborsDTO{
		Above: make([]dto_internal.RatingNeighborDTO, 0, len(result.Above)),
		Below: make([]dto_internal.RatingNeighborDTO, 0, len(result.Below)),
	}
	if result.Self != nil {
		response.Self = new(toRatingNeighborDTO(*result.Self))
	}
	for _, row := range result.Above {
		response.Above = append(response.Above, toRatingNeighborDTO(row))
	}
	for _, row := range result.Below {
		response.Below = append(response.Below, toRatingNeighborDTO(row))
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
	return c.JSON(http.StatusOK, response)
}

func toRatingNeighborDTO(row repository.RatingNeighbor) dto_internal.RatingNeighborDTO {
	return dto_internal.RatingNeighborDTO{
		Rank:             row.Rank,
		CalculatedRating: strconv.FormatFloat(row.Rating, 'f', info.RatingDecimalPlaces, 64),
		BestAverage:      formatRatingAverage(row.BestAverage),
		NewAverage:       formatRatingAverage(row.NewAverage),
		Username:         row.Username,
		PlayerName:       row.PlayerName,
	}
}

func formatRatingAverage(average *float64) *string {
	if average == nil {
		return nil
	}
	return new(strconv.FormatFloat(*average, 'f', info.RatingDecimalPlaces, 64))
}
