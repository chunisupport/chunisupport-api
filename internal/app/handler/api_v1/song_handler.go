package api_v1

import (
	"fmt"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/dto"
	"github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/dto/api_v1"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// V1SongHandler は外部API v1 の楽曲関連エンドポイントを処理します。
type V1SongHandler struct {
	publicSongs       handler.SongListCache
	songUsecase       usecase.SongUsecase
	statsUsecase      usecase.ChartStatsUsecase
	masterCache       *masterdata.Cache
	staticMasterCache *masterdata.StaticCache
}

// NewV1SongHandler は新しい V1SongHandler を生成します。
func NewV1SongHandler(songUsecase usecase.SongUsecase, statsUsecase usecase.ChartStatsUsecase, masterCache *masterdata.Cache, staticMasterCache *masterdata.StaticCache) *V1SongHandler {
	return &V1SongHandler{
		songUsecase:       songUsecase,
		statsUsecase:      statsUsecase,
		masterCache:       masterCache,
		staticMasterCache: staticMasterCache,
	}
}

// GetSongs は全楽曲を取得します（WORLD'S END以外、削除済み除外）。
func (h *V1SongHandler) GetSongs(c *echo.Context) error {
	cached, err := h.publicSongs.Get(c.Request().Context(), h.songUsecase, "", func(catalog *songcatalog.Catalog) any {
		return &api_v1.V1SongsResponse{Songs: h.convertToV1SongDTOs(catalog.Songs(false))}
	})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	if cached != nil {
		return c.JSON(http.StatusOK, cached)
	}

	songsWithCharts, err := h.songUsecase.GetAllSongsExcludingWorldsend(c.Request().Context(), false, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	v1Songs := h.convertToV1SongDTOs(songsWithCharts)

	return c.JSON(http.StatusOK, &api_v1.V1SongsResponse{
		Songs: v1Songs,
	})
}

// GetSong は指定された外部向けIDの楽曲を取得します。
func (h *V1SongHandler) GetSong(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	song, err := h.songUsecase.GetSongByDisplayID(c.Request().Context(), displayID, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	v1SongDTO := h.convertToV1SongDTO(song)

	return c.JSON(http.StatusOK, v1SongDTO)
}

// GetChartStatsByDifficulty は指定されたDisplayIDと難易度の譜面統計を取得します。
func (h *V1SongHandler) GetChartStatsByDifficulty(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	difficultyPath := c.Param("difficulty")

	difficultyName, ok := handler.ParseDifficultyPath(difficultyPath)
	if !ok {
		return apierror.ErrInvalidDifficulty
	}

	stats, err := h.statsUsecase.GetChartStatsByDisplayIDAndDifficulty(c.Request().Context(), displayID, difficultyName, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	ratingBands := h.staticMasterCache.RatingBands

	return c.JSON(http.StatusOK, dto.ToSingleChartStatsResponse(c.Request().Context(), stats, ratingBands))
}

// UpdateSongs はAPIトークン認証済みの編集者向けに楽曲および譜面情報を一括更新します。
func (h *V1SongHandler) UpdateSongs(c *echo.Context) error {
	var requests []*api_v1.V1UpdateSongRequest
	if err := handler.BindStrictJSON(c, &requests); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if requests == nil {
		return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("requests: must be array, not null"))
	}

	internalRequests := make([]*api_internal.UpdateSongRequest, 0, len(requests))
	for idx, req := range requests {
		if req == nil {
			return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("requests[%d]: request is null", idx))
		}
		for diff, chart := range req.Charts {
			if chart == nil {
				return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("requests[%d].charts[%s]: chart is null", idx, diff))
			}
		}
		if err := c.Validate(req); err != nil {
			return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("requests[%d]: %w", idx, err))
		}
		internalRequests = append(internalRequests, req.ToInternalRequest())
	}

	if err := h.songUsecase.UpdateSongs(c.Request().Context(), handler.ToUpdateSongInputs(internalRequests)); err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.NoContent(http.StatusNoContent)
}

// UpdateChartConstant は公式IDと難易度の先頭3文字を使って譜面定数を更新します。
func (h *V1SongHandler) UpdateChartConstant(c *echo.Context) error {
	var request api_v1.UpdateChartConstantRequest
	if err := handler.BindStrictJSON(c, &request); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := c.Validate(&request); err != nil {
		return apierror.ErrValidationFailedBadRequest.WithInternal(err)
	}

	song, err := h.songUsecase.UpdateChartConstant(c.Request().Context(), usecase.UpdateChartConstantInput{
		OfficialIdx:    request.OfficialIdx,
		Difficulty:     request.Difficulty,
		Const:          *request.Const,
		IsConstUnknown: *request.IsConstUnknown,
	})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusOK, h.convertToV1SongDTO(song))
}

// convertToV1SongDTOs は Song のスライスを V1SongDTO のスライスに変換します。
func (h *V1SongHandler) convertToV1SongDTOs(songs []*entity.Song) []*api_v1.V1SongDTO {
	return api_v1.NewV1SongsResponse(
		songs,
		h.masterCache.GenreNamesByID,
		h.masterCache.DifficultyNamesByID,
		h.songUsecase.CalcSongMaxOP,
	).Songs
}

// convertToV1SongDTO は Song を V1SongDTO に変換します。
// Charts フィールドは難易度名をキーとするマップに変換されます。
// マッピングルール: 1->"BASIC", 2->"ADVANCED", 3->"EXPERT", 4->"MASTER", 5->"ULTIMA"
func (h *V1SongHandler) convertToV1SongDTO(song *entity.Song) *api_v1.V1SongDTO {
	return api_v1.NewV1SongDTO(
		song,
		h.masterCache.GenreNamesByID,
		h.masterCache.DifficultyNamesByID,
		h.songUsecase.CalcSongMaxOP,
	)
}
