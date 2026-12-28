package api_internal

import (
	"github.com/chunisupport/chunisupport-api/internal/app/handler"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// CourseStatsHandler はAPI種別に依存しない共通コース統計Handlerの別名です。
type CourseStatsHandler = handler.CourseStatsHandler

// NewCourseStatsHandler は共通コース統計Handlerを生成します。
func NewCourseStatsHandler(courseStatsUsecase usecase.CourseStatsUsecase, masterProvider repository.ChartStatsMasterProvider) *CourseStatsHandler {
	return handler.NewCourseStatsHandler(courseStatsUsecase, masterProvider)
}
