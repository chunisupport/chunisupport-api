package info

import (
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
)

// PlayerRecordUpdateChunkSize はCASE分岐の評価コストを抑えるため、INSERTとは別に分割します。
// 6,000行更新の比較で500行が1,000/3,000行より高速。最大7,501プレースホルダーで上限内です。
const PlayerRecordUpdateChunkSize = 500

// APIStartupInitializationTimeout はDB接続後のマスタ読み込みや依存関係の初期化に共通の期限です。
const APIStartupInitializationTimeout = 30 * time.Second

const (
	Name                                        = "chunisupport-api"
	AppEnvDevelop                               = "develop"
	AppEnvStaging                               = "staging"
	AppEnvProduction                            = "production"
	ConfigDir                                   = ".config/"
	UsernameForbiddenWordsFile                  = "username_forbidden_words.json"
	ResourceDir                                 = ".resources/"
	MigrationDir                                = "migration/mysql/"
	BulkInsertChunkSize                         = 3000 // 2GB RAM以上を想定。1GB以下なら1000に下げる
	BulkSelectChunkSize                         = 1000 // IN句のプレースホルダ上限を避けるための分割数
	DefaultUserListLimit                        = 100
	AdminUserStatisticsActivePeriod             = 30 * 24 * time.Hour
	AdminUserStatisticsRegistrationDays         = 30 // 日別新規登録者数を返す日数（今日を含む）
	AdminRankingLimit                           = 100
	DefaultSongListLimit                        = 100
	DefaultBestSlotRankingLimit                 = 50
	MaxBestSlotRankingLimit                     = 100
	GoalMaxPerUser                              = constants.GoalMaxPerUser
	GoalGroupMaxPerUser                         = constants.GoalGroupMaxPerUser
	RecordFilterMaxPerUser                      = constants.RecordFilterMaxPerUser
	RecordFilterNameMaxLength                   = constants.RecordFilterNameMaxLength
	RecordFilterMaxPayloadBytes                 = constants.RecordFilterMaxPayloadBytes
	APITokenMaxPerUser                          = 10
	APITokenRandomByteLength                    = 32
	APITokenPrefixLength                        = 5
	APITokenLastUsedUpdateInterval              = time.Hour
	MaxPlayerPlayLogs                           = 50
	MaxPlayLogTitleLength                       = 300
	MaxPlayLogJacketLength                      = 20
	MaxScoreHistoryEntriesPerChart              = constants.MaxScoreHistoryEntriesPerChart
	MaxMetricHistoryEntriesPerPlayer            = constants.MaxMetricHistoryEntriesPerPlayer
	MaxOfficialRating                           = constants.MaxOfficialRating
	MaxOfficialOverpower                        = constants.MaxOfficialOverpower
	MaxOfficialOverpowerPercent                 = constants.MaxOfficialOverpowerPercent
	OfficialMetricDecimalScale                  = constants.OfficialMetricDecimalScale
	OfficialMetricDecimalTolerance              = constants.OfficialMetricDecimalTolerance
	ChartConstMin                               = constants.ChartConstMin
	ChartConstMax                               = constants.ChartConstMax
	GoalChartTargetOP                           = "OP_TARGET"
	GoalConstFilterModeLevel                    = "level"
	GoalConstFilterModeNumber                   = "number"
	RainbowRequiredDifficultyMinID              = 1
	RainbowRequiredDifficultyMaxID              = 4
	RainbowRequiredDifficultyCount              = 4
	RandomFavoriteHonorTitle                    = "お気に入りからランダム"
	HonorNameMaxLength                          = 500 // honors.name の varchar 長。超える入力はDBが拒否するため登録前にスキップする
	HonorImageURLMaxLength                      = 255 // honors.image_url の varchar 長
	HonorSlotMin                                = 1   // 称号の最上段スロット
	HonorSlotMax                                = 3   // 称号の最下段スロット
	HonorTypeSP                                 = "sp"
	UnknownSPHonorRegisteredEvent               = "unknown_sp_honor_registered"
	PlayerDataBatchLockName                     = "chunisupport:recalculate-player-data"
	PlayerRecalculationLogicVersion             = 8 // 再計算ロジックのバージョン。フィンガープリントに含めるため、Rating・OVER POWER・枠構築の計算結果が変わる修正では必ず値を上げる（次回バッチで全プレイヤーを再計算する）
	StaticDataExportBatchLockName               = "chunisupport:export-static-data"
	ChartStatsExportBatchLockName               = "chunisupport:export-chart-stats"
	ImageBatchLockName                          = "chunisupport:image-batch"
	AllRatingBandID                             = 0
	AllRatingBandLabel                          = "ALL"
	SongSnapshotObjectKey                       = "v1/songs.json"
	WorldsendSongSnapshotObjectKey              = "v1/worldsend-songs.json"
	ChunirecSongSnapshotObjectKey               = "compat/chunirec/2.0/music/showall.json"
	ReiwaSongSnapshotObjectKey                  = "compat/reiwa/1/chunithm_record/original.json"
	ReiwaVersionSnapshotObjectKey               = "compat/reiwa/1/chunithm_versions.json"
	ReiwaChunirecAllSnapshotObjectKey           = "compat/reiwa/1/chunirec_all.json"
	BasicChartStatsSnapshotObjectKey            = "v1/chart-stats/BASIC.json"
	AdvancedChartStatsSnapshotObjectKey         = "v1/chart-stats/ADVANCED.json"
	ExpertChartStatsSnapshotObjectKey           = "v1/chart-stats/EXPERT.json"
	MasterChartStatsSnapshotObjectKey           = "v1/chart-stats/MASTER.json"
	UltimaChartStatsSnapshotObjectKey           = "v1/chart-stats/ULTIMA.json"
	WorldsendChartStatsSnapshotObjectKey        = "v1/chart-stats/WORLDS_END.json"
	BasicChartScoresSnapshotObjectKey           = "v1/chart-scores/BASIC.json"
	AdvancedChartScoresSnapshotObjectKey        = "v1/chart-scores/ADVANCED.json"
	ExpertChartScoresSnapshotObjectKey          = "v1/chart-scores/EXPERT.json"
	MasterChartScoresSnapshotObjectKey          = "v1/chart-scores/MASTER.json"
	UltimaChartScoresSnapshotObjectKey          = "v1/chart-scores/ULTIMA.json"
	WorldsendChartScoresSnapshotObjectKey       = "v1/chart-scores/WORLDS_END.json"
	CloudflareAPIBaseURL                        = "https://api.cloudflare.com/client/v4"
	CloudflareCachePurgeMaxAttempts             = 3
	CloudflareCachePurgeRetryBaseDelay          = time.Second
	CloudflareAPITimeout                        = 15 * time.Second
	CloudflareAPIResponseMaxBytes               = 1024 * 1024
	PlayerLatestUpdateSchemaVersion             = 4
	PlayerLatestUpdateMinSupportedSchemaVersion = 1
	PlayerLatestUpdateMetricDiffSchemaVersion   = 2
	PlayerLatestUpdateOPPercentSchemaVersion    = 3
	PlayerLatestUpdateMaxPayloadBytes           = 1024 * 1024
	PlayerUpdateHistoryLimit                    = 5
	MaintenanceRetryAfterSeconds                = 60
	// StatusClientClosedRequest はクライアントが応答前に切断したことを表すステータスです。
	// net/http に定義がないため、nginx の慣習である 499 を用いてサーバー障害（5xx）と区別します。
	StatusClientClosedRequest = 499
	// RequestIDMaxLength はクライアントが X-Request-ID で渡せる最大文字数です。
	// UUID や一般的なトレースIDは収まる一方、ログ行とレスポンスヘッダーの肥大は避けます。
	RequestIDMaxLength = 128
	// LogAttrRequestID はアクセスログ（Echo RequestLogger の request_id）と
	// アプリケーションログで揃える相関IDの属性名です。
	LogAttrRequestID          = "request_id"
	VersionCacheReloadTimeout = 5 * time.Second

	PlayerRankNeighborLimit = 5
	RatingDecimalPlaces     = 4
	RatingDecimalScale      = 10_000
	OverpowerDecimalPlaces  = constants.OverpowerDecimalPlaces
	OverpowerDecimalScale   = constants.OverpowerDecimalScale
	OverpowerMinStep        = constants.OverpowerMinStep

	// Goal関連の理論値計算定数
	TheoreticalScore            = constants.TheoreticalScore
	TheoreticalSingleRatingAdd  = int64(215)
	TheoreticalOverpowerBaseAdd = 2.0
	TheoreticalOverpowerScale   = 5.0
	TheoreticalOverpowerBonus   = 5.0
	// GoalGaugeStartMax は goals.gauge_start（DECIMAL(16,3)）へ格納できる上限です。
	// 総スコアなど目標種別ごとの上限より十分大きく、列あふれによる500エラーだけを防ぎます。
	GoalGaugeStartMax = 9_999_999_999_999.999
	// GoalGaugeStartDecimalScale は OVER POWER 系目標のスタート位置で許可する小数桁数です。
	GoalGaugeStartDecimalScale = 3

	// レートリミット設定: 外部API v1
	APIRateLimitRequests       = 150
	APIRateLimitEditorRequests = 3000
	APIRateLimitAdminRequests  = 150000
	APIRateLimitWindow         = 15 * time.Minute
	RateLimitStoreMaxKeys      = 10000

	// レートリミット設定: 内部APIの認証済み参照系（ユーザーIDベース、エンドポイント共通）
	// 未認証の60回/分より厳しくならず、1画面で複数APIを呼ぶSPAの通常操作では届かない値です。
	InternalAuthenticatedReadRateLimitRequests = 300
	InternalAuthenticatedReadRateLimitWindow   = 1 * time.Minute

	// 重い参照処理（フレンド比較・全件取得など）の同時実行数の上限。
	// 全体の上限は、DB接続（既定25本）のうち軽い処理や書き込み用の余裕を残すための値です。
	HeavyReadConcurrencyPerClient = 2
	HeavyReadConcurrencyGlobal    = 12

	// レートリミット設定: 認証エンドポイント（IPベース）
	LoginRateLimitRequests          = 10
	LoginRateLimitWindow            = 1 * time.Minute
	RegisterRateLimitRequests       = 5
	RegisterRateLimitWindow         = 1 * time.Minute
	InternalPublicRateLimitRequests = 60
	InternalPublicRateLimitWindow   = 1 * time.Minute
	RatingBadgeIPRateLimitRequests  = 600
	RatingBadgeSchemaVersion        = 1
	RatingBadgeLabel                = "CHUNITHM RATING"
	OverpowerBadgeLabel             = "CHUNITHM OVER POWER"
	RatingBadgeRainbowExColor       = "#3597ed"
	RatingBadgeRainbowColor         = "#73b2f1"
	RatingBadgePlatinumColor        = "#ffeac9"
	RatingBadgeGoldColor            = "#fcd200"
	RatingBadgeSilverColor          = "#cccccc"
	RatingBadgeBronzeColor          = "#ff9f5e"
	RatingBadgePurpleColor          = "#aa56d0"
	RatingBadgeRedColor             = "#dd4343"
	RatingBadgeOrangeColor          = "#d8b800"
	RatingBadgeGreenColor           = "#67ac09"
	RatingBadgeNoDataMessage        = "no data"
	RatingBadgeNoDataColor          = "lightgrey"
	RegisterDataRateLimitRequests   = 1
	RegisterDataRateLimitWindow     = 30 * time.Second
	RecentSignInMaxAge              = 5 * time.Minute
	RecentSignInFutureAllowance     = 1 * time.Minute
	// TempDataCommitAttemptRateLimitRequests は一時データ確定の試行回数の上限です。
	// 本人確認を求めた応答は RegisterDataRateLimitRequests に数えないため、
	// 確認要求の応答だけを繰り返し発生させる送信をこちらで抑えます。
	TempDataCommitAttemptRateLimitRequests = 10
	TempDataCommitAttemptRateLimitWindow   = 30 * time.Second
	// TurnstileActionLogin と TurnstileActionSignup はログインと新規登録のウィジェット action です。
	// フロントの Turnstile ウィジェットと同じ値で照合し、別フォームで発行されたトークンの流用を防ぎます。
	TurnstileActionLogin  = "login"
	TurnstileActionSignup = "signup"

	// ClientIPv6PrefixBits はIPv6の送信元を1つとして数えるプレフィックス長です。
	ClientIPv6PrefixBits = 64

	TempDataTTL                = 5 * time.Minute
	TempDataMaxCompressedBytes = 512000
	TempDataMaxEntriesPerIP    = 3
	DefaultTempDataMaxTotalMB  = 64
	TempDataRateLimitPerMin    = 30
	TempDataRateLimitWindow    = 1 * time.Minute
	ExternalCORSAllowOrigin    = "https://new.chunithm-net.com"

	// PlayerDataMaxBytes は一時保存の受付時と確定時で共通の、プレイヤーデータJSON（展開後）の上限です。
	// 受付時と確定時で受け付ける大きさが食い違わないよう、1か所で定めます。
	PlayerDataMaxBytes = 5 * 1024 * 1024

	// セキュリティヘッダー
	// APIはJSONだけを返し、HTMLとして描画・埋め込みされることがないため、最も制限の強い値を使います。
	// HSTSはドメイン単位の方針で、Cloudflareで付与するためアプリでは扱いません（docs/server_setup.md）。
	SecurityHeaderContentTypeOptions    = "nosniff"
	SecurityHeaderFrameOptions          = "DENY"
	SecurityHeaderContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"
	SecurityHeaderReferrerPolicy        = "no-referrer"

	// アカウントタイプ定数
	AccountTypePlayer = constants.AccountTypePlayer
	AccountTypeEditor = constants.AccountTypeEditor
	AccountTypeAdmin  = constants.AccountTypeAdmin
	AccountTypeExtDev = constants.AccountTypeExtDev

	// リクエストボディサイズ上限
	RequestBodyLimit                      = 5 * 1024 * 1024
	DataTransferFormat                    = "chunisupport-user-transfer"
	DataTransferSchemaVersion             = 4
	DataTransferMinSupportedSchemaVersion = 1
	HMACSecretMinBytes                    = 32
	DataTransferEnvelopeMaxBytes          = 32 * 1024 * 1024
	DataTransferCompressedPayloadMaxBytes = 24 * 1024 * 1024
	DataTransferPayloadMaxBytes           = 128 * 1024 * 1024
	DataTransferRateLimitRequests         = 5
	DataTransferRateLimitWindow           = time.Minute
	DataTransferConcurrencyPerClient      = 2
	DataTransferConcurrencyGlobal         = 2

	// DataTransferCourseRecordHistoriesSchemaVersion は course_record_histories を持つ最初のスキーマバージョンです。
	// これより古いファイルはコース履歴なしとして読み込みます。
	DataTransferCourseRecordHistoriesSchemaVersion = 4

	// FirebaseUserDeleteTimeout はアプリ側の削除をコミットした後に行う Firebase ユーザー削除1回あたりの上限時間です。
	// リクエストのキャンセルとは切り離すため、代わりにこの期限で打ち切ります。
	FirebaseUserDeleteTimeout = 10 * time.Second
	// FirebaseProviderIDX は Firebase Authentication で X 連携を表す providerId です。
	FirebaseProviderIDX = "twitter.com"
	// XAPIBaseURL は X API v2 のベースURLです。
	XAPIBaseURL = "https://api.x.com"
	// XAPIRequestTimeout は X API 呼び出し1回あたりの上限時間です。
	XAPIRequestTimeout = 5 * time.Second
	// OpenAIAPIBaseURL は OpenAI API のベースURLです。
	OpenAIAPIBaseURL = "https://api.openai.com"
	// OpenAIModerationModel はプロフィールコメントの判定に使う Moderation API のモデルです。
	OpenAIModerationModel = "omni-moderation-latest"
	// OpenAIModerationRequestTimeout は Moderation API 呼び出し1回あたりの上限時間です。
	// 判定できない間はコメントを保存しないため、利用者を待たせすぎない長さにします。
	OpenAIModerationRequestTimeout = 5 * time.Second
	// ChartConstantResearchRequestTimeout は譜面定数調査サイトへの送信1回あたりの上限時間です。
	// バックグラウンド送信のゴルーチンが滞留しないよう上限を設けます。
	ChartConstantResearchRequestTimeout = 60 * time.Second
	// XAccountSyncRateLimitRequests は X アカウント情報の取得し直しを許す回数です。
	// ログインや連携の直後にだけ呼ばれるため、X 側の回数制限に触れない程度に絞ります。
	XAccountSyncRateLimitRequests = 10
	XAccountSyncRateLimitWindow   = time.Minute
	// ProfileCommentUpdateRateLimitRequests はプロフィールコメント保存を許す回数です。
	// 保存のたびに OpenAI Moderation API を呼ぶため、通常の編集では届かない程度に絞ります。
	ProfileCommentUpdateRateLimitRequests = 10
	ProfileCommentUpdateRateLimitWindow   = time.Minute

	// バッチの排他ロックが専用接続を保持しても、SQLを実行する接続を1本残します。
	MinAPIDBOpenConns   = 4 // 楽曲・譜面統計・プレイヤーデータ再計算の3バッチを同時実行できます。
	MinBatchDBOpenConns = 2

	DefaultDBStartupMaxWaitSec  = 120
	DefaultDBStartupIntervalSec = 5

	// プレイヤーお気に入り楽曲
	PlayerFavoriteSongMaxCount = constants.PlayerFavoriteSongMaxCount

	// フレンド機能
	FriendshipMaxOutgoingActive = 100

	// ユーザープロフィール取得APIの view クエリで指定できる表示形式
	UserProfileViewRating = "rating"
	UserProfileViewRecord = "record"

	// HTTPサーバーのタイムアウト設定。
	// Echoの既定値（ReadTimeoutのみ30秒）に依存せず、アプリケーション側で明示します。
	// 127.0.0.1でnginxからの接続だけを受ける構成のため、外向きの推奨値より短めにしています。
	// SSEのような長時間接続は提供していないため、WriteTimeoutを設定しても通常応答に影響しません。
	HTTPReadHeaderTimeout = 10 * time.Second
	HTTPReadTimeout       = 30 * time.Second
	HTTPWriteTimeout      = 60 * time.Second
	HTTPIdleTimeout       = 120 * time.Second
)

