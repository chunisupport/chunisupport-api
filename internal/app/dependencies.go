package app

import (
	"context"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/api_v1"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/compat/chunirec"
	"github.com/chunisupport/chunisupport-api/internal/app/handler/compat/reiwa"
	"github.com/chunisupport/chunisupport-api/internal/app/middleware"
	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/domain/featureflag"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/infra/chartconstantresearch"
	"github.com/chunisupport/chunisupport-api/internal/infra/chunirecimport"
	"github.com/chunisupport/chunisupport-api/internal/infra/datatransfer"
	infradb "github.com/chunisupport/chunisupport-api/internal/infra/db"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/infra/openaimoderation"
	infra "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	infrasongbatch "github.com/chunisupport/chunisupport-api/internal/infra/songbatch"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/infra/turnstile"
	"github.com/chunisupport/chunisupport-api/internal/infra/xapi"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/jmoiron/sqlx"
)

// Handlers はすべてのハンドラーを保持するコンテナです
type Handlers struct {
	Login                        *api_internal.LoginHandler
	Signup                       *api_internal.SignupHandler
	Profile                      *api_internal.ProfileHandler
	User                         *api_internal.UserHandler
	AdminUser                    *api_internal.AdminUserHandler
	UserPermission               *api_internal.UserPermissionHandler
	UserSuspicious               *api_internal.UserSuspiciousHandler
	AdminUserStatistics          *api_internal.AdminUserStatisticsHandler
	AdminChartRanking            *api_internal.AdminChartRankingHandler
	CourseRanking                *api_internal.CourseRankingHandler
	Song                         *api_internal.SongHandler
	Honor                        *api_internal.HonorHandler
	Version                      *api_internal.VersionHandler
	Worldsend                    *api_internal.WorldsendHandler
	APIToken                     *api_internal.APITokenHandler
	Me                           *api_internal.MeHandler
	DataTransfer                 *api_internal.DataTransferHandler
	ChunirecDate                 *api_internal.ChunirecDateHandler
	MasterData                   *api_internal.MasterDataHandler
	Goal                         *api_internal.GoalHandler
	GoalGroup                    *api_internal.GoalGroupHandler
	RecordFilter                 *api_internal.RecordFilterHandler
	XAccount                     *api_internal.XAccountHandler
	UserProfileComment           *api_internal.UserProfileCommentHandler
	TemporaryPlayerData          *api_internal.TemporaryPlayerDataHandler
	MissingNotesChart            *api_internal.MissingNotesChartHandler
	PlayerLockedSong             *api_internal.PlayerLockedSongHandler
	PlayerFavoriteSong           *api_internal.PlayerFavoriteSongHandler
	Friendship                   *api_internal.FriendshipHandler
	FriendChartRanking           *api_internal.FriendChartRankingHandler
	FriendScoreComparison        *api_internal.FriendScoreComparisonHandler
	BestSlotStats                *api_internal.BestSlotStatsHandler
	InternalScoreHistory         *api_internal.ScoreHistoryHandler
	PlayerPlayHistory            *api_internal.PlayerPlayHistoryHandler
	InternalMetricHistory        *api_internal.PlayerMetricHistoryHandler
	Course                       *api_internal.CourseHandler
	CourseStats                  *api_internal.CourseStatsHandler
	SystemMaintenance            *api_internal.SystemMaintenanceHandler
	ChartConstantResearchSetting *api_internal.ChartConstantResearchSettingHandler
	AppAnnouncement              *api_internal.AppAnnouncementHandler
	AdminAppAnnouncement         *api_internal.AdminAppAnnouncementHandler
	SongBatch                    *api_internal.SongBatchHandler
	SongBatchScheduleSetting     *api_internal.SongBatchScheduleSettingHandler
	SongBatchDatasource          *api_internal.SongBatchDatasourceHandler
	ChartStatsBatch              *api_internal.BatchJobHandler
	PlayerDataBatch              *api_internal.BatchJobHandler
	// 外部API v1 用ハンドラ
	V1Song        *api_v1.V1SongHandler
	V1Worldsend   *api_v1.V1WorldsendHandler
	V1User        *api_v1.V1UserHandler
	V1Version     *api_v1.V1VersionHandler
	ScoreHistory  *api_v1.ScoreHistoryHandler
	MetricHistory *api_v1.PlayerMetricHistoryHandler
	V1Course      *api_v1.V1CourseHandler
	V1CourseStats *api_v1.CourseStatsHandler
	// chunirec互換APIハンドラ
	Chunirec *chunirec.ChunirecHandler
	// reiwa互換APIハンドラ
	Reiwa *reiwa.ReiwaHandler
}

