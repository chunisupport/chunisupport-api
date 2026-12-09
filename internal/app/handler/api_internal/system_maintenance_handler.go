package api_internal

import (
	"context"
	"net/http"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

type systemMaintenanceUsecase interface {
	usecase.MaintenanceStateProvider
	Update(ctx context.Context, actorUserID int, enabled bool, comment string) (usecase.MaintenanceState, error)
	Schedule(ctx context.Context, actorUserID int, comment string, startAt time.Time) (usecase.MaintenanceState, error)
	CancelSchedule(ctx context.Context, actorUserID int) (usecase.MaintenanceState, error)
}

type systemMaintenanceRequest struct {
	Enabled          *bool      `json:"enabled"`
	Comment          string     `json:"comment"`
	ScheduledStartAt *time.Time `json:"scheduled_start_at"`
}

type systemMaintenanceResponse struct {
	Status           string     `json:"status"`
	Comment          string     `json:"comment"`
	ScheduledStartAt *time.Time `json:"scheduled_start_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// SystemMaintenanceHandler は公開状態確認とADMINによる状態変更を処理します。
type SystemMaintenanceHandler struct {
	usecase systemMaintenanceUsecase
}

// NewSystemMaintenanceHandler はSystemMaintenanceHandlerを生成します。
func NewSystemMaintenanceHandler(maintenanceUsecase systemMaintenanceUsecase) *SystemMaintenanceHandler {
	return &SystemMaintenanceHandler{usecase: maintenanceUsecase}
}

// Status は現在の運用状態を認証不要で返します。
func (h *SystemMaintenanceHandler) Status(c *echo.Context) error {
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toSystemMaintenanceResponse(h.usecase.Current()))
}

// Update はADMINが指定したメンテナンス状態を保存します。
func (h *SystemMaintenanceHandler) Update(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	var request systemMaintenanceRequest
	if err := apphandler.BindStrictJSON(c, &request); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if request.Enabled == nil {
		return apierror.ErrBadRequest
	}

	var state usecase.MaintenanceState
	if request.ScheduledStartAt != nil {
		// 開始予約は開始操作の一種のため、終了操作との組み合わせは受け付けません。
		if !*request.Enabled {
			return apierror.ErrBadRequest
		}
		state, err = h.usecase.Schedule(
			c.Request().Context(),
			user.ID,
			request.Comment,
			*request.ScheduledStartAt,
		)
	} else {
		state, err = h.usecase.Update(
			c.Request().Context(),
			user.ID,
			*request.Enabled,
			request.Comment,
		)
	}
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toSystemMaintenanceResponse(state))
}

// CancelSchedule は開始前のメンテナンス予約だけを取り消します。開始済みのメンテナンスは終了しません。
func (h *SystemMaintenanceHandler) CancelSchedule(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	state, err := h.usecase.CancelSchedule(c.Request().Context(), user.ID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toSystemMaintenanceResponse(state))
}

func toSystemMaintenanceResponse(state usecase.MaintenanceState) *systemMaintenanceResponse {
	status := systemStatusOperational
	if state.Enabled {
		status = systemStatusMaintenance
	}

	response := &systemMaintenanceResponse{
		Status:    status,
		Comment:   state.Comment,
		UpdatedAt: state.UpdatedAt,
	}
	if !state.ScheduledStartAt.IsZero() {
		response.ScheduledStartAt = new(state.ScheduledStartAt)
	}
	return response
}

var _ usecase.MaintenanceStateProvider = (systemMaintenanceUsecase)(nil)
