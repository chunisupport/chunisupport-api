package api_internal

import (
	"fmt"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/dto"
	"github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// SongHandler は曲関連のHTTPリクエストを処理します。
type SongHandler struct {
	publicSongs       handler.SongListCache
	songUsecase       usecase.SongUsecase
	statsUsecase      usecase.ChartStatsUsecase
	masterCache       *masterdata.Cache
	staticMasterCache *masterdata.StaticCache
}

// NewSongHandler は新しいSongHandlerを生成します。
func NewSongHandler(songUsecase usecase.SongUsecase, statsUsecase usecase.ChartStatsUsecase, masterCache *masterdata.Cache, staticMasterCache *masterdata.StaticCache) *SongHandler {
	return &SongHandler{
		songUsecase:       songUsecase,
		statsUsecase:      statsUsecase,
		masterCache:       masterCache,
		staticMasterCache: staticMasterCache,
	}
}

// GetSongs はWORLD'S END以外の現行楽曲を取得します。
// 応答に削除状態を持たないため、編集者にも削除済み楽曲は返しません。削除済み楽曲は GetEditorSongs で取得します。
func (h *SongHandler) GetSongs(c *echo.Context) error {
	cached, err := h.publicSongs.Get(c.Request().Context(), h.songUsecase, "", func(catalog *songcatalog.Catalog) any {
		return &api_internal.SongsResponse{Songs: h.convertToSongDTOs(catalog.Songs(false))}
	})
	if err != nil {
		return apierror.ErrInternalError.WithInternal(err)
	}
	if cached != nil {
		return c.JSON(http.StatusOK, cached)
	}

	songsWithCharts, err := h.songUsecase.GetAllSongsExcludingWorldsend(c.Request().Context(), false, nil)
	if err != nil {
		return apierror.ErrInternalError.WithInternal(err)
	}

	songDTOs := h.convertToSongDTOs(songsWithCharts)

	result := &api_internal.SongsResponse{
		Songs: songDTOs,
	}

	return c.JSON(http.StatusOK, result)
}

// GetSongsUpdatedAt は公開中の楽曲データの updated_at と変更世代を返します。
func (h *SongHandler) GetSongsUpdatedAt(c *echo.Context) error {
	output, err := h.songUsecase.GetSongsUpdatedAt(c.Request().Context())
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusOK, &api_internal.SongUpdatedAtDTO{
		UpdatedAt: output.UpdatedAt,
		Revision:  output.Revision,
	})
}

// GetSong は指定されたDisplayIDの現行楽曲を取得します。
// 応答に削除状態を持たないため、権限を渡さず削除済み楽曲を未検出として扱います。
func (h *SongHandler) GetSong(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	song, err := h.songUsecase.GetSongByDisplayID(c.Request().Context(), displayID, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	songDTO := h.convertToSongDTO(song)

	return c.JSON(http.StatusOK, songDTO)
}

// GetEditorSongs は編集者向けにWORLD'S END以外の全楽曲を取得します。
func (h *SongHandler) GetEditorSongs(c *echo.Context) error {
	requesterAccountTypeID := handler.GetRequesterAccountTypeID(c)
	songsWithCharts, err := h.songUsecase.GetAllSongsExcludingWorldsend(c.Request().Context(), true, requesterAccountTypeID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusOK, &api_internal.EditorSongsResponse{
		Songs: h.convertToEditorSongDTOs(songsWithCharts),
	})
}

// GetEditorSong は編集者向けに指定されたDisplayIDの楽曲を取得します。
func (h *SongHandler) GetEditorSong(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	requesterAccountTypeID := handler.GetRequesterAccountTypeID(c)
	song, err := h.songUsecase.GetSongByDisplayID(c.Request().Context(), displayID, requesterAccountTypeID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusOK, h.convertToEditorSongDTO(song))
}

// GetChartStatsByDifficulty は指定されたDisplayIDと難易度の譜面統計を取得します。
func (h *SongHandler) GetChartStatsByDifficulty(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	difficultyPath := c.Param("difficulty")

	difficultyName, ok := handler.ParseDifficultyPath(difficultyPath)
	if !ok {
		return apierror.ErrInvalidDifficulty
	}

	requesterAccountTypeID := handler.GetRequesterAccountTypeID(c)
	stats, err := h.statsUsecase.GetChartStatsByDisplayIDAndDifficulty(c.Request().Context(), displayID, difficultyName, requesterAccountTypeID)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	ratingBands := h.staticMasterCache.RatingBands

	return c.JSON(http.StatusOK, dto.ToSingleChartStatsResponse(c.Request().Context(), stats, ratingBands))
}

// DeleteSong は指定されたDisplayIDの楽曲を論理削除します。
func (h *SongHandler) DeleteSong(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	if err := h.songUsecase.DeleteSong(c.Request().Context(), displayID); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// DeleteUltimaChart は通常楽曲に登録された ULTIMA 譜面を物理削除します。
func (h *SongHandler) DeleteUltimaChart(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	if err := h.songUsecase.DeleteUltimaChart(c.Request().Context(), displayID); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// CreateSong は新規楽曲を追加します。
func (h *SongHandler) CreateSong(c *echo.Context) error {
	var req api_internal.CreateSongRequest
	if err := handler.BindStrictJSON(c, &req); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if err := c.Validate(&req); err != nil {
		return err
	}
	for _, chart := range req.Charts {
		if chart == nil {
			return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("charts: chart element is null"))
		}
		if err := c.Validate(chart); err != nil {
			return err
		}
	}

	input := &usecase.CreateSongInput{
		OfficialIdx:    req.OfficialIdx,
		Title:          req.Title,
		WikiPageTitle:  req.WikiPageTitle,
		Reading:        req.Reading,
		Artist:         req.Artist,
		Genre:          req.Genre,
		BPM:            req.BPM,
		ReleasedAt:     req.ReleasedAt.TimePtr(),
		Jacket:         req.Jacket,
		IsNew:          req.IsNew,
		UnlockRequired: req.UnlockRequired,
		Charts:         convertToCreateChartInputs(req.Charts),
	}

	song, err := h.songUsecase.CreateSong(c.Request().Context(), input)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusCreated, h.convertToEditorSongDTO(song))
}

func convertToCreateChartInputs(reqs []*api_internal.CreateChartRequest) []*usecase.CreateChartInput {
	inputs := make([]*usecase.CreateChartInput, 0, len(reqs))
	for _, r := range reqs {
		if r == nil {
			continue
		}
		inputs = append(inputs, &usecase.CreateChartInput{
			Difficulty:     r.Difficulty,
			Const:          r.Const,
			IsConstUnknown: r.IsConstUnknown,
			Notes:          r.Notes,
			NotesDesigner:  r.NotesDesigner,
		})
	}
	return inputs
}

// RestoreSong は指定されたDisplayIDの楽曲を復活させます。
func (h *SongHandler) RestoreSong(c *echo.Context) error {
	displayID, apiErr := handler.ValidateDisplayID(c.Param("id"))
	if apiErr != nil {
		return apiErr
	}
	if err := h.songUsecase.RestoreSong(c.Request().Context(), displayID); err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// UpdateSongs は楽曲および譜面情報を一括更新します。
func (h *SongHandler) UpdateSongs(c *echo.Context) error {
	var requests []*api_internal.UpdateSongRequest
	if err := handler.BindStrictJSON(c, &requests); err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if requests == nil {
		return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("requests: must be array, not null"))
	}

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
	}

	if err := h.songUsecase.UpdateSongs(c.Request().Context(), handler.ToUpdateSongInputs(requests)); err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.NoContent(http.StatusNoContent)
}

