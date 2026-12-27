package api_internal

import (
	"net/http"
	"strconv"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/goalcondition"
	internaldto "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/goaljson"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// GoalHandler は目標APIを扱います。
type GoalHandler struct {
	goalUsecase usecase.GoalUsecase
}

// NewGoalHandler は GoalHandler を生成します。
func NewGoalHandler(goalUsecase usecase.GoalUsecase) *GoalHandler {
	return &GoalHandler{goalUsecase: goalUsecase}
}

func (h *GoalHandler) List(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	goals, err := h.goalUsecase.List(c.Request().Context(), user.ID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	items := make([]*internaldto.GoalResponse, 0, len(goals))
	for _, g := range goals {
		item, err := toGoalResponse(g)
		if err != nil {
			return apierror.FromUsecaseError(err)
		}
		items = append(items, item)
	}
	return c.JSON(http.StatusOK, &internaldto.GoalsResponse{Goals: items})
}

func (h *GoalHandler) Create(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	var req internaldto.GoalRequest
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := c.Validate(&req); err != nil {
		return err
	}
	goal, err := h.goalUsecase.Create(c.Request().Context(), user.ID, toGoalInput(&req))
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	response, err := toGoalResponse(goal)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusCreated, response)
}

func (h *GoalHandler) Update(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	id64, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	var req internaldto.GoalRequest
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := c.Validate(&req); err != nil {
		return err
	}
	goal, err := h.goalUsecase.Update(c.Request().Context(), user.ID, uint32(id64), toGoalInput(&req))
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	response, err := toGoalResponse(goal)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusOK, response)
}

func (h *GoalHandler) Delete(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	id64, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := h.goalUsecase.Delete(c.Request().Context(), user.ID, uint32(id64)); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// Reorder はフロントエンドが指定した目標IDの順序を保存します。
func (h *GoalHandler) Reorder(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	var req internaldto.GoalOrderRequest
	if err := apphandler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if req.GoalIDs == nil {
		return apierror.ErrBadRequest
	}
	if err := h.goalUsecase.Reorder(c.Request().Context(), user.ID, req.GroupID, req.GoalIDs); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// toGoalInput はリクエストのJSONをドメインの型へ変換します。
// 解釈できない項目は nil のまま渡し、ユースケースが他の項目との検証順に従ってエラーを決めます。
func toGoalInput(req *internaldto.GoalRequest) *usecase.GoalInput {
	var params *goalcondition.ParamsFields
	if fields, err := goaljson.DecodeParams(req.AchievementParams); err == nil {
		params = &fields
	}
	var attributes *goalcondition.AttributesFields
	if fields, err := goaljson.DecodeAttributes(req.Attributes); err == nil {
		attributes = &fields
	}
	return &usecase.GoalInput{
		GroupID:                     req.GroupID,
		Title:                       req.Title,
		AchievementType:             req.AchievementType,
		AchievementParams:           params,
		Attributes:                  attributes,
		InvertValue:                 req.InvertValue,
		InvertPercentage:            req.InvertPercentage,
		GaugeStart:                  req.GaugeStart,
		ApplyGaugeStartToPercentage: req.ApplyGaugeStartToPercentage,
	}
}

func toGoalResponse(goal *usecase.GoalOutput) (*internaldto.GoalResponse, error) {
	params, err := goaljson.EncodeParams(goal.AchievementParams)
	if err != nil {
		return nil, err
	}
	attributes, err := goaljson.EncodeAttributes(goal.Attributes)
	if err != nil {
		return nil, err
	}
	return &internaldto.GoalResponse{
		ID:                          goal.ID,
		GroupID:                     goal.GroupID,
		Title:                       goal.Title,
		AchievementType:             goal.AchievementType,
		AchievementParams:           params,
		Attributes:                  attributes,
		InvertValue:                 goal.InvertValue,
		InvertPercentage:            goal.InvertPercentage,
		GaugeStart:                  goal.GaugeStart,
		ApplyGaugeStartToPercentage: goal.ApplyGaugeStartToPercentage,
		SortOrder:                   goal.SortOrder,
		CreatedAt:                   goal.CreatedAt,
	}, nil
}
