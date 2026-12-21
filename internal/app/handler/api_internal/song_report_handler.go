package api_internal

import (
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	internaldto "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// SongReportHandler は楽曲・譜面データの報告と、その審査のリクエストを処理します。
type SongReportHandler struct {
	usecase usecase.SongReportUsecase
}

// NewSongReportHandler は SongReportHandler を生成します。
func NewSongReportHandler(songReportUsecase usecase.SongReportUsecase) *SongReportHandler {
	return &SongReportHandler{usecase: songReportUsecase}
}

// ReportSong はログイン済みユーザーからの通常楽曲への報告を受け付けます。
func (h *SongReportHandler) ReportSong(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	songID, apiErr := apphandler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	var req internaldto.SongReportRequest
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrValidationFailedBadRequest.WithInternal(err)
	}
	report, err := h.usecase.ReportSong(c.Request().Context(), user.ID, songID, usecase.SongReportInput{
		Field:      req.Field,
		Difficulty: req.Difficulty,
		Value:      req.Value,
	})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusCreated, &internaldto.SongReportCreatedResponse{ID: report.DisplayID.String()})
}

// ReportWorldsendSong はログイン済みユーザーからの WORLD'S END 楽曲への報告を受け付けます。
func (h *SongReportHandler) ReportWorldsendSong(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	songID, apiErr := apphandler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	var req internaldto.WorldsendSongReportRequest
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrValidationFailedBadRequest.WithInternal(err)
	}
	report, err := h.usecase.ReportWorldsendSong(c.Request().Context(), user.ID, songID, usecase.SongReportInput{
		Field: req.Field,
		Value: req.Value,
	})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusCreated, &internaldto.SongReportCreatedResponse{ID: report.DisplayID.String()})
}

// List は未処理の報告を返します。
func (h *SongReportHandler) List(c *echo.Context) error {
	summaries, err := h.usecase.List(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusOK, internaldto.ToSongReportsResponse(summaries))
}

// Accept は報告を採用して楽曲・譜面に反映します。
func (h *SongReportHandler) Accept(c *echo.Context) error {
	if err := h.usecase.Accept(c.Request().Context(), c.Param("id")); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// Reject は報告を却下します。
func (h *SongReportHandler) Reject(c *echo.Context) error {
	if err := h.usecase.Reject(c.Request().Context(), c.Param("id")); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
