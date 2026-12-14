package apierror

// エラーコード定数
// クライアント側で機械処理しやすい一意のコードを定義
const (
	// 汎用エラー
	CodeBadRequest    = "bad_request"
	CodeInternalError = "internal_error"

	// 認証・認可エラー
	CodeUnauthorized             = "unauthorized"
	CodeInvalidCredentials       = "invalid_credentials" // #nosec G101
	CodeInvalidToken             = "invalid_token"       // #nosec G101
	CodeInvalidTurnstileToken    = "invalid_turnstile_token"
	CodeTokenExpired             = "token_expired" // #nosec G101
	CodeMissingToken             = "missing_token" // #nosec G101
	CodeForbidden                = "forbidden"
	CodeFirebaseUIDAlreadyLinked = "firebase_uid_already_linked"
	CodeRecentSignInRequired     = "recent_sign_in_required"
	CodeFirebaseAccountUnchanged = "firebase_account_unchanged"

	// ユーザー関連エラー
	CodeRegistrationFailed           = "registration_failed"
	CodeUserNotFound                 = "user_not_found"
	CodeOperationFailed              = "operation_failed"
	CodeLastAdminCannotDeleteAccount = "last_admin_cannot_delete_account"

	// プレイヤー関連エラー
	CodePlayerNotLinked             = "player_not_linked"
	CodePlayerNotFound              = "player_not_found"
	CodePlayerMetricHistoryNotFound = "player_metric_history_not_found"

	// ユーザーデータ移行関連エラー
	CodeDataTransferPlayerNotFound      = "data_transfer_player_not_found"
	CodeDataTransferInvalidFile         = "data_transfer_invalid_file"
	CodeDataTransferInvalidSignature    = "data_transfer_invalid_signature"
	CodeDataTransferUnsupportedSchema   = "data_transfer_unsupported_schema"
	CodeDataTransferInvalidData         = "data_transfer_invalid_data"
	CodeDataTransferUnresolvedReference = "data_transfer_unresolved_reference"
	CodeDataTransferDestinationNotEmpty = "data_transfer_destination_not_empty"

	// chunirecからの記録日時補正関連エラー
	CodeChunirecUserNotFound  = "chunirec_user_not_found"
	CodeChunirecUserProtected = "chunirec_user_protected"
	CodeChunirecScoreHigher   = "chunirec_score_higher"

	// 楽曲・譜面関連エラー
	CodeSongNotFound                      = "song_not_found"
	CodeChartNotFound                     = "chart_not_found"
	CodeChartConstantOutOfLevel           = "chart_constant_out_of_level"
	CodeInvalidGenreID                    = "invalid_genre_id"
	CodeInvalidDifficultyID               = "invalid_difficulty_id"
	CodeInvalidDifficulty                 = "invalid_difficulty"
	CodeUltimaAlreadyExists               = "ultima_already_exists"
	CodeUltimaInUse                       = "ultima_in_use"
	CodeDuplicateOfficialIdx              = "duplicate_official_idx"
	CodeScoreHistoryNotFound              = "score_history_not_found"
	CodeScoreHistoryUnsupportedDifficulty = "score_history_unsupported_difficulty"

	// データ関連エラー
	CodeValidationFailed          = "validation_failed"
	CodeResourceNotFound          = "resource_not_found"
	CodeConflict                  = "conflict"
	CodeConfirmationRequired      = "confirmation_required"        // 一時データの確定前に本人確認が必要
	CodeAPITokenNotFound          = "api_token_not_found"          // #nosec G101
	CodeAPITokenLimitExceeded     = "api_token_limit_exceeded"     // #nosec G101 -- 公開APIのエラーコードであり認証情報ではありません。
	CodeAPITokenNameConflict      = "api_token_name_conflict"      // #nosec G101 -- 公開APIのエラーコードであり認証情報ではありません。
	CodeInvalidAPITokenName       = "invalid_api_token_name"       // #nosec G101
	CodeInvalidAPITokenID         = "invalid_api_token_id"         // #nosec G101
	CodeInvalidAPITokenPermission = "invalid_api_token_permission" // #nosec G101
	CodePayloadTooLarge           = "payload_too_large"
	CodeUnsupportedMedia          = "unsupported_media_type"
	CodeMethodNotAllowed          = "method_not_allowed"
	CodeNotFound                  = "not_found"
	CodeTooManyRequests           = "too_many_requests"
	CodeServiceUnavailable        = "service_unavailable"
	CodeMaintenanceMode           = "maintenance_mode"

	// 入力バリデーション詳細エラー
	CodeCommentTooLong     = "comment_too_long"
	CodeCommentInvalidChar = "comment_invalid_char"
	// プロフィールコメントの内容判定エラー
	CodeCommentInappropriate         = "comment_inappropriate"
	CodeCommentModerationUnavailable = "comment_moderation_unavailable"

	CodeUsernameEmpty       = "username_empty"
	CodeUsernameTooShort    = "username_too_short"
	CodeUsernameTooLong     = "username_too_long"
	CodeUsernameInvalidChar = "username_invalid_char"
	CodeUsernameForbidden   = "username_forbidden"
	CodeUsernameTaken       = "username_taken"

	// 目標関連エラー
	CodeGoalNotFound                 = "goal_not_found"
	CodeGoalLimitExceeded            = "goal_limit_exceeded"
	CodeGoalInvalidTitle             = "goal_invalid_title"
	CodeGoalInvalidAchievementType   = "goal_invalid_achievement_type"
	CodeGoalInvalidAchievementParams = "goal_invalid_achievement_params"
	CodeGoalInvalidAttributes        = "goal_invalid_attributes"
	CodeGoalInvalidGaugeStart        = "goal_invalid_gauge_start"
	CodeInvalidGoalInput             = "invalid_goal_input"
	CodeGoalInvalidOrder             = "goal_invalid_order"
	CodeGoalGroupNotFound            = "goal_group_not_found"
	CodeGoalGroupLimitExceeded       = "goal_group_limit_exceeded"
	CodeGoalGroupInvalidName         = "goal_group_invalid_name"
	CodeGoalGroupConflict            = "goal_group_conflict"
	CodeGoalGroupInvalidOrder        = "goal_group_invalid_order"

	// 保存済みフィルタ関連エラー
	CodeRecordFilterNotFound      = "record_filter_not_found"
	CodeRecordFilterLimitExceeded = "record_filter_limit_exceeded"
	CodeInvalidRecordFilterInput  = "invalid_record_filter_input"
	CodeInvalidRecordFilterID     = "invalid_record_filter_id"

	// お気に入り楽曲関連エラー
	CodeFavoriteSongLimitExceeded = "favorite_song_limit_exceeded"

	// フレンド関連エラー
	CodeFriendshipLimitExceeded          = "friendship_limit_exceeded"
	CodeFriendshipConflict               = "friendship_conflict"
	CodeFriendRequestNotFound            = "friend_request_not_found"
	CodeFriendNotFound                   = "friend_not_found"
	CodeFriendScoreComparisonUnavailable = "friend_score_comparison_unavailable"

	// X アカウント連携関連エラー
	CodeXAccountNotLinked   = "x_account_not_linked"
	CodeInvalidXCredentials = "invalid_x_credentials" // #nosec G101 -- 公開APIのエラーコードであり認証情報ではありません。
	CodeXAPIUnavailable     = "x_api_unavailable"

	// バージョン管理関連エラー
	CodeInvalidVersionInput = "invalid_version_input"
	CodeVersionNotFound     = "version_not_found"
	CodeVersionNameConflict = "version_name_conflict"
	CodeVersionNotLatest    = "version_not_latest"
	CodeVersionInUse        = "version_in_use"

	// 楽曲バッチ関連エラー
	CodeSongBatchAlreadyRunning = "song_batch_already_running"
	CodeSongBatchJobNotFound    = "song_batch_job_not_found"
	CodeInvalidSongBatchJobID   = "invalid_song_batch_job_id"
	CodeInvalidSongBatchMode    = "invalid_song_batch_mode"

	// 楽曲バッチのデータソース設定関連エラー
	CodeSongBatchDatasourceNotFound         = "song_batch_datasource_not_found"
	CodeInvalidSongBatchDatasourceLocation  = "invalid_song_batch_datasource_location"
	CodeSongBatchDatasourceCannotBeDisabled = "song_batch_datasource_cannot_be_disabled"

	// 譜面統計バッチ関連エラー
	CodeChartStatsBatchAlreadyRunning = "chart_stats_batch_already_running"
	CodeChartStatsBatchJobNotFound    = "chart_stats_batch_job_not_found"
	CodeInvalidChartStatsBatchJobID   = "invalid_chart_stats_batch_job_id"

	// プレイヤーデータ再計算バッチ関連エラー
	CodePlayerDataBatchAlreadyRunning = "player_data_batch_already_running"
	CodePlayerDataBatchJobNotFound    = "player_data_batch_job_not_found"
	CodeInvalidPlayerDataBatchJobID   = "invalid_player_data_batch_job_id"
)