// convertToSongDTOs は Song のスライスを SongDTO のスライスに変換します。
func (h *SongHandler) convertToSongDTOs(songs []*entity.Song) []*api_internal.SongDTO {
	songDTOs := make([]*api_internal.SongDTO, 0, len(songs))
	for _, song := range songs {
		songDTOs = append(songDTOs, h.convertToSongDTO(song))
	}
	return songDTOs
}

// convertToSongDTO は Song を SongDTO に変換します。
// Charts フィールドは難易度名をキーとするマップに変換されます。
// マッピングルール: 1->"BASIC", 2->"ADVANCED", 3->"EXPERT", 4->"MASTER", 5->"ULTIMA"
func (h *SongHandler) convertToSongDTO(song *entity.Song) *api_internal.SongDTO {
	maxOP := h.songUsecase.CalcSongMaxOP(song)
	songDTO := api_internal.ToSongDTO(song, h.masterCache.GenreNamesByID, maxOP)

	difficultyNames := h.masterCache.DifficultyNamesByID

	songDTO.Charts = handler.BuildChartsMap(song.Charts, difficultyNames, func(chart *entity.Chart) *api_internal.ChartDTO {
		return api_internal.ToChartDTO(chart)
	})
	return songDTO
}

// convertToEditorSongDTOs は Song のスライスを EditorSongDTO のスライスに変換します。
func (h *SongHandler) convertToEditorSongDTOs(songs []*entity.Song) []*api_internal.EditorSongDTO {
	songDTOs := make([]*api_internal.EditorSongDTO, 0, len(songs))
	for _, song := range songs {
		songDTOs = append(songDTOs, h.convertToEditorSongDTO(song))
	}
	return songDTOs
}

// convertToEditorSongDTO は Song を EditorSongDTO に変換します。
// EditorOrderedChartsMap を使用して譜面の updated_at を含めます。
func (h *SongHandler) convertToEditorSongDTO(song *entity.Song) *api_internal.EditorSongDTO {
	if song == nil {
		return nil
	}
	base := h.convertToSongDTO(song)

	editorCharts := api_internal.EditorOrderedChartsMap(
		handler.BuildChartsMap(song.Charts, h.masterCache.DifficultyNamesByID, func(chart *entity.Chart) *api_internal.EditorChartDTO {
			return api_internal.ToEditorChartDTO(chart)
		}),
	)

	return &api_internal.EditorSongDTO{
		SongDTO:   base,
		IsDeleted: song.IsDeleted,
		UpdatedAt: song.UpdatedAt,
		Charts:    editorCharts,
	}
}
