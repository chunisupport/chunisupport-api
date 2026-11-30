package reiwa

import (
	"github.com/chunisupport/chunisupport-api/internal/app/handler/compat"
	"github.com/labstack/echo/v5"
)

func ReiwaErrorHandlerMiddleware() echo.MiddlewareFunc {
	return compat.ErrorHandlerMiddleware("Reiwa")
}