const (
	// StaticDataJSONBrowserMaxAge は、公開JSONをブラウザがネットワークなしで再利用する時間です。
	// オブジェクトキーは内容ハッシュを含まず同じURLを上書きします。パージはブラウザのコピーを消さないため、長くすると更新後も古いJSONが残ります。
	// develop、staging、productionで同じ値です。公開ホストとバケットは環境変数で決まり、この時間には含めません。
	StaticDataJSONBrowserMaxAge = 5 * time.Minute
	// StaticDataJSONEdgeMaxAge は、Cloudflareが同じURLを再利用する時間です。
	// 通常はエクスポート成功後のプレフィックスパージで捨てます。パージが失敗したとき、エッジが古いオブジェクトを出し続ける上限です。
	StaticDataJSONEdgeMaxAge = time.Hour
)

// StaticDataJSONCacheControl は公開JSONへ付与するCache-Controlです。
// ブラウザは max-age だけを使い、共有キャッシュは s-maxage を優先します。
func StaticDataJSONCacheControl() string {
	return fmt.Sprintf(
		"public, max-age=%d, s-maxage=%d",
		StaticDataJSONBrowserMaxAge/time.Second,
		StaticDataJSONEdgeMaxAge/time.Second,
	)
}

var (
	BuildDate = "dev"  // ビルド日: YYYYMMDD。開発起動時はdev
	Revision  = "none" // Git短縮ハッシュ。開発起動時はnone
)

