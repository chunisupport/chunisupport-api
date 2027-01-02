package app

import (
	"net/http"

	"github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/domain/featureflag"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
	echoMiddleware "github.com/labstack/echo/v5/middleware"
)

// internalRouteMiddlewares は内部APIの各グループで共有するルート単位のミドルウェアです。
// レート制限は状態を持つため、同じ制限枠を共有するルートには同じインスタンスを渡します。
type internalRouteMiddlewares struct {
	firebaseAuthStrict                echo.MiddlewareFunc
	firebaseAuthReadOptimized         echo.MiddlewareFunc
	optionalFirebaseAuthReadOptimized echo.MiddlewareFunc
	anonymousRateLimit                echo.MiddlewareFunc
	authenticatedReadRateLimit        echo.MiddlewareFunc
	heavyReadConcurrencyLimit         echo.MiddlewareFunc
	chunirecDateRateLimit             echo.MiddlewareFunc
	chunirecDateConcurrencyLimit      echo.MiddlewareFunc
	requireEditor                     echo.MiddlewareFunc
	requireAdmin                      echo.MiddlewareFunc
}

// registerInternalRoutes はフロントエンド向け内部APIのルートを登録します。
func registerInternalRoutes(
	e *echo.Echo,
	handlers *Handlers,
	firebaseAuthenticatorStrict middleware.FirebaseAuthenticator,
	firebaseAuthenticatorReadOptimized middleware.FirebaseAuthenticator,
	maintenanceStateProvider usecase.MaintenanceStateProvider,
	heavyReadConcurrencyLimit echo.MiddlewareFunc,
	cfg config.Config,
) {
	internal := e.Group("/internal")
	// 一時保存APIの拡張CORSは、メンテナンス503にも適用できるようゲートより先に評価します。
	internal.Use(echoMiddleware.CORSWithConfig(newTemporaryPlayerDataCORSConfig(cfg)))
	internal.Use(rejectUnmatchedRoute)
	internal.Use(middleware.FirebaseMaintenanceMiddleware(maintenanceStateProvider, firebaseAuthenticatorStrict))

	mw := internalRouteMiddlewares{
		firebaseAuthStrict: middleware.FirebaseIDTokenMiddleware(firebaseAuthenticatorStrict),
		// 読み取り専用GETは失効確認（Firebaseへの問い合わせ）を省き、応答遅延とクライアント切断を減らします。
		firebaseAuthReadOptimized:         middleware.FirebaseIDTokenMiddleware(firebaseAuthenticatorReadOptimized),
		optionalFirebaseAuthReadOptimized: middleware.OptionalFirebaseIDTokenMiddleware(firebaseAuthenticatorReadOptimized),
		anonymousRateLimit: middleware.AnonymousIPRateLimitMiddleware(middleware.RateLimitConfig{
			Requests: info.InternalPublicRateLimitRequests,
			Window:   info.InternalPublicRateLimitWindow,
		}),
		// 認証済みユーザーの参照系は全グループで1つの枠を共有し、エンドポイントを変えた回避を防ぎます。
		authenticatedReadRateLimit: middleware.AuthenticatedUserRateLimitMiddleware(middleware.RateLimitConfig{
			Requests: info.InternalAuthenticatedReadRateLimitRequests,
			Window:   info.InternalAuthenticatedReadRateLimitWindow,
		}),
		heavyReadConcurrencyLimit: heavyReadConcurrencyLimit,
		chunirecDateRateLimit: middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
			Requests: info.ChunirecDateRateLimitRequests,
			Window:   info.ChunirecDateRateLimitWindow,
		}),
		chunirecDateConcurrencyLimit: middleware.ConcurrencyLimitMiddleware(info.ChunirecDateConcurrencyPerClient, info.ChunirecDateConcurrencyGlobal),
		requireEditor:                middleware.RequireRole(info.AccountTypeEditor),
		requireAdmin:                 middleware.RequireRole(info.AccountTypeAdmin),
	}

	internal.OPTIONS("/system/status", func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	})
	internal.GET("/system/status", handlers.SystemMaintenance.Status)
	// 表示はフロントでログイン時に限るため、認証済み参照系として共有の制限枠を適用します。
	internal.GET("/app-announcements", handlers.AppAnnouncement.List, mw.firebaseAuthReadOptimized, mw.authenticatedReadRateLimit)

	registerInternalAuthRoutes(internal, handlers, mw)
	registerInternalMeRoutes(internal, handlers, mw, cfg)
	registerInternalFriendRoutes(internal, handlers, mw)
	registerInternalTemporaryPlayerDataRoutes(internal, handlers, mw)
	registerInternalUserRoutes(internal, handlers, mw, cfg)
	registerInternalAdminRoutes(internal, handlers, mw)
	registerInternalSongRoutes(internal, handlers, mw)
	registerInternalCourseRoutes(internal, handlers, mw)
	registerInternalMasterRoutes(internal, handlers, mw)
}

