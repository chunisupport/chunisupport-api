package api_internal

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

type ChunirecDateHandler struct {
	usecase *usecase.ChunirecDateUsecase
}

func NewChunirecDateHandler(usecase *usecase.ChunirecDateUsecase) *ChunirecDateHandler {
	return &ChunirecDateHandler{usecase: usecase}
}

type chunirecDateChangeDTO struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Difficulty string    `json:"difficulty"`
	Attribute  string    `json:"attribute,omitempty"`
	Score      int       `json:"score"`
	Before     time.Time `json:"before"`
	After      time.Time `json:"after"`
}

type chunirecDateHistoryDTO struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Difficulty string    `json:"difficulty"`
	Attribute  string    `json:"attribute,omitempty"`
	Score      int       `json:"score"`
	ClearLamp  string    `json:"clear_lamp"`
	ComboLamp  *string   `json:"combo_lamp"`
	FullChain  *string   `json:"full_chain"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// toChunirecDateHistoryDTO は追加する履歴を応答へ変換する。
// スコア履歴APIと同じく、コンボランプとFULL CHAINがない場合は null で返す。
func toChunirecDateHistoryDTO(row entity.ChunirecDateHistory) chunirecDateHistoryDTO {
	lamp := func(name string) *string {
		if name == "NONE" {
			return nil
		}
		return &name
	}
	return chunirecDateHistoryDTO{
		ID: row.ID, Title: row.Title, Difficulty: row.Difficulty, Attribute: row.Attribute, Score: row.Score,
		ClearLamp: row.ClearLamp, ComboLamp: lamp(row.ComboLamp), FullChain: lamp(row.FullChain), UpdatedAt: row.UpdatedAt,
	}
}

type chunirecDatePreviewDTO struct {
	InitialSyncAt    *time.Time               `json:"initial_sync_at"`
	PreviewID        string                   `json:"preview_id"`
	Changes          []chunirecDateChangeDTO  `json:"changes"`
	Histories        []chunirecDateHistoryDTO `json:"histories"`
	UnknownDateCount int                      `json:"unknown_date_count"`
}

func (h *ChunirecDateHandler) Preview(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	preview, err := h.usecase.Preview(c.Request().Context(), user.ID, req.Token)
	if err != nil {
		return mapChunirecDateError(c, err)
	}

	changes := make([]chunirecDateChangeDTO, 0, len(preview.Changes))
	for _, row := range preview.Changes {
		changes = append(changes, chunirecDateChangeDTO{
			ID: row.ID, Title: row.Title, Difficulty: row.Difficulty, Attribute: row.Attribute,
			Score: row.Score, Before: row.Before, After: row.After,
		})
	}
	histories := make([]chunirecDateHistoryDTO, 0, len(preview.Histories))
	for _, row := range preview.Histories {
		histories = append(histories, toChunirecDateHistoryDTO(row))
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, chunirecDatePreviewDTO{
		InitialSyncAt: preview.InitialSyncAt, PreviewID: preview.ID, Changes: changes, Histories: histories, UnknownDateCount: preview.UnknownDateCount,
	})
}

func (h *ChunirecDateHandler) Apply(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	var req struct {
		Token     string `json:"token"`
		PreviewID string `json:"preview_id"`
	}
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	applied, err := h.usecase.Apply(c.Request().Context(), user.ID, req.Token, req.PreviewID)
	if err != nil {
		return mapChunirecDateError(c, err)
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, struct {
		Updated  int `json:"updated"`
		Inserted int `json:"inserted"`
	}{Updated: len(applied.Changes), Inserted: len(applied.Histories)})
}

// retryAfterSeconds は Retry-After に返す秒数を、切り上げて最小1秒で求める。
func retryAfterSeconds(retryAt, now time.Time) int {
	return max(1, int(math.Ceil(retryAt.Sub(now).Seconds())))
}

func mapChunirecDateError(c *echo.Context, err error) error {
	var rateLimit *entity.ChunirecDateRateLimitError
	switch {
	case errors.As(err, &rateLimit):
		// 流量上限に達したため、再試行してよい時刻をクライアントへ伝える。
		c.Response().Header().Set(echo.HeaderRetryAfter, strconv.Itoa(retryAfterSeconds(rateLimit.RetryAt, time.Now())))
		return apierror.ErrTooManyRequests.WithInternal(err)
	case errors.Is(err, entity.ErrChunirecDateToken):
		return apierror.ErrBadRequest.WithInternal(err)
	case errors.Is(err, usecase.ErrChunirecDatePlayer):
		return apierror.ErrPlayerNotLinked.WithInternal(err)
	case errors.Is(err, usecase.ErrChunirecDatePreview):
		return apierror.ErrConflict.WithInternal(err)
	case errors.Is(err, entity.ErrChunirecDateSource):
		return apierror.New(apierror.CodeInternalError, http.StatusBadGateway).WithInternal(err)
	default:
		return apierror.FromUsecaseError(err)
	}
}