var (
	roleAllowedAccountTypes = map[int]map[int]struct{}{
		AccountTypePlayer: {
			AccountTypePlayer: {},
			AccountTypeEditor: {},
			AccountTypeAdmin:  {},
			AccountTypeExtDev: {},
		},
		AccountTypeEditor: {
			AccountTypeEditor: {},
			AccountTypeAdmin:  {},
		},
		AccountTypeAdmin: {
			AccountTypeAdmin: {},
		},
		// EXTDEVはPLAYER要件も満たしますが、この専用要件をほかのロールへ開放しないため、EXTDEVだけを許可します。
		AccountTypeExtDev: {
			AccountTypeExtDev: {},
		},
	}
)

// IsKnownAccountType は account_type_id が既知ロールかを判定します。
func IsKnownAccountType(accountTypeID int) bool {
	return constants.IsKnownAccountType(accountTypeID)
}

// HasRole は account_type_id が requiredRoleID を満たすかを判定します。
// 未知ロールIDは常に拒否します。
func HasRole(accountTypeID, requiredRoleID int) bool {
	allowedAccountTypes, ok := roleAllowedAccountTypes[requiredRoleID]
	if !ok {
		return false
	}

	_, ok = allowedAccountTypes[accountTypeID]
	return ok
}

// OverpowerBadgePossessionColors はポゼッションマスタの固定IDに対応するバッジ色です。
var OverpowerBadgePossessionColors = map[int]string{
	1: "lightgrey",
	2: RatingBadgeSilverColor,
	3: RatingBadgeGoldColor,
	4: RatingBadgePlatinumColor,
	5: RatingBadgeRainbowColor,
	// 極はレート色の帯と区別できるよう、専用の色を割り当てます。
	6: "#ff4fa8",
}

