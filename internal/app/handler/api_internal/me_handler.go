package api_internal

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	dto_internal "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// MeHandler は認証済みユーザー向けエンドポイントを扱います。
type MeHandler struct {
	playerDataUsecase usecase.PlayerDataUsecase
}

// GetLatestPlayerUpdate は認証済みユーザーの最新プレイヤーデータ登録結果を返します。
func (h *MeHandler) GetLatestPlayerUpdate(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	raw, err := h.playerDataUsecase.GetLatestUpdate(c.Request().Context(), user)
	if errors.Is(err, usecase.ErrPlayerLatestUpdateNotFound) {
		return c.NoContent(http.StatusNoContent)
	}
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	var response dto_internal.PlayerLatestUpdateResult
	if err := json.Unmarshal(raw, &response); err != nil {
		return apierror.ErrInternalError.WithInternal(err)
	}
	return c.JSON(http.StatusOK, &response)
}

// GetRecentPlayerUpdates は本人の直近5件の登録結果を返します。
func (h *MeHandler) GetRecentPlayerUpdates(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}
	updates, err := h.playerDataUsecase.GetRecentUpdates(c.Request().Context(), user)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}
	responses := make([]dto_internal.PlayerLatestUpdateResult, 0, len(updates))
	for _, raw := range updates {
		var response dto_internal.PlayerLatestUpdateResult
		if err := json.Unmarshal(raw, &response); err != nil {
			return apierror.ErrInternalError.WithInternal(err)
		}
		responses = append(responses, response)
	}
	return c.JSON(http.StatusOK, responses)
}

// NewMeHandler は MeHandler のインスタンスを生成します。
func NewMeHandler(playerDataUsecase usecase.PlayerDataUsecase) *MeHandler {
	return &MeHandler{playerDataUsecase: playerDataUsecase}
}

// RegisterData はプレイヤーデータの登録を受け付けます。
// デフォルトではbase64+gzip圧縮形式を受け入れ、クエリパラメータformat=jsonの場合は生JSONを受け入れます。
// 公式エクスポートJSONの前方互換のため BindStrictJSON は使わず、未知フィールドは無視して警告ログのみ出力します。
func (h *MeHandler) RegisterData(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	format := c.QueryParam("format")

	raw, exceeded, err := readAllWithMaxBytes(c.Request().Body, info.PlayerDataMaxBytes)
	if err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if exceeded {
		return apierror.ErrPayloadTooLarge
	}
	if len(raw) == 0 {
		return apierror.ErrBadRequest
	}

	var jsonData []byte
	var hash [32]byte

	if format == "json" {
		jsonData = raw
		hash = sha256.Sum256(raw)
	} else {
		decompressed, exceeded, err := decodeAndDecompressGzipBase64(raw)
		if err != nil {
			return apierror.ErrBadRequest.WithInternal(err)
		}
		if exceeded {
			return apierror.ErrPayloadTooLarge
		}

		jsonData = decompressed
		// format=json と同じ内容を同じハッシュで扱えるよう、圧縮前のJSONに対して計算します。
		hash = sha256.Sum256(decompressed)
	}

	hashText := hex.EncodeToString(hash[:])

	// 公式エクスポートJSONの前方互換性を保つため、未知フィールドは警告ログへ記録して登録を継続します。
	request, unknownFields, err := decodePlayerDataRequest(jsonData)
	if err != nil {
		return apierror.ErrBadRequest.WithInternal(err)
	}
	if len(unknownFields) > 0 {
		slog.WarnContext(c.Request().Context(), "unknown fields in player data payload", "unknown_fields", unknownFields, "user_id", user.ID)
	}

	payload := request.toUsecase()

	result, err := h.playerDataUsecase.Register(c.Request().Context(), user, &payload, hashText)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.JSON(http.StatusOK, toPlayerDataResponse(result))
}

// DeletePlayerData はプレイヤーデータの削除（連携解除）を扱います。
func (h *MeHandler) DeletePlayerData(c *echo.Context) error {
	user, err := getUser(c)
	if err != nil {
		return err
	}

	if err := h.playerDataUsecase.Delete(c.Request().Context(), user); err != nil {
		return apierror.FromUsecaseError(err)
	}

	return c.NoContent(http.StatusNoContent)
}

// decodeAndDecompressGzipBase64 はbase64エンコードされたgzip圧縮データをデコード・解凍します。
// 圧縮爆弾によるメモリ枯渇を防ぐため、解凍後が上限を超えたら読むのをやめて exceeded を返します。
func decodeAndDecompressGzipBase64(data []byte) (decompressed []byte, exceeded bool, err error) {
	decoded := make([]byte, base64.StdEncoding.DecodedLen(len(data)))
	n, err := base64.StdEncoding.Decode(decoded, data)
	if err != nil {
		return nil, false, err
	}
	decoded = decoded[:n]

	gzipReader, err := gzip.NewReader(bytes.NewReader(decoded))
	if err != nil {
		return nil, false, err
	}
	defer gzipReader.Close()

	return readAllWithMaxBytes(gzipReader, info.PlayerDataMaxBytes)
}