// registerInternalAuthRoutes はログイン・新規登録・APIトークン管理のルートを登録します。
func registerInternalAuthRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	authGroup := internal.Group("/auth")
	authGroup.POST("/login", handlers.Login.Login, middleware.IPRateLimitMiddleware(middleware.RateLimitConfig{
		Requests: info.LoginRateLimitRequests,
		Window:   info.LoginRateLimitWindow,
	}))
	authGroup.POST("/signup", handlers.Signup.Signup, middleware.IPRateLimitMiddleware(middleware.RateLimitConfig{
		Requests: info.RegisterRateLimitRequests,
		Window:   info.RegisterRateLimitWindow,
	}))
	authGroup.GET("/api-tokens", handlers.APIToken.List, mw.firebaseAuthStrict)
	authGroup.POST("/api-tokens", handlers.APIToken.Generate, mw.firebaseAuthStrict)
	authGroup.PATCH("/api-tokens/:id", handlers.APIToken.Rename, mw.firebaseAuthStrict)
	authGroup.DELETE("/api-tokens/:id", handlers.APIToken.Delete, mw.firebaseAuthStrict)
}

// registerInternalMeRoutes はログインユーザー自身のリソースのルートを登録します。
// 同じパスプレフィックスで読み取りと書き込みの認証方式が異なるため、Group を分けて登録します。
func registerInternalMeRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares, cfg config.Config) {
	meReadGroup := internal.Group("/me")
	meReadGroup.Use(mw.firebaseAuthReadOptimized, mw.authenticatedReadRateLimit)
	meReadGroup.GET("", handlers.Profile.Me)
	meReadGroup.GET("/rating-rank/neighbors", handlers.User.GetMyRatingNeighbors, mw.heavyReadConcurrencyLimit)
	meReadGroup.GET("/overpower-rank/neighbors", handlers.User.GetMyOverpowerNeighbors, mw.heavyReadConcurrencyLimit)
	meReadGroup.GET("/player-data/latest-update", handlers.Me.GetLatestPlayerUpdate)
	meReadGroup.GET("/player-data/updates", handlers.Me.GetRecentPlayerUpdates)
	meReadGroup.GET("/goals", handlers.Goal.List)
	meReadGroup.GET("/goal-groups", handlers.GoalGroup.List)
	meReadGroup.GET("/record-filters", handlers.RecordFilter.List)
	meReadGroup.GET("/x-account", handlers.XAccount.Get)

	meGroup := internal.Group("/me")
	meGroup.Use(mw.firebaseAuthStrict)
	meGroup.POST("/chunirec-date-correction/preview", handlers.ChunirecDate.Preview, mw.chunirecDateRateLimit, mw.chunirecDateConcurrencyLimit)
	meGroup.POST("/chunirec-date-correction/apply", handlers.ChunirecDate.Apply, mw.chunirecDateRateLimit, mw.chunirecDateConcurrencyLimit)
	meGroup.PUT("/privacy", handlers.Profile.UpdatePrivacy)
	meGroup.PUT("/username", handlers.Profile.UpdateUsername)
	// 無効時は未登録パスと同じ404にするため、ルート自体を登録しません。
	if cfg.FeatureFlags.Enabled(featureflag.ProfileComment) {
		// 保存のたびに有料の外部 API で内容を判定するため、連打で利用枠を使い切られないよう絞ります。
		meGroup.PUT("/comment", handlers.UserProfileComment.Update, middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
			Requests: info.ProfileCommentUpdateRateLimitRequests,
			Window:   info.ProfileCommentUpdateRateLimitWindow,
		}))
	}
	meGroup.PUT("/firebase-account", handlers.Profile.ChangeFirebaseAccount)
	meGroup.DELETE("", handlers.Profile.DeleteAccount)
	meGroup.DELETE("/player-data", handlers.Me.DeletePlayerData)
	meGroup.POST("/goals", handlers.Goal.Create)
	meGroup.PUT("/goals/order", handlers.Goal.Reorder)
	meGroup.PUT("/goals/:id", handlers.Goal.Update)
	meGroup.DELETE("/goals/:id", handlers.Goal.Delete)
	meGroup.POST("/goal-groups", handlers.GoalGroup.Create)
	meGroup.PUT("/goal-groups/order", handlers.GoalGroup.Reorder)
	meGroup.PUT("/goal-groups/:id", handlers.GoalGroup.Update)
	meGroup.DELETE("/goal-groups/:id", handlers.GoalGroup.Delete)
	meGroup.POST("/record-filters", handlers.RecordFilter.Create)
	meGroup.PUT("/record-filters/:id", handlers.RecordFilter.Update)
	meGroup.DELETE("/record-filters/:id", handlers.RecordFilter.Delete)
	meGroup.PUT("/x-account", handlers.XAccount.Sync, middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
		Requests: info.XAccountSyncRateLimitRequests,
		Window:   info.XAccountSyncRateLimitWindow,
	}))
	meGroup.POST("/locked-songs", handlers.PlayerLockedSong.Lock)
	meGroup.POST("/locked-songs/batch", handlers.PlayerLockedSong.Batch)
	meGroup.DELETE("/locked-songs/:id", handlers.PlayerLockedSong.Unlock)
	meGroup.POST("/favorite-songs", handlers.PlayerFavoriteSong.Add)
	meGroup.DELETE("/favorite-songs/:id", handlers.PlayerFavoriteSong.Remove)
}