// HardLampAbbrevToName はAPI略称→マスタ名（clear_lamp_types.name）への変換テーブルです。
var HardLampAbbrevToName = map[string]string{
	"HRD": "HARD",
	"BRV": "BRAVE",
	"ABS": "ABSOLUTE",
	"CTS": "CATASTROPHY",
}

// HardLampNameToAbbrev はマスタ名→API略称への逆引き変換テーブルです。
var HardLampNameToAbbrev = map[string]string{
	"HARD":        "HRD",
	"BRAVE":       "BRV",
	"ABSOLUTE":    "ABS",
	"CATASTROPHY": "CTS",
}

// ComboLampAbbrevToName はAPI略称→マスタ名（combo_lamp_types.name）への変換テーブルです。
var ComboLampAbbrevToName = map[string]string{
	"FC": "FULL COMBO",
	"AJ": "ALL JUSTICE",
}

// ComboLampNameToAbbrev はマスタ名→API略称への逆引き変換テーブルです。
var ComboLampNameToAbbrev = map[string]string{
	"FULL COMBO":  "FC",
	"ALL JUSTICE": "AJ",
}

const PlayerDataFullChainRainbowLevel = 4

// FullChainAbbrevToName はAPI略称→マスタ名（full_chain_types.name）への変換テーブルです。
var FullChainAbbrevToName = map[string]string{
	"GOLD":     "FULL CHAIN GOLD",
	"PLATINUM": "FULL CHAIN PLATINUM",
	"RAINBOW":  constants.FullChainRainbowName,
}

// CalcTheoreticalOverpowerTotal は対象譜面群の理論値OVER POWER合計を計算します。
func CalcTheoreticalOverpowerTotal(totalChartConst float64, chartCount int) float64 {
	return (totalChartConst+float64(chartCount)*TheoreticalOverpowerBaseAdd)*TheoreticalOverpowerScale + float64(chartCount)*TheoreticalOverpowerBonus
}
