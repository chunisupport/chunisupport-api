package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/labstack/echo/v5"
)

// CustomHTTPErrorHandler はカスタムエラーハンドラーです
func CustomHTTPErrorHandler(c *echo.Context, err error) {
	var httpStatus int
	var errorCode string
	errorMessage := ""
	var errorDetails []apierror.ValidationErrorDetail

	if apiErr, ok := errors.AsType[*apierror.APIError](err); ok {
		httpStatus = apiErr.HTTPStatus
		errorCode = apiErr.Code
		errorMessage, errorDetails = buildClientErrorInfo(apiErr)
	} else if httpStatus = echo.StatusCode(err); httpStatus != 0 {
		errorCode = httpStatusToErrorCode(httpStatus)
	} else {
		httpStatus = http.StatusInternalServerError
		errorCode = apierror.CodeInternalError
	}

	if response, _ := echo.UnwrapResponse(c.Response()); response != nil && response.Committed {
		return
	}

	// クライアント切断はサーバー障害ではないため、500 として扱わずに記録だけ残します。
	// 応答は届かないが、未送信のまま返すと net/http が 200 を書き込むため 499 を明示します。
	if errors.Is(err, context.Canceled) {
		slog.InfoContext(c.Request().Context(), "HTTP request canceled by client",
			"method", c.Request().Method,
			"path", c.Request().URL.Path,
			"remote_addr", c.RealIP(),
			"status", info.StatusClientClosedRequest,
			"error", SanitizeLogValue(err.Error()),
		)
		if err := c.NoContent(info.StatusClientClosedRequest); err != nil {
			slog.DebugContext(c.Request().Context(), "Failed to send client closed response", "error", err)
		}
		return
	}

	if errorCode == apierror.CodeMaintenanceMode {
		setMaintenanceResponseHeaders(c)
	}

	logError(httpStatus, errorCode, err, c)

	if err := c.JSON(httpStatus, apierror.ErrorResponse{
		Error: struct {
			Status  int                              `json:"status"`
			Code    string                           `json:"code"`
			Message string                           `json:"message,omitempty"`
			Details []apierror.ValidationErrorDetail `json:"details,omitempty"`
		}{
			Status:  httpStatus,
			Code:    errorCode,
			Message: errorMessage,
			Details: errorDetails,
		},
	}); err != nil {
		slog.ErrorContext(c.Request().Context(), "Failed to send error response", "error", err)
	}
}

func buildClientErrorInfo(apiErr *apierror.APIError) (string, []apierror.ValidationErrorDetail) {
	if apiErr == nil || apiErr.Code != apierror.CodeValidationFailed {
		return "", nil
	}

	if apiErr.Internal == nil {
		return "入力値の形式を確認してください。", nil
	}

	validationErrors, ok := errors.AsType[apierror.ValidationErrors](apiErr.Internal)
	if !ok {
		return "入力値の形式を確認してください。", nil
	}

	return "入力値の形式に誤りがあります。", validationErrors.Details()
}

// httpStatusToErrorCode はHTTPステータスコードからエラーコードを生成します
// echo.HTTPErrorなど、APIError以外のエラーに対するフォールバック用
func httpStatusToErrorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return apierror.CodeBadRequest
	case http.StatusUnauthorized:
		return apierror.CodeUnauthorized
	case http.StatusForbidden:
		return apierror.CodeForbidden
	case http.StatusNotFound:
		return apierror.CodeNotFound
	case http.StatusMethodNotAllowed:
		return apierror.CodeMethodNotAllowed
	case http.StatusConflict:
		return apierror.CodeConflict
	case http.StatusRequestEntityTooLarge:
		return apierror.CodePayloadTooLarge
	case http.StatusUnsupportedMediaType:
		return apierror.CodeUnsupportedMedia
	case http.StatusUnprocessableEntity:
		return apierror.CodeValidationFailed
	case http.StatusTooManyRequests:
		return apierror.CodeTooManyRequests
	case http.StatusServiceUnavailable:
		return apierror.CodeServiceUnavailable
	default:
		if status >= 500 {
			return apierror.CodeInternalError
		}
		return apierror.CodeBadRequest
	}
}

// logError はエラーをログに出力します（詳細情報を含む）
func logError(status int, code string, err error, c *echo.Context) {
	if code == apierror.CodeMaintenanceMode {
		return
	}

	errorMessage := SanitizeLogValue(err.Error())
	logger := slog.With("method", c.Request().Method, "path", c.Request().URL.Path, "remote_addr", c.RealIP()).With(UserLogAttrs(c)...)
	ctx := c.Request().Context()

	if status >= 500 {
		logger.ErrorContext(ctx, "HTTP error occurred",
			"status", status,
			"code", code,
			"error", errorMessage,
		)
	} else if status >= 400 {
		logger.WarnContext(ctx, "HTTP client error",
			"status", status,
			"code", code,
			"error", errorMessage,
		)
	}
}

func setMaintenanceResponseHeaders(c *echo.Context) {
	c.Response().Header().Set(echo.HeaderRetryAfter, strconv.Itoa(info.MaintenanceRetryAfterSeconds))
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
}

var logValueReplacer = strings.NewReplacer("\n", " ", "\r", " ")

// SanitizeLogValue はログ値が複数行に分かれないようにします。
func SanitizeLogValue(value string) string {
	return logValueReplacer.Replace(value)
}
