package repository

import "errors"

// リポジトリ層の共通エラー定義
// infraからusecaseへの依存を避けるため、ドメイン関連エラーはここで定義します。
var (
	// ErrUserNotFound はユーザーが見つからなかった場合に返されるエラーです。
	ErrUserNotFound = errors.New("user not found")

	// ErrUserConflict はユーザー更新時の前提条件が一致しなかった場合に返されるエラーです。
	ErrUserConflict = errors.New("user conflict")

	// ErrPlayerNotFound はプレイヤーが見つからなかった場合に返されるエラーです。
	ErrPlayerNotFound = errors.New("player not found")

	// ErrAPITokenNotFound はAPIトークンが見つからなかった場合に返されるエラーです。
	ErrAPITokenNotFound = errors.New("api token not found")

	// ErrAPITokenConflict は同一ユーザー内でAPIトークン名が重複した場合に返されます。
	ErrAPITokenConflict = errors.New("api token conflict")

	// ErrGoalNotFound は目標が見つからなかった場合に返されるエラーです。
	ErrGoalNotFound = errors.New("goal not found")

	// ErrGoalOrderInconsistent は保存対象の目標順集約と永続化済み目標の集合が一致しない場合に返されます。
	ErrGoalOrderInconsistent = errors.New("goal order is inconsistent")

	ErrGoalGroupNotFound          = errors.New("goal group not found")
	ErrGoalGroupConflict          = errors.New("goal group conflict")
	ErrGoalGroupOrderInconsistent = errors.New("goal group order is inconsistent")

	// ErrRecordFilterNotFound は譜面フィルタが見つからなかった場合に返されるエラーです。
	ErrRecordFilterNotFound = errors.New("record filter not found")

	// ErrHonorNotFound は称号が見つからなかった場合に返されるエラーです。
	ErrHonorNotFound = errors.New("honor not found")

	// ErrHonorConflict は称号の一意制約または参照制約により操作できない場合に返されるエラーです。
	ErrHonorConflict = errors.New("honor conflict")

	// ErrAppAnnouncementNotFound はお知らせが見つからなかった場合に返されるエラーです。
	ErrAppAnnouncementNotFound = errors.New("app announcement not found")

	// ErrSongReportNotFound は未処理の報告が見つからなかった場合に返されるエラーです。
	ErrSongReportNotFound = errors.New("song report not found")

	// ErrVersionNotFound はバージョンが見つからなかった場合に返されるエラーです。
	ErrVersionNotFound = errors.New("version not found")

	// ErrVersionConflict はバージョン名が重複した場合に返されるエラーです。
	ErrVersionConflict = errors.New("version conflict")

	// ErrSongNotFound は楽曲が見つからなかった場合に返されるエラーです。
	ErrSongNotFound = errors.New("song not found")

	// ErrCourseNotFound はコースが見つからない場合に返されるエラーです。
	ErrCourseNotFound = errors.New("course not found")
	// ErrInvalidCourseTracks はコース構成が楽曲・ジャンルマスタと整合しない場合に返します。
	ErrInvalidCourseTracks = errors.New("invalid course tracks")

	// ErrCourseClassNotFound はコースクラスが見つからない場合に返されるエラーです。
	ErrCourseClassNotFound = errors.New("course class not found")

	// ErrDuplicateDisplayID はリクエスト内に重複したdisplay_idが含まれる場合に返されるエラーです。
	ErrDuplicateDisplayID = errors.New("duplicate display_id")

	// ErrFirebaseUIDAlreadyLinked は Firebase UID が他ユーザーへ既に紐付いている場合に返されるエラーです。
	ErrFirebaseUIDAlreadyLinked = errors.New("firebase uid already linked")

	// ErrDuplicateUsername はユーザー名が既に使用されている場合に返されるエラーです。
	// 事前チェックをすり抜けた競合状態でのINSERT失敗時に使用します。
	ErrDuplicateUsername = errors.New("username already taken")

	// ErrTemporaryPlayerDataNotFound は一時プレイヤーデータが見つからない場合に返されるエラーです。
	ErrTemporaryPlayerDataNotFound = errors.New("temporary player data not found")

	// ErrTemporaryPlayerDataInUse は一時プレイヤーデータが別のリクエストで確定処理中の場合に返されるエラーです。
	ErrTemporaryPlayerDataInUse = errors.New("temporary player data in use")

	// ErrPlayerLatestUpdateNotFound はプレイヤーの最新登録結果が見つからない場合に返されるエラーです。
	ErrPlayerLatestUpdateNotFound = errors.New("player latest update not found")

	// ErrTemporaryPlayerDataPerIPLimitExceeded はIP単位の一時データ上限を超えた場合に返されるエラーです。
	ErrTemporaryPlayerDataPerIPLimitExceeded = errors.New("temporary player data per ip limit exceeded")

	// ErrTemporaryPlayerDataTotalSizeLimitExceeded は一時データ総量の上限を超えた場合に返されるエラーです。
	ErrTemporaryPlayerDataTotalSizeLimitExceeded = errors.New("temporary player data total size limit exceeded")

	// ErrDuplicateOfficialIdx は official_idx が既に使用されている場合に返されるエラーです。
	ErrDuplicateOfficialIdx = errors.New("official_idx already exists")

	// ErrUltimaInUse は削除対象の ULTIMA 譜面が参照されている場合に返されます。
	ErrUltimaInUse = errors.New("ULTIMA chart is in use")

	// ErrRepositoryOperationFailed はリポジトリ操作が永続化層の事情で失敗した場合に返されるエラーです。
	ErrRepositoryOperationFailed = errors.New("repository operation failed")

	// ErrScoreHistoryTimestampConflict は同一譜面・同一秒の履歴が既に存在する場合に返されます。
	ErrScoreHistoryTimestampConflict = errors.New("score history timestamp conflict")

	// ErrPlayerMetricHistoryTimestampConflict は同一プレイヤー・同一秒の公式指標履歴が既に存在する場合に返されます。
	ErrPlayerMetricHistoryTimestampConflict = errors.New("player metric history timestamp conflict")

	// ErrSystemMaintenanceNotFound はメンテナンス状態の単一行が存在しない場合に返されます。
	ErrSystemMaintenanceNotFound = errors.New("system maintenance not found")
	// ErrChartConstantResearchSettingNotFound は譜面定数調査の送信設定の単一行が存在しない場合に返されます。
	ErrChartConstantResearchSettingNotFound = errors.New("chart constant research setting not found")
	// ErrSongBatchScheduleSettingNotFound は楽曲バッチの定期実行設定の単一行が存在しない場合に返されます。
	ErrSongBatchScheduleSettingNotFound = errors.New("song batch schedule setting not found")
	// ErrSongBatchDatasourceNotFound は楽曲バッチのデータソース設定の行が存在しない場合に返されます。
	ErrSongBatchDatasourceNotFound = errors.New("song batch datasource not found")
	// ErrSongBatchDatasourceCorrupted は保存済みのデータソース設定を復元できない場合に返されます。
	// 手動SQLなどによるDB側の異常のため、入力値の検証エラーとは区別します。
	ErrSongBatchDatasourceCorrupted = errors.New("song batch datasource is corrupted")

	// ErrSongBatchJobNotFound は楽曲バッチジョブが見つからない場合に返されます。
	ErrSongBatchJobNotFound = errors.New("song batch job not found")

	// ErrChartStatsBatchJobNotFound は譜面統計バッチジョブが見つからない場合に返されます。
	ErrChartStatsBatchJobNotFound = errors.New("chart stats batch job not found")

	// ErrPlayerDataBatchJobNotFound はプレイヤーデータ再計算バッチジョブが見つからない場合に返されます。
	ErrPlayerDataBatchJobNotFound = errors.New("player data batch job not found")
)