// registerInternalFriendRoutes はフレンド関係とフレンド間比較のルートを登録します。
func registerInternalFriendRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	friendshipReadGroup := internal.Group("/friends")
	friendshipReadGroup.Use(mw.firebaseAuthReadOptimized, mw.authenticatedReadRateLimit)
	friendshipReadGroup.GET("", handlers.Friendship.ListFriends)
	friendshipReadGroup.GET("/requests/received", handlers.Friendship.ListReceivedRequests)
	friendshipReadGroup.GET("/requests/sent", handlers.Friendship.ListSentRequests)
	friendshipReadGroup.GET("/slots", handlers.Friendship.GetSlots)

	// 申請と取り消しを交互に使った確認も抑えられるよう、フレンド関係を変える操作は1つの制限枠を共有します。
	friendshipGroup := internal.Group("/friends")
	friendshipGroup.Use(mw.firebaseAuthStrict, middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
		Requests: info.FriendshipOperationRateLimitRequests,
		Window:   info.FriendshipOperationRateLimitWindow,
	}))
	friendshipGroup.POST("/requests", handlers.Friendship.SendRequest)
	friendshipGroup.POST("/requests/:username/accept", handlers.Friendship.AcceptRequest)
	friendshipGroup.POST("/requests/:username/reject", handlers.Friendship.RejectRequest)
	friendshipGroup.DELETE("/requests/:username", handlers.Friendship.CancelRequest)
	friendshipGroup.DELETE("/:username", handlers.Friendship.Remove)

	friendRankingGroup := internal.Group("/friend-rankings")
	friendRankingGroup.Use(mw.firebaseAuthReadOptimized, mw.authenticatedReadRateLimit, mw.heavyReadConcurrencyLimit)
	friendRankingGroup.GET("/songs/:id/charts/:difficulty", handlers.FriendChartRanking.GetStandard)
	friendRankingGroup.GET("/worldsend-songs/:id", handlers.FriendChartRanking.GetWorldsend)
	friendRankingGroup.GET("/courses/:id", handlers.CourseRanking.GetFriends)

	friendComparisonGroup := internal.Group("/friend-comparisons")
	friendComparisonGroup.Use(mw.firebaseAuthReadOptimized, mw.authenticatedReadRateLimit, mw.heavyReadConcurrencyLimit)
	friendComparisonGroup.GET("/:username/charts/:difficulty", handlers.FriendScoreComparison.Get)
	friendComparisonGroup.GET("/:username/worldsend", handlers.FriendScoreComparison.GetWorldsend)
}

