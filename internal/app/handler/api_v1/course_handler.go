package api_v1

import (
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/dto/api_v1"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

type V1CourseHandler struct{ usecase usecase.CourseUsecase }

func NewV1CourseHandler(courseUsecase usecase.CourseUsecase) *V1CourseHandler {
	return &V1CourseHandler{usecase: courseUsecase}
}
func (h *V1CourseHandler) List(c *echo.Context) error {
	items, err := h.usecase.List(c.Request().Context(), false)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	result := make([]*api_v1.V1CourseDTO, 0, len(items))
	for _, item := range items {
		result = append(result, toV1CourseDTO(item))
	}
	return c.JSON(http.StatusOK, &api_v1.V1CourseListResponse{Courses: result})
}
func (h *V1CourseHandler) Get(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	item, err := h.usecase.Get(c.Request().Context(), displayID, false)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusOK, toV1CourseDTO(item))
}
func (h *V1CourseHandler) GetUserRecords(c *echo.Context) error {
	username, apiErr := handler.ValidateUsername(c.Param("username"))
	if apiErr != nil {
		return apiErr
	}
	viewer := handler.Viewer(c)
	result, err := h.usecase.GetUserRecords(c.Request().Context(), username, viewer)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusOK, &api_v1.V1CourseRecordListResponse{UpdatedAt: result.UpdatedAt, Courses: toV1CourseRecordDTOs(result.Records)})
}

func (h *V1CourseHandler) Create(c *echo.Context) error {
	var req api_v1.V1CreateCourseRequest
	if err := handler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := c.Validate(&req); err != nil {
		return apierror.ErrValidationFailed.WithInternal(err)
	}
	item, err := h.usecase.Create(c.Request().Context(), usecase.CreateCourseInput{Idx: req.Idx, Name: req.Name, Class: req.Class})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusCreated, toV1CourseDTO(item))
}
func (h *V1CourseHandler) Update(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	var req api_v1.V1UpdateCourseRequest
	if err := handler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := c.Validate(&req); err != nil {
		return apierror.ErrValidationFailed.WithInternal(err)
	}
	item, err := h.usecase.Update(c.Request().Context(), displayID, usecase.UpdateCourseInput{Name: req.Name, Class: req.Class})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusOK, toV1CourseDTO(item))
}

func (h *V1CourseHandler) ReplaceTracks(c *echo.Context) error {
	return handler.ReplaceCourseTracks(c, h.usecase)
}

func toV1CourseDTO(value *usecase.CourseOutput) *api_v1.V1CourseDTO {
	if value == nil {
		return nil
	}
	return &api_v1.V1CourseDTO{DisplayID: value.DisplayID, Idx: value.Idx, Name: value.Name, Class: value.Class, Tracks: handler.ToCourseTracksDTO(value.Tracks)}
}
func toV1CourseRecordDTOs(values []*usecase.CourseRecordOutput) []*api_v1.V1CourseRecordDTO {
	result := make([]*api_v1.V1CourseRecordDTO, 0, len(values))
	for _, value := range values {
		if value == nil {
			result = append(result, nil)
			continue
		}
		result = append(result, &api_v1.V1CourseRecordDTO{DisplayID: value.DisplayID, Idx: value.Idx, Name: value.Name, Class: value.Class, IsPlayed: value.IsPlayed, Score: value.Score, IsClear: value.IsClear, ComboLamp: value.ComboLamp, UpdatedAt: value.UpdatedAt})
	}
	return result
}
