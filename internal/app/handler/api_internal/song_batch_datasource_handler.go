package api_internal

import (
	"context"
	"net/http"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	apphandler "github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
	"github.com/labstack/echo/v5"
)

type songBatchDatasourceUsecase interface {
	List(ctx context.Context) ([]*entity.SongBatchDatasource, error)
	Update(ctx context.Context, actorUserID int, sourceType songbatch.DataSourceType, enabled bool, location string) (*entity.SongBatchDatasource, error)
}

type songBatchDatasourceRequest struct {
	Enabled  *bool   `json:"enabled"`
	Location *string `json:"location"`
}

type songBatchDatasourceResponse struct {
	Type         string    `json:"type"`
	Enabled      bool      `json:"enabled"`
	CanDisable   bool      `json:"can_disable"`
	LocationKind string    `json:"location_kind"`
	Location     *string   `json:"location"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type songBatchDatasourceListResponse struct {
	Datasources []*songBatchDatasourceResponse `json:"datasources"`
}

// SongBatchDatasourceHandler はADMINによる楽曲バッチのデータソース設定の参照と変更を処理します。
type SongBatchDatasourceHandler struct {
	usecase songBatchDatasourceUsecase
}

// NewSongBatchDatasourceHandler は SongBatchDatasourceHandler を生成します。
func NewSongBatchDatasourceHandler(datasourceUsecase songBatchDatasourceUsecase) *SongBatchDatasourceHandler {
	return &SongBatchDatasourceHandler{usecase: datasourceUsecase}
}

// List は全データソースの設定を統合順に返します。
func (h *SongBatchDatasourceHandler) List(c *echo.Context) error {
	datasources, err := h.usecase.List(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	response := &songBatchDatasourceListResponse{Datasources: make([]*songBatchDatasourceResponse, 0, len(datasources))}
	for _, ds := range datasources {
		response.Datasources = append(response.Datasources, toSongBatchDatasourceResponse(ds))
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, response)
}

// Update はADMINが指定したデータソースの利用有無と取得先を保存します。
func (h *SongBatchDatasourceHandler) Update(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	sourceType, err := songbatch.ParseDataSourceType(c.Param("type"))
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	var request songBatchDatasourceRequest
	if err := apphandler.BindStrictJSON(c, &request); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if request.Enabled == nil || request.Location == nil {
		return apierror.ErrBadRequest
	}

	datasource, err := h.usecase.Update(c.Request().Context(), user.ID, sourceType, *request.Enabled, *request.Location)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(http.StatusOK, toSongBatchDatasourceResponse(datasource))
}

// toSongBatchDatasourceResponse は未設定の取得先を null として返します。
func toSongBatchDatasourceResponse(ds *entity.SongBatchDatasource) *songBatchDatasourceResponse {
	var location *string
	if ds.Location != "" {
		location = &ds.Location
	}
	return &songBatchDatasourceResponse{
		Type:         string(ds.Type),
		Enabled:      ds.Enabled,
		CanDisable:   ds.Type.CanBeDisabled(),
		LocationKind: string(ds.Type.LocationKind()),
		Location:     location,
		UpdatedAt:    ds.UpdatedAt,
	}
}