// registerInternalTemporaryPlayerDataRoutes は外部サイトからのプレイデータ一時保存と確定のルートを登録します。
func registerInternalTemporaryPlayerDataRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	temporaryPlayerDataGroup := internal.Group("/player-data")
	temporaryPlayerDataGroup.OPTIONS("/missing-notes-charts", func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	})
	temporaryPlayerDataGroup.GET("/missing-notes-charts", handlers.MissingNotesChart.List, mw.anonymousRateLimit)
	temporaryPlayerDataGroup.OPTIONS("/temp", func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	})
	temporaryPlayerDataGroup.POST("/temp", handlers.TemporaryPlayerData.CreateTemporaryData, middleware.IPRateLimitMiddleware(middleware.RateLimitConfig{
		Requests: info.TempDataRateLimitPerMin,
		Window:   info.TempDataRateLimitWindow,
	}))
	// 本人確認を求めただけの応答は登録の回数に数えず、確認後すぐに確定できるようにする。
	// その代わり、確認要求も含めた試行回数を別の上限で抑える。
	temporaryPlayerDataGroup.POST("/commit", handlers.TemporaryPlayerData.CommitTemporaryData, mw.firebaseAuthStrict,
		middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
			Requests: info.TempDataCommitAttemptRateLimitRequests,
			Window:   info.TempDataCommitAttemptRateLimitWindow,
		}),
		middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
			Requests:         info.RegisterDataRateLimitRequests,
			Window:           info.RegisterDataRateLimitWindow,
			RefundWhenMarked: true,
		}),
	)
}

// registerInternalUserRoutes はユーザー公開情報と管理者向けユーザー管理のルートを登録します。
func registerInternalUserRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares, cfg config.Config) {
	publicUsersGroup := internal.Group("/users")
	publicUsersGroup.Use(mw.optionalFirebaseAuthReadOptimized, mw.anonymousRateLimit, mw.authenticatedReadRateLimit)
	publicUsersGroup.GET("/:username/updated-at", handlers.User.GetUserUpdatedAt)
	publicUsersGroup.GET("/:username/profile/rating-rank", handlers.User.GetUserRatingRank)
	publicUsersGroup.GET("/:username/profile", handlers.User.GetUserProfile)
	if cfg.FeatureFlags.Enabled(featureflag.ProfileComment) {
		publicUsersGroup.GET("/:username/comment", handlers.UserProfileComment.Get)
	}
	publicUsersGroup.GET("/:username/rating", handlers.User.GetUserRating)
	publicUsersGroup.GET("/:username/rating-op-history", handlers.InternalMetricHistory.Get)
	publicUsersGroup.GET("/:username/record/songs/:id", handlers.User.GetUserSongRecord)
	publicUsersGroup.GET("/:username/record/songs/:id/:difficulty/history", handlers.InternalScoreHistory.GetStandard)
	publicUsersGroup.GET("/:username/record/worldsend-songs/:id", handlers.User.GetUserWorldsendSongRecord)
	publicUsersGroup.GET("/:username/record/courses", handlers.Course.GetUserRecords)
	publicUsersGroup.GET("/:username/record/courses/:id", handlers.Course.GetUserRecord)
	publicUsersGroup.GET("/:username/record/courses/:id/history", handlers.InternalScoreHistory.GetCourse)
	publicUsersGroup.GET("/:username/record/worldsend-songs/:id/history", handlers.InternalScoreHistory.GetWorldsend)
	publicUsersGroup.GET("/:username/record", handlers.User.GetUserRecord, mw.heavyReadConcurrencyLimit)
	publicUsersGroup.GET("/:username/locked-songs", handlers.PlayerLockedSong.List)
	publicUsersGroup.GET("/:username/favorite-songs", handlers.PlayerFavoriteSong.List)
	publicUsersGroup.GET("/:username", handlers.User.GetUserProfileWithRecords, mw.heavyReadConcurrencyLimit)

	usersGroup := internal.Group("/users")
	usersGroup.Use(mw.firebaseAuthStrict)
	usersGroup.GET("/:username/record/play-history", handlers.PlayerPlayHistory.Get, mw.authenticatedReadRateLimit)
	usersGroup.GET("/", handlers.AdminUser.GetAllUsers, mw.requireAdmin)
	usersGroup.DELETE("/:username", handlers.User.DeleteUser, mw.requireAdmin)
	usersGroup.PATCH("/:username/permission", handlers.UserPermission.UpdatePermission, mw.requireAdmin)
	usersGroup.PATCH("/:username/suspicious", handlers.UserSuspicious.UpdateSuspicious, mw.requireAdmin)
}

