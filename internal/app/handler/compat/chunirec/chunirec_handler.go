package chunirec

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// ChunirecHandler はchunirec互換APIのハンドラです
type ChunirecHandler struct {
	publicSongs     handler.SongListCache
	songUsecase     usecase.SongUsecase
	userUsecase     usecase.UserUsecase
	chunirecUsecase usecase.ChunirecUsecase
	masterCache     *masterdata.Cache
	location        *time.Location
}

// NewChunirecHandler はChunirecHandlerの新しいインスタンスを返します
func NewChunirecHandler(songUsecase usecase.SongUsecase, userUsecase usecase.UserUsecase, chunirecUsecase usecase.ChunirecUsecase, masterCache *masterdata.Cache, location *time.Location) *ChunirecHandler {
	if location == nil {
		location = time.UTC
	}
	return &ChunirecHandler{
		songUsecase:     songUsecase,
		userUsecase:     userUsecase,
		chunirecUsecase: chunirecUsecase,
		masterCache:     masterCache,
		location:        location,
	}
}

// GetMusicShowAll は全楽曲情報をchunirec互換形式で返します
// GET /compat/chunirec/2.0/music/showall
func (h *ChunirecHandler) GetMusicShowAll(c *echo.Context) error {
	cached, err := h.publicSongs.Get(c.Request().Context(), h.songUsecase, "", func(catalog *songcatalog.Catalog) any {
		return ToMusicShowAllResponse(catalog.Songs(false), h.masterCache.SongMasters())
	})
	if err != nil {
		return err
	}
	if cached != nil {
		return c.JSON(http.StatusOK, cached)
	}

	ctx := c.Request().Context()

	songs, err := h.songUsecase.GetAllSongsExcludingWorldsend(ctx, false, nil)
	if err != nil {
		return err
	}

	masters := h.masterCache.SongMasters()
	response := ToMusicShowAllResponse(songs, masters)

	return c.JSON(http.StatusOK, response)
}

// GetMusicShow は指定されたDisplay IDの楽曲情報をchunirec互換形式で返します
// GET /compat/chunirec/2.0/music/show?id=xxx
func (h *ChunirecHandler) GetMusicShow(c *echo.Context) error {
	ctx := c.Request().Context()

	displayID := c.QueryParam("id")
	if displayID == "" {
		return apierror.ErrValidationFailed
	}
	validDisplayID, apiErr := handler.ValidateDisplayID(displayID)
	if apiErr != nil {
		return apiErr
	}

	song, err := h.songUsecase.GetSongByDisplayID(ctx, validDisplayID, nil)
	if err != nil {
		if errors.Is(err, repository.ErrSongNotFound) {
			return apierror.ErrSongNotFound
		}
		if !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "failed to get song", "displayID", displayID, "error", err)
		}
		return apierror.ErrInternalError.WithInternal(err)
	}

	masters := h.masterCache.SongMasters()
	response := ToMusicShowResponse(song, masters)

	return c.JSON(http.StatusOK, response)
}

// GetRecordsShowAll は指定ユーザーの通常譜面全レコードをchunirec互換形式で返します。
// GET /compat/chunirec/2.0/records/showall
func (h *ChunirecHandler) GetRecordsShowAll(c *echo.Context) error {
	ctx := c.Request().Context()

	username, apiErr := h.resolveTargetUsername(c)
	if apiErr != nil {
		return apiErr
	}

	viewer := handler.Viewer(c)

	result, err := h.chunirecUsecase.GetRecords(ctx, username, viewer)
	if err != nil {
		return toUserLookupError(ctx, err, "failed to get user records", username)
	}

	response := ToChunirecRecordsResponse(result, h.location)

	return c.JSON(http.StatusOK, response)
}

// GetRecordsRatingData は指定ユーザーのレーティング枠をchunirec互換形式で返します。
// 枠の選出は /v1/users/:username/rating と同じ保存済みの枠を使います。
// GET /compat/chunirec/2.0/records/rating_data
func (h *ChunirecHandler) GetRecordsRatingData(c *echo.Context) error {
	ctx := c.Request().Context()

	username, apiErr := h.resolveTargetUsername(c)
	if apiErr != nil {
		return apiErr
	}

	result, err := h.userUsecase.GetUserProfileRatingView(ctx, username, handler.Viewer(c))
	if err != nil {
		return toUserLookupError(ctx, err, "failed to get user rating data", username)
	}

	return c.JSON(http.StatusOK, ToRatingDataResponse(result, h.masterCache.SongMasters(), h.location))
}

// Deprecated: 既存利用者の文字列型レーティングを維持します。新規利用にはGetRecordsProfileを使用してください。
func (h *ChunirecHandler) GetUserShow(c *echo.Context) error {
	profile, username, err := h.getProfile(c)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToChunirecUserShowDTO(profile, username, h.masterCache, h.location))
}

func (h *ChunirecHandler) GetRecordsProfile(c *echo.Context) error {
	profile, _, err := h.getProfile(c)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToChunirecRecordsProfileDTO(profile, h.masterCache, h.location))
}

// getProfile は対象ユーザーのプロフィールと、解決した対象ユーザー名を返します。
func (h *ChunirecHandler) getProfile(c *echo.Context) (*repository.ChunirecProfile, string, error) {
	ctx := c.Request().Context()

	validUsername, apiErr := h.resolveTargetUsername(c)
	if apiErr != nil {
		return nil, "", apiErr
	}

	// viewer は非公開ユーザーの閲覧判定に使う閲覧者（公開ユーザーのみのトークンでは nil）
	viewer := handler.Viewer(c)

	result, err := h.chunirecUsecase.GetProfile(ctx, validUsername, viewer)
	if err != nil {
		return nil, "", toUserLookupError(ctx, err, "failed to get user profile", validUsername)
	}

	return result, validUsername, nil
}

// toUserLookupError はユーザー対象の取得エラーを互換APIのエラーへ変換します。
func toUserLookupError(ctx context.Context, err error, message, username string) error {
	switch {
	case errors.Is(err, usecase.ErrUserNotFound), errors.Is(err, usecase.ErrUserPrivate):
		// セキュリティ: 非公開と存在しないユーザーを区別しない
		return apierror.ErrUserNotFound
	default:
		if !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, message, "username", username, "error", err)
		}
		return apierror.ErrInternalError.WithInternal(err)
	}
}

func (h *ChunirecHandler) resolveTargetUsername(c *echo.Context) (string, *apierror.APIError) {
	username := c.QueryParam("user_name")
	if username == "" {
		if userEntity := handler.Requester(c); userEntity != nil {
			username = userEntity.Username.String()
		} else {
			return "", apierror.ErrUnauthorized
		}
	}

	return handler.ValidateUsername(username)
}