// routerDependencies は composition root で構築した依存のうち、ルート登録とサーバー停止処理が必要とするものです。
// 共有依存（認証・メンテナンス状態・楽曲カタログなど）はここで一度だけ生成し、各所へ同じインスタンスを渡します。
type routerDependencies struct {
	handlers *Handlers
	// strict は失効確認を行う認証、readOptimized は読み取り専用GET向けに失効確認を省く認証です。
	firebaseAuthenticatorStrict        middleware.FirebaseAuthenticator
	firebaseAuthenticatorReadOptimized middleware.FirebaseAuthenticator
	apiTokenUsecase                    usecase.APITokenUsecase
	maintenanceStateProvider           usecase.MaintenanceStateProvider
	// batchJobs はサーバー停止時に DB 接続を閉じる前に完了を待つバックグラウンド処理です。
	batchJobs               []backgroundBatchJobs
	songCatalogProvider     *infra.SongCatalogProvider
	scorePercentileProvider *infra.ScorePercentileProvider
}

// buildRouterDependencies は Repository・Usecase・Handler を構築します。
// DIフレームワークは使わず、依存の生成箇所をこの関数に集約して所有関係を一箇所で追えるようにします。
// ctx は管理画面から起動したバッチの寿命にもなるため、サーバー停止時にキャンセルされるものを渡します。
func buildRouterDependencies(startupCtx, ctx context.Context, db *sqlx.DB, cfg config.Config, masterCache *masterdata.Cache, staticMasterCache *masterdata.StaticCache, firebaseTokenVerifier usecase.TokenVerifier, firebaseUserDeleter usecase.FirebaseUserDeleter, firebaseProviderFinder usecase.FirebaseProviderAccountFinder) (*routerDependencies, error) {
	userRepo := infra.NewUserRepository(db)
	playerRepo := infra.NewPlayerRepository()
	playerRecordRepo := infra.NewPlayerRecordRepository(db)
	worldsendRecordRepo := infra.NewWorldsendRecordRepository(db)
	playerDataRepo := infra.NewPlayerDataRepository(db)
	appAnnouncementRepo := infra.NewAppAnnouncementRepository(db)
	scoreHistoryRepo := infra.NewScoreHistoryRepository(db)
	playerMetricHistoryQuery := infra.NewPlayerMetricHistoryQueryService(db)
	worldsendChartRepo := infra.NewWorldsendChartRepository(db)
	chartStatsRepo := infra.NewChartStatsRepository(db)
	apiTokenRepo := infra.NewAPITokenRepository(db)
	songRepo := infra.NewSongRepository(db)
	goalRepo := infra.NewGoalRepository(db)
	goalGroupRepo := infra.NewGoalGroupRepository()
	recordFilterRepo := infra.NewRecordFilterRepository()
	honorRepo := infra.NewHonorRepository()
	versionRepo := infra.NewVersionRepository(db)
	playerLockedSongRepo := infra.NewPlayerLockedSongRepository()
	playerFavoriteSongRepo := infra.NewPlayerFavoriteSongRepository()
	playerFavoriteSongQueryService := infra.NewPlayerFavoriteSongQueryService()
	playerFavoriteSongLocker := infra.NewPlayerFavoriteSongLocker()
	friendshipRepo := infra.NewFriendshipRepository()
	playerPlayHistoryUsecase := usecase.NewPlayerPlayHistoryUsecase(db, userRepo, friendshipRepo, infra.NewPlayerPlayHistoryQueryService(db))
	friendChartRankingQueryService := infra.NewFriendChartRankingQueryService()
	friendScoreComparisonQueryService := infra.NewFriendScoreComparisonQueryService(db)
	adminChartRankingQueryService := infra.NewAdminChartRankingQueryService(db)
	songCatalogProvider := infra.NewSongCatalogProvider(db)
	bestSlotRankingQueryService := infra.NewBestSlotRankingQueryService(db, songCatalogProvider)
	scorePercentileProvider := infra.NewScorePercentileProvider(db)
	userUpdatedAtQuery := infra.NewUserUpdatedAtQueryService()
	chunirecQuery := infra.NewChunirecQueryService(db)
	adminUserStatisticsQuery := infra.NewAdminUserStatisticsQueryService(db)
	courseRepo := infra.NewCourseRepository(db)
	systemMaintenanceRepo := infra.NewSystemMaintenanceRepository(db)
	tm := transaction.NewTransactionManager(db)
	systemMaintenanceUsecase, err := usecase.NewSystemMaintenanceUsecase(startupCtx, systemMaintenanceRepo)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize system maintenance state: %w", err)
	}
	chartConstantResearchSettingUsecase, err := usecase.NewChartConstantResearchSettingUsecase(startupCtx, infra.NewChartConstantResearchSettingRepository(db), cfg.ChartConstantResearch.URL != "")
	if err != nil {
		return nil, fmt.Errorf("failed to initialize chart constant research setting: %w", err)
	}
	recentSignInVerifier := requireRecentSignInVerifier(firebaseTokenVerifier)
	usernamePolicy, err := service.NewForbiddenUsernamePolicy(cfg.UsernamePolicy.Exact, cfg.UsernamePolicy.Contains)
	if err != nil {
		panic(fmt.Sprintf("failed to create username policy: %v", err))
	}
	userCredentialUsecase := usecase.NewUserCredentialUsecase(db, tm, userRepo, playerRecordRepo, goalRepo, recentSignInVerifier, firebaseUserDeleter, masterCache, usernamePolicy)
	apiTokenUsecase := usecase.NewAPITokenUsecase(db, tm, apiTokenRepo, userRepo)
	userUsecase := usecase.NewUserUsecase(
		db, userRepo, playerRepo, playerRecordRepo, worldsendRecordRepo, songRepo, worldsendChartRepo, masterCache, friendshipRepo,
		firebaseUserDeleter, playerLockedSongRepo, userUpdatedAtQuery, songCatalogProvider, courseRepo, tm, goalRepo,
		scorePercentileProvider,
	)
	// 公開API v1 とchunirec互換APIは top_percent を返さないため、上位%スナップショットの初回構築待ちや不要な算出を避ける。
	v1UserUsecase := usecase.NewUserUsecase(
		db, userRepo, playerRepo, playerRecordRepo, worldsendRecordRepo, songRepo, worldsendChartRepo, masterCache, friendshipRepo,
		firebaseUserDeleter, playerLockedSongRepo, userUpdatedAtQuery, songCatalogProvider, courseRepo, tm, goalRepo,
		nil,
	)
	chunirecUsecase := usecase.NewChunirecUsecase(db, userRepo, friendshipRepo, chunirecQuery)
	playerDataUsecase := usecase.NewPlayerDataUsecase(tm, userRepo, playerRepo, playerRecordRepo, worldsendRecordRepo, honorRepo, playerDataRepo, playerLockedSongRepo, masterCache, scoreHistoryRepo, courseRepo, cfg.AppHMACSecret)
	// 送信先URLのない環境では送信クライアントを作らず、管理画面の設定にかかわらず送らない。
	// 送信するかどうかは、管理者が切り替える送信設定で登録のたびに判定する。
	if cfg.ChartConstantResearch.URL != "" {
		playerDataUsecase = usecase.NewChartConstantResearchPlayerDataUsecase(playerDataUsecase, chartconstantresearch.NewSender(cfg.ChartConstantResearch.URL, cfg.ChartConstantResearch.Token), chartConstantResearchSettingUsecase)
	}
	courseUsecase := usecase.NewCourseUsecase(db, tm, courseRepo, userRepo, friendshipRepo, scorePercentileProvider)
	v1CourseUsecase := usecase.NewCourseUsecase(db, tm, courseRepo, userRepo, friendshipRepo, nil)
	scoreHistoryUsecase := usecase.NewScoreHistoryUsecase(db, userRepo, songRepo, worldsendChartRepo, courseRepo, scoreHistoryRepo, friendshipRepo, masterCache)
	playerMetricHistoryUsecase := usecase.NewPlayerMetricHistoryUsecase(db, userRepo, playerMetricHistoryQuery, friendshipRepo)
	temporaryPlayerDataRepo := infra.NewTemporaryPlayerDataRepository(info.TempDataMaxEntriesPerIP, cfg.TempData.MaxTotalMB*1024*1024)
	temporaryPlayerDataUsecase := usecase.NewTemporaryPlayerDataUsecase(db, temporaryPlayerDataRepo, playerDataUsecase, masterCache, info.TempDataTTL, api_internal.DecodeTemporaryPlayerDataPayload)
	songUsecase := usecase.NewSongUsecaseWithCascadeDelete(songRepo, masterCache, tm, db, playerFavoriteSongRepo, playerLockedSongRepo, songCatalogProvider)
	honorUsecase := usecase.NewHonorUsecase(honorRepo, masterCache, tm, db)
	versionUsecase := usecase.NewVersionUsecase(versionRepo, masterCache, tm, db)
	chartStatsMasterProvider := masterdata.NewChartStatsMasterProviderAdapter(staticMasterCache)
	chartStatsUsecase := usecase.NewChartStatsUsecase(songRepo, worldsendChartRepo, chartStatsRepo, masterCache, chartStatsMasterProvider, db)
	courseStatsUsecase := usecase.NewCourseStatsUsecase(courseRepo, infra.NewCourseStatsRepository(db), chartStatsMasterProvider, db)
	worldsendUsecase := usecase.NewWorldsendUsecase(worldsendChartRepo, tm, db, songCatalogProvider)
	goalUsecase := usecase.NewGoalUsecase(db, tm, goalRepo, masterCache, goalGroupRepo)
	goalGroupUsecase := usecase.NewGoalGroupUsecase(db, tm, goalGroupRepo, goalRepo)
	recordFilterUsecase := usecase.NewRecordFilterUsecase(db, tm, recordFilterRepo, userRepo)
	playerLockedSongQueryService := infra.NewPlayerLockedSongQueryService()
	playerSongIDResolver := infra.NewPlayerSongIDResolver()
	playerLockedSongUsecase, err := usecase.NewPlayerLockedSongUsecase(db, tm, userRepo, playerRepo, playerRecordRepo, playerDataRepo, songRepo, playerLockedSongRepo, friendshipRepo, playerLockedSongQueryService, playerSongIDResolver)
	if err != nil {
		panic(fmt.Sprintf("failed to create player locked song usecase: %v", err))
	}
	playerFavoriteSongUsecase, err := usecase.NewPlayerFavoriteSongUsecase(db, tm, userRepo, playerRepo, songRepo, playerFavoriteSongRepo, friendshipRepo, playerFavoriteSongQueryService, playerFavoriteSongLocker, playerSongIDResolver)
	if err != nil {
		panic(fmt.Sprintf("failed to create player favorite song usecase: %v", err))
	}
	friendshipUsecase, err := usecase.NewFriendshipUsecase(db, tm, userRepo, friendshipRepo)
	if err != nil {
		panic(fmt.Sprintf("failed to create friendship usecase: %v", err))
	}
	friendChartRankingUsecase := usecase.NewFriendChartRankingUsecase(db, friendChartRankingQueryService)
	friendScoreComparisonUsecase := usecase.NewFriendScoreComparisonUsecase(friendScoreComparisonQueryService)
	adminChartRankingUsecase := usecase.NewAdminChartRankingUsecase(adminChartRankingQueryService)
	courseRankingUsecase := usecase.NewCourseRankingUsecase(db, courseRepo, infra.CourseRankingQueryService{})
	bestSlotRankingUsecase := usecase.NewBestSlotRankingUsecase(bestSlotRankingQueryService, chartStatsMasterProvider)
	masterDataUsecase := usecase.NewMasterDataUsecase(masterCache, chartStatsMasterProvider)
	dataTransferCodec, err := datatransfer.NewCodec(cfg.DataTransferHMACSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize data transfer codec: %w", err)
	}
	dataTransferRepo := infra.NewUserDataTransferRepository(db)
	dataTransferUsecase := usecase.NewUserDataTransferUsecase(dataTransferCodec, dataTransferRepo, goalUsecase)
	chunirecDateUsecase := usecase.NewChunirecDateUsecase(tm, playerRepo, userRepo, infra.NewChunirecDateRepository(), chunirecimport.NewClient(), cfg.DataTransferHMACSecret)
	songBatchJobUsecase := usecase.NewSongBatchJobUsecase(
		ctx,
		infradb.NewAdvisoryLockProvider(db),
		infra.NewSongBatchJobRepository(db),
		infrasongbatch.NewSongBatchUsecase(db, cfg.SongBatch.WikiBaseURL),
		songCatalogProvider,
	)
	chartStatsBatchJobUsecase := usecase.NewChartStatsBatchJobUsecase(
		ctx,
		infradb.NewAdvisoryLockProvider(db),
		infra.NewChartStatsBatchJobRepository(db),
		usecase.NewChartStatsBatchUsecase(infra.NewChartStatsBatchRepository(db)),
		scorePercentileProvider,
	)
	playerDataBatchJobUsecase := usecase.NewPlayerDataBatchJobUsecase(
		ctx,
		infradb.NewAdvisoryLockProvider(db),
		infra.NewPlayerDataBatchJobRepository(db),
		usecase.NewPlayerDataRecalculationBatchUsecase(infra.NewPlayerDataBatchRepository(db)),
	)

	// 許可ホストはフロントの CORS オリジンだけを使う。
	// 外部サイト向けに追加する new.chunithm-net.com はログイン画面のホストではない。
	turnstileVerifier := turnstile.NewVerifier(cfg.Turnstile.SecretKey, cfg.CORS.AllowOrigins)
	firebaseAuthUsecaseStrict := usecase.NewFirebaseAuthUsecase(db, userRepo, firebaseTokenVerifier)
	firebaseAuthUsecaseReadOptimized := usecase.NewFirebaseAuthUsecase(db, userRepo, usecase.NewReadOptimizedTokenVerifier(firebaseTokenVerifier))
	loginUsecase := usecase.NewLoginUsecase(firebaseAuthUsecaseStrict, turnstileVerifier, masterCache, systemMaintenanceUsecase)
	signupUsecase := usecase.NewSignupUsecase(tm, userRepo, firebaseTokenVerifier, turnstileVerifier, masterCache, usernamePolicy)
	adminUserStatisticsUsecase := usecase.NewAdminUserStatisticsUsecase(adminUserStatisticsQuery)
	userSuspiciousUsecase := usecase.NewUserSuspiciousUsecase(db, tm, userRepo)
	xAccountUsecase := usecase.NewXAccountUsecase(db, infra.NewXAccountRepository(), firebaseProviderFinder, xapi.NewUserClient(cfg.XAPI.ConsumerKey, cfg.XAPI.ConsumerSecret))
	// 無効な環境では Moderation クライアントを作らない。キー未設定でも起動でき、APIも呼ばれない。
	var userProfileCommentHandler *api_internal.UserProfileCommentHandler
	if cfg.FeatureFlags.Enabled(featureflag.ProfileComment) {
		userProfileCommentUsecase := usecase.NewUserProfileCommentUsecase(db, infra.NewUserProfileRepository(), userRepo, friendshipRepo, openaimoderation.NewCommentModerator(cfg.OpenAI.APIKey))
		userProfileCommentHandler = api_internal.NewUserProfileCommentHandler(userProfileCommentUsecase)
	}
	handlers := &Handlers{
		Login:                        api_internal.NewLoginHandler(loginUsecase),
		Signup:                       api_internal.NewSignupHandler(signupUsecase),
		Profile:                      api_internal.NewProfileHandler(userCredentialUsecase),
		User:                         api_internal.NewUserHandler(userUsecase),
		AdminUser:                    api_internal.NewAdminUserHandler(userUsecase),
		UserPermission:               api_internal.NewUserPermissionHandler(usecase.NewUserPermissionUsecase(db, tm, userRepo)),
		UserSuspicious:               api_internal.NewUserSuspiciousHandler(userSuspiciousUsecase),
		AdminUserStatistics:          api_internal.NewAdminUserStatisticsHandler(adminUserStatisticsUsecase),
		AdminChartRanking:            api_internal.NewAdminChartRankingHandler(adminChartRankingUsecase),
		CourseRanking:                api_internal.NewCourseRankingHandler(courseRankingUsecase),
		Song:                         api_internal.NewSongHandler(songUsecase, chartStatsUsecase, masterCache, staticMasterCache),
		Honor:                        api_internal.NewHonorHandler(honorUsecase),
		Version:                      api_internal.NewVersionHandler(versionUsecase),
		Worldsend:                    api_internal.NewWorldsendHandler(worldsendUsecase, masterCache),
		APIToken:                     api_internal.NewAPITokenHandler(apiTokenUsecase),
		Me:                           api_internal.NewMeHandler(playerDataUsecase),
		DataTransfer:                 api_internal.NewDataTransferHandler(dataTransferUsecase),
		ChunirecDate:                 api_internal.NewChunirecDateHandler(chunirecDateUsecase),
		MasterData:                   api_internal.NewMasterDataHandler(masterDataUsecase),
		Goal:                         api_internal.NewGoalHandler(goalUsecase),
		GoalGroup:                    api_internal.NewGoalGroupHandler(goalGroupUsecase),
		RecordFilter:                 api_internal.NewRecordFilterHandler(recordFilterUsecase),
		XAccount:                     api_internal.NewXAccountHandler(xAccountUsecase),
		UserProfileComment:           userProfileCommentHandler,
		TemporaryPlayerData:          api_internal.NewTemporaryPlayerDataHandler(temporaryPlayerDataUsecase),
		MissingNotesChart:            api_internal.NewMissingNotesChartHandler(usecase.NewMissingNotesChartUsecase(songCatalogProvider)),
		PlayerLockedSong:             api_internal.NewPlayerLockedSongHandler(playerLockedSongUsecase),
		PlayerFavoriteSong:           api_internal.NewPlayerFavoriteSongHandler(playerFavoriteSongUsecase),
		Friendship:                   api_internal.NewFriendshipHandler(friendshipUsecase),
		FriendChartRanking:           api_internal.NewFriendChartRankingHandler(friendChartRankingUsecase),
		FriendScoreComparison:        api_internal.NewFriendScoreComparisonHandler(friendScoreComparisonUsecase),
		BestSlotStats:                api_internal.NewBestSlotStatsHandler(bestSlotRankingUsecase, chartStatsUsecase, chartStatsMasterProvider),
		InternalScoreHistory:         api_internal.NewScoreHistoryHandler(scoreHistoryUsecase),
		PlayerPlayHistory:            api_internal.NewPlayerPlayHistoryHandler(playerPlayHistoryUsecase),
		InternalMetricHistory:        api_internal.NewPlayerMetricHistoryHandler(playerMetricHistoryUsecase),
		Course:                       api_internal.NewCourseHandler(courseUsecase),
		CourseStats:                  api_internal.NewCourseStatsHandler(courseStatsUsecase, chartStatsMasterProvider),
		SystemMaintenance:            api_internal.NewSystemMaintenanceHandler(systemMaintenanceUsecase),
		ChartConstantResearchSetting: api_internal.NewChartConstantResearchSettingHandler(chartConstantResearchSettingUsecase),
		AppAnnouncement:              api_internal.NewAppAnnouncementHandler(usecase.NewAppAnnouncementUsecase(appAnnouncementRepo)),
		AdminAppAnnouncement:         api_internal.NewAdminAppAnnouncementHandler(usecase.NewAdminAppAnnouncementUsecase(appAnnouncementRepo, tm)),
		SongBatch:                    api_internal.NewSongBatchHandler(songBatchJobUsecase),
		SongBatchScheduleSetting:     api_internal.NewSongBatchScheduleSettingHandler(usecase.NewSongBatchScheduleSettingUsecase(infra.NewSongBatchScheduleSettingRepository(db))),
		SongBatchDatasource:          api_internal.NewSongBatchDatasourceHandler(usecase.NewSongBatchDatasourceUsecase(infra.NewSongBatchDatasourceRepository(db))),
		ChartStatsBatch:              api_internal.NewBatchJobHandler(chartStatsBatchJobUsecase),
		PlayerDataBatch:              api_internal.NewBatchJobHandler(playerDataBatchJobUsecase),
		V1Song:                       api_v1.NewV1SongHandler(songUsecase, chartStatsUsecase, masterCache, staticMasterCache),
		V1Worldsend:                  api_v1.NewV1WorldsendHandler(worldsendUsecase, masterCache),
		V1User:                       api_v1.NewV1UserHandler(v1UserUsecase),
		V1Version:                    api_v1.NewV1VersionHandler(masterDataUsecase),
		ScoreHistory:                 api_v1.NewScoreHistoryHandler(scoreHistoryUsecase),
		MetricHistory:                api_v1.NewPlayerMetricHistoryHandler(playerMetricHistoryUsecase),
		V1Course:                     api_v1.NewV1CourseHandler(v1CourseUsecase),
		V1CourseStats:                api_v1.NewCourseStatsHandler(courseStatsUsecase, chartStatsMasterProvider),
		Chunirec:                     chunirec.NewChunirecHandler(songUsecase, v1UserUsecase, chunirecUsecase, masterCache, cfg.Location),
		Reiwa:                        reiwa.NewReiwaHandler(songUsecase, worldsendUsecase, masterDataUsecase, masterCache),
	}

	return &routerDependencies{
		handlers:                           handlers,
		firebaseAuthenticatorStrict:        firebaseAuthUsecaseStrict,
		firebaseAuthenticatorReadOptimized: firebaseAuthUsecaseReadOptimized,
		apiTokenUsecase:                    apiTokenUsecase,
		maintenanceStateProvider:           systemMaintenanceUsecase,
		batchJobs:                          []backgroundBatchJobs{songBatchJobUsecase, chartStatsBatchJobUsecase, playerDataBatchJobUsecase},
		songCatalogProvider:                songCatalogProvider,
		scorePercentileProvider:            scorePercentileProvider,
	}, nil
}

func requireRecentSignInVerifier(firebaseTokenVerifier usecase.TokenVerifier) usecase.RecentSignInVerifier {
	if firebaseTokenVerifier == nil {
		return nil
	}

	recentSignInVerifier, ok := firebaseTokenVerifier.(usecase.RecentSignInVerifier)
	if !ok {
		panic(fmt.Sprintf("firebase token verifier must implement recent sign-in verifier: %T", firebaseTokenVerifier))
	}

	return recentSignInVerifier
}
