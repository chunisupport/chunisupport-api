package chunirec

import (
	"github.com/chunisupport/chunisupport-api/internal/app/handler/compat"
	"github.com/labstack/echo/v5"
)

func ChunirecErrorHandlerMiddleware() echo.MiddlewareFunc {
	return compat.ErrorHandlerMiddleware("Chunirec")
}