// registerInternalAdminRoutes は管理者専用のルートを登録します。
func registerInternalAdminRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	adminGroup := internal.Group("/admin")
	adminGroup.Use(mw.firebaseAuthStrict, mw.requireAdmin)
	adminGroup.GET("/build-info", handleVersion)
	adminGroup.GET("/user-stats", handlers.AdminUserStatistics.Get)
	adminGroup.GET("/chart-rankings/songs/:id/charts/:difficulty", handlers.AdminChartRanking.GetStandard)
	adminGroup.GET("/chart-rankings/worldsend-songs/:id", handlers.AdminChartRanking.GetWorldsend)
	adminGroup.GET("/course-rankings/:id", handlers.CourseRanking.GetAdmin)
	adminGroup.GET("/rating-rankings", handlers.User.GetAdminRatingRanking)
	adminGroup.GET("/overpower-rankings", handlers.User.GetAdminOverpowerRanking)
	adminGroup.PUT("/maintenance", handlers.SystemMaintenance.Update)
	adminGroup.DELETE("/maintenance/schedule", handlers.SystemMaintenance.CancelSchedule)
	adminGroup.GET("/chart-constant-research", handlers.ChartConstantResearchSetting.Get)
	adminGroup.PUT("/chart-constant-research", handlers.ChartConstantResearchSetting.Update)
	adminGroup.GET("/app-announcements", handlers.AdminAppAnnouncement.List)
	adminGroup.POST("/app-announcements", handlers.AdminAppAnnouncement.Create)
	adminGroup.PUT("/app-announcements/:id", handlers.AdminAppAnnouncement.Update)
	adminGroup.DELETE("/app-announcements/:id", handlers.AdminAppAnnouncement.Delete)
	adminGroup.GET("/versions", handlers.Version.List)
	adminGroup.POST("/versions", handlers.Version.Create)
	adminGroup.PUT("/versions/:id", handlers.Version.Rename)
	adminGroup.DELETE("/versions/:id", handlers.Version.Delete)
	adminGroup.GET("/song-batch/jobs", handlers.SongBatch.List)
	adminGroup.POST("/song-batch/jobs", handlers.SongBatch.Start)
	adminGroup.GET("/song-batch/jobs/:id", handlers.SongBatch.Get)
	adminGroup.GET("/song-batch/schedule", handlers.SongBatchScheduleSetting.Get)
	adminGroup.PUT("/song-batch/schedule", handlers.SongBatchScheduleSetting.Update)
	adminGroup.GET("/song-batch/datasources", handlers.SongBatchDatasource.List)
	adminGroup.PUT("/song-batch/datasources/:type", handlers.SongBatchDatasource.Update)
	adminGroup.GET("/chart-stats-batch/jobs", handlers.ChartStatsBatch.List)
	adminGroup.POST("/chart-stats-batch/jobs", handlers.ChartStatsBatch.Start)
	adminGroup.GET("/chart-stats-batch/jobs/:id", handlers.ChartStatsBatch.Get)
	adminGroup.GET("/player-data-batch/jobs", handlers.PlayerDataBatch.List)
	adminGroup.POST("/player-data-batch/jobs", handlers.PlayerDataBatch.Start)
	adminGroup.GET("/player-data-batch/jobs/:id", handlers.PlayerDataBatch.Get)

	honorsGroup := internal.Group("/honors")
	honorsGroup.Use(mw.firebaseAuthStrict, mw.requireAdmin)
	honorsGroup.GET("", handlers.Honor.ListHonors)
	honorsGroup.GET("/:id", handlers.Honor.GetHonor)
	honorsGroup.POST("", handlers.Honor.CreateHonor)
	honorsGroup.PUT("/:id", handlers.Honor.UpdateHonor)
	honorsGroup.DELETE("/:id", handlers.Honor.DeleteHonor)
}

