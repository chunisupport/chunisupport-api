package compat

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/labstack/echo/v5"
)

func ErrorHandlerMiddleware(apiName string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if err := next(c); err != nil {
				handleError(err, c, apiName)
			}
			return nil
		}
	}
}

func handleError(err error, c *echo.Context, apiName string) {
	var httpStatus int
	var additionalMessage string

	if response, _ := echo.UnwrapResponse(c.Response()); response != nil && response.Committed {
		return
	}

	// クライアント切断はサーバー障害ではないため、互換形式のエラー応答は返さずに記録だけ残します。
	if errors.Is(err, context.Canceled) {
		slog.InfoContext(c.Request().Context(), apiName+" HTTP request canceled by client",
			"method", c.Request().Method,
			"path", c.Request().URL.Path,
			"remote_addr", c.RealIP(),
			"status", info.StatusClientClosedRequest,
			"error", middleware.SanitizeLogValue(err.Error()),
		)
		if err := c.NoContent(info.StatusClientClosedRequest); err != nil {
			slog.DebugContext(c.Request().Context(), "Failed to send "+apiName+" client closed response", "error", err)
		}
		return
	}

	// エラーの種類に応じてHTTPステータスコードを決定
	var statusCoder echo.HTTPStatusCoder
	if apiErr, ok := errors.AsType[*apierror.APIError](err); ok {
		httpStatus = apiErr.HTTPStatus
		additionalMessage = ""
	} else if errors.As(err, &statusCoder) {
		// Echo v5のルート不一致（ErrNotFound等）は*echo.HTTPErrorではないため、ステータスを持つエラー全般で判定します。
		httpStatus = statusCoder.StatusCode()
		additionalMessage = ""
	} else {
		httpStatus = http.StatusServiceUnavailable
		additionalMessage = ""
	}

	logError(httpStatus, err, c, apiName)

	// 互換元に 401 はなく、トークンの未指定・無効も含めて認証の失敗は 403 で返します。
	if httpStatus == http.StatusUnauthorized {
		httpStatus = http.StatusForbidden
	}

	// 互換APIのクライアントはこの6種類のステータスを前提にしています。
	message, supported := errorMessages[httpStatus]
	if !supported {
		httpStatus = http.StatusServiceUnavailable
		message = errorMessages[httpStatus]
	}
	response := ErrorResponse{Error: ErrorDetail{Code: httpStatus, Message: message, AdditionalMessage: additionalMessage}}
	if err := c.JSON(httpStatus, response); err != nil {
		slog.ErrorContext(c.Request().Context(), "Failed to send "+apiName+" error response", "error", err)
	}
}

func logError(status int, err error, c *echo.Context, apiName string) {
	if apiErr, ok := errors.AsType[*apierror.APIError](err); ok && apiErr.Code == apierror.CodeMaintenanceMode {
		return
	}

	errorMessage := middleware.SanitizeLogValue(err.Error())
	logger := slog.With("method", c.Request().Method, "path", c.Request().URL.Path, "remote_addr", c.RealIP()).With(middleware.UserLogAttrs(c)...)
	ctx := c.Request().Context()

	if status >= 500 {
		logger.ErrorContext(ctx, apiName+" HTTP error",
			"status", status,
			"error", errorMessage,
		)
		return
	}

	logger.WarnContext(ctx, apiName+" HTTP client error",
		"status", status,
		"error", errorMessage,
	)
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code              int    `json:"code"`
	Message           string `json:"message"`
	AdditionalMessage string `json:"additional_message"`
}

var errorMessages = map[int]string{
	http.StatusBadRequest:         "bad request.",
	http.StatusForbidden:          "invalid token.",
	http.StatusNotFound:           "not found.",
	http.StatusMethodNotAllowed:   "the requested method is not allowed.",
	http.StatusTooManyRequests:    "too many requests.",
	http.StatusServiceUnavailable: "service unavailable.",
}
