package api_internal

import (
	"errors"
	"net/http"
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

type chunirecDatePreviewDTO struct {
	InitialSyncAt    *time.Time              `json:"initial_sync_at"`
	PreviewID        string                  `json:"preview_id"`
	Changes          []chunirecDateChangeDTO `json:"changes"`
	UnknownDateCount int                     `json:"unknown_date_count"`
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
		return mapChunirecDateError(err)
	}

	changes := make([]chunirecDateChangeDTO, 0, len(preview.Changes))
	for _, row := range preview.Changes {
		changes = append(changes, chunirecDateChangeDTO{
			ID: row.ID, Title: row.Title, Difficulty: row.Difficulty, Attribute: row.Attribute,
			Score: row.Score, Before: row.Before, After: row.After,
		})
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, chunirecDatePreviewDTO{
		InitialSyncAt: preview.InitialSyncAt, PreviewID: preview.ID, Changes: changes, UnknownDateCount: preview.UnknownDateCount,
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
	updated, err := h.usecase.Apply(c.Request().Context(), user.ID, req.Token, req.PreviewID)
	if err != nil {
		return mapChunirecDateError(err)
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, struct {
		Updated int `json:"updated"`
	}{Updated: updated})
}

func mapChunirecDateError(err error) error {
	switch {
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