// registerInternalSongRoutes は楽曲・WORLD'S END楽曲・ベスト枠統計のルートを登録します。
func registerInternalSongRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	publicSongsGroup := internal.Group("/songs")
	publicSongsGroup.Use(mw.optionalFirebaseAuthReadOptimized, mw.anonymousRateLimit, mw.authenticatedReadRateLimit)
	publicSongsGroup.GET("/updated-at", handlers.Song.GetSongsUpdatedAt)
	publicSongsGroup.GET("", handlers.Song.GetSongs)
	publicSongsGroup.GET("/:id", handlers.Song.GetSong)
	publicSongsGroup.GET("/:id/stats/:difficulty", handlers.Song.GetChartStatsByDifficulty)
	publicSongsGroup.GET("/:id/best-slot-stats/:difficulty", handlers.BestSlotStats.GetChartStats)

	bestSlotRankingGroup := internal.Group("/best-slot-rankings")
	bestSlotRankingGroup.Use(mw.optionalFirebaseAuthReadOptimized, mw.anonymousRateLimit, mw.authenticatedReadRateLimit)
	bestSlotRankingGroup.GET("", handlers.BestSlotStats.GetRanking, mw.heavyReadConcurrencyLimit)

	publicWorldsendGroup := internal.Group("/worldsend-songs")
	publicWorldsendGroup.Use(mw.optionalFirebaseAuthReadOptimized, mw.anonymousRateLimit, mw.authenticatedReadRateLimit)
	publicWorldsendGroup.GET("", handlers.Worldsend.GetWorldsendSongs)
	publicWorldsendGroup.GET("/:id", handlers.Worldsend.GetWorldsendSong)

	// 通常楽曲と WORLD'S END の報告で上限を共有するため、制限は1つだけ生成します。
	songReportRateLimit := middleware.UserRateLimitMiddleware(middleware.RateLimitConfig{
		Requests: info.SongReportRateLimitRequests,
		Window:   info.SongReportRateLimitWindow,
	})

	songsGroup := internal.Group("/songs")
	songsGroup.Use(mw.firebaseAuthStrict)
	songsGroup.POST("/:id/reports", handlers.SongReport.ReportSong, songReportRateLimit)
	songsGroup.POST("", handlers.Song.CreateSong, mw.requireAdmin)
	songsGroup.PUT("", handlers.Song.UpdateSongs, mw.requireEditor)
	songsGroup.DELETE("/:id", handlers.Song.DeleteSong, mw.requireAdmin)
	songsGroup.DELETE("/:id/charts/ULTIMA", handlers.Song.DeleteUltimaChart, mw.requireAdmin)
	songsGroup.POST("/:id/restore", handlers.Song.RestoreSong, mw.requireEditor)

	worldsendGroup := internal.Group("/worldsend-songs")
	worldsendGroup.Use(mw.firebaseAuthStrict)
	worldsendGroup.POST("/:id/reports", handlers.SongReport.ReportWorldsendSong, songReportRateLimit)
	worldsendGroup.POST("", handlers.Worldsend.CreateWorldsendSong, mw.requireAdmin)
	worldsendGroup.PUT("", handlers.Worldsend.UpdateWorldsendSongs, mw.requireEditor)
	worldsendGroup.DELETE("/:id", handlers.Worldsend.DeleteWorldsendSong, mw.requireAdmin)
	worldsendGroup.POST("/:id/restore", handlers.Worldsend.RestoreWorldsendSong, mw.requireEditor)

	editorSongsGroup := internal.Group("/editor/songs")
	editorSongsGroup.Use(mw.firebaseAuthStrict, mw.requireEditor)
	editorSongsGroup.GET("", handlers.Song.GetEditorSongs)
	editorSongsGroup.GET("/:id", handlers.Song.GetEditorSong)

	editorWorldsendGroup := internal.Group("/editor/worldsend-songs")
	editorWorldsendGroup.Use(mw.firebaseAuthStrict, mw.requireEditor)
	editorWorldsendGroup.GET("", handlers.Worldsend.GetEditorWorldsendSongs)
	editorWorldsendGroup.GET("/:id", handlers.Worldsend.GetEditorWorldsendSong)

	editorSongReportsGroup := internal.Group("/editor/song-reports")
	editorSongReportsGroup.Use(mw.firebaseAuthStrict, mw.requireEditor)
	editorSongReportsGroup.GET("", handlers.SongReport.List)
	editorSongReportsGroup.POST("/:id/accept", handlers.SongReport.Accept)
	editorSongReportsGroup.DELETE("/:id", handlers.SongReport.Reject)
}

