package reiwa

import (
	"encoding/json"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// ReiwaHandler はreiwa互換APIのハンドラです
type ReiwaHandler struct {
	originalSongs     handler.SongListCache
	chunirecSongs     handler.SongListCache
	songUsecase       usecase.SongUsecase
	worldsendUsecase  usecase.WorldsendUsecase
	masterDataUsecase usecase.MasterDataUsecase
	masterCache       *masterdata.Cache
}

// NewReiwaHandler はReiwaHandlerの新しいインスタンスを返します
func NewReiwaHandler(songUsecase usecase.SongUsecase, worldsendUsecase usecase.WorldsendUsecase, masterDataUsecase usecase.MasterDataUsecase, masterCache *masterdata.Cache) *ReiwaHandler {
	return &ReiwaHandler{
		songUsecase:       songUsecase,
		worldsendUsecase:  worldsendUsecase,
		masterDataUsecase: masterDataUsecase,
		masterCache:       masterCache,
	}
}

// GetChunithmRecordOriginal はWORLD'S END以外の全楽曲の通常譜面情報をフラットな配列で返します
// GET /compat/reiwa/1/chunithm_record/original
func (h *ReiwaHandler) GetChunithmRecordOriginal(c *echo.Context) error {
	ctx := c.Request().Context()
	versions := h.masterCache.PublicVersionsByID()
	// バージョンの改名・公開時刻は楽曲の変更世代には含まれません。
	versionKey, err := json.Marshal(versions)
	if err != nil {
		return apierror.ErrInternalError.WithInternal(err)
	}
	cached, err := h.originalSongs.Get(ctx, h.songUsecase, string(versionKey), func(catalog *songcatalog.Catalog) any {
		return toChunithmRecordOriginalResponse(catalog.Songs(false), h.masterCache, versions)
	})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	if cached != nil {
		return c.JSON(http.StatusOK, cached)
	}

	songs, err := h.songUsecase.GetAllSongsExcludingWorldsend(ctx, false, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	response := toChunithmRecordOriginalResponse(songs, h.masterCache, versions)

	return c.JSON(http.StatusOK, response)
}

// GetChunithmVersions は元APIと同じトップレベル配列を維持してCHUNITHMのバージョン一覧を返します。
// GET /compat/reiwa/1/chunithm_versions.json
func (h *ReiwaHandler) GetChunithmVersions(c *echo.Context) error {
	versions := h.masterDataUsecase.GetVersions(c.Request().Context())
	return c.JSON(http.StatusOK, ToChunithmVersionsResponse(versions))
}

func (h *ReiwaHandler) GetChunirecAll(c *echo.Context) error {
	ctx := c.Request().Context()
	cached, err := h.chunirecSongs.Get(ctx, h.songUsecase, "", func(catalog *songcatalog.Catalog) any {
		return ToChunirecAllResponse(catalog.Songs(false), catalog.WorldsendSongs(false), h.masterCache)
	})
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	if cached != nil {
		return c.JSON(http.StatusOK, cached)
	}

	songs, err := h.songUsecase.GetAllSongsExcludingWorldsend(ctx, false, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	worldsendSongs, err := h.worldsendUsecase.GetAllWorldsendSongs(ctx, false, nil)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	return c.JSON(http.StatusOK, ToChunirecAllResponse(songs, worldsendSongs, h.masterCache))
}