// registerInternalCourseRoutes はコースのルートを登録します。
func registerInternalCourseRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	publicCoursesGroup := internal.Group("/courses")
	publicCoursesGroup.Use(mw.optionalFirebaseAuthReadOptimized, mw.anonymousRateLimit, mw.authenticatedReadRateLimit)
	publicCoursesGroup.GET("/updated-at", handlers.Course.GetCoursesUpdatedAt)
	publicCoursesGroup.GET("", handlers.Course.List)
	publicCoursesGroup.GET("/:id", handlers.Course.Get)
	publicCoursesGroup.GET("/:id/stats", handlers.CourseStats.Get)

	coursesGroup := internal.Group("/courses")
	coursesGroup.Use(mw.firebaseAuthStrict)
	coursesGroup.POST("", handlers.Course.Create, mw.requireAdmin)
	coursesGroup.PUT("/:id", handlers.Course.Update, mw.requireEditor)
	coursesGroup.PUT("/:id/tracks", handlers.Course.ReplaceTracks, mw.requireEditor)
	coursesGroup.DELETE("/:id", handlers.Course.Delete, mw.requireAdmin)
	coursesGroup.POST("/:id/restore", handlers.Course.Restore, mw.requireEditor)

	editorCoursesGroup := internal.Group("/editor/courses")
	editorCoursesGroup.Use(mw.firebaseAuthStrict, mw.requireEditor)
	editorCoursesGroup.GET("", handlers.Course.ListEditor)
	editorCoursesGroup.GET("/:id", handlers.Course.GetEditor)
}

// registerInternalMasterRoutes はマスタデータのルートを登録します。
func registerInternalMasterRoutes(internal *echo.Group, handlers *Handlers, mw internalRouteMiddlewares) {
	masterGroup := internal.Group("/master")
	masterGroup.GET("", handlers.MasterData.GetMasterData)
	masterGroup.GET("/permissions", handlers.MasterData.GetPermissions, mw.firebaseAuthStrict, mw.requireAdmin)
	masterGroup.GET("/name-folders", handlers.MasterData.GetNameFolders)
	masterGroup.GET("/genres", handlers.MasterData.GetGenres)
	masterGroup.GET("/versions", handlers.MasterData.GetVersions)
	masterGroup.GET("/honor-types", handlers.MasterData.GetHonorTypes)
}
