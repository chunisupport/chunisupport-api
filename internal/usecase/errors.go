package usecase

import "errors"

var (
	ErrInvalidDifficulty            = errors.New("invalid difficulty")
	ErrInvalidRatingBand            = errors.New("invalid rating band")
	ErrInvalidBestSlotRankingCursor = errors.New("invalid best-slot ranking cursor")
	ErrChartNotFound                = errors.New("chart not found")
	ErrInvalidSongInput             = errors.New("invalid song input")
	ErrInvalidWorldsendInput        = errors.New("invalid worldsend input")
	ErrInvalidHonorInput            = errors.New("invalid honor input")
	ErrInvalidVersionInput          = errors.New("invalid version input")
	ErrVersionNotLatest             = errors.New("version not latest")
	ErrVersionInUse                 = errors.New("version in use")
	// ErrInvalidAppAnnouncementInput は管理画面から登録するお知らせの内容が不正な場合に返します。
	ErrInvalidAppAnnouncementInput = errors.New("invalid app announcement input")
	// ErrInvalidSongReportInput は楽曲・譜面データの報告の内容が不正な場合に返します。
	ErrInvalidSongReportInput = errors.New("invalid song report input")

	ErrAdminRequired = errors.New("admin permission required")
	// ErrInvalidUserListPage はユーザー一覧の page から計算する OFFSET が int に収まらない場合に返します。
	// そのまま乗算すると負の OFFSET になり、DBへ不正なページングが渡ります。
	ErrInvalidUserListPage = errors.New("invalid user list page")
	// ErrCannotDeleteSelf は管理者がユーザー削除APIで自分自身を削除しようとした場合に返します。
	// 本人の退会はアカウント削除APIで行います。
	ErrCannotDeleteSelf = errors.New("cannot delete own account via admin user deletion")
	// ErrLastAdminCannotDeleteAccount は最後のADMINが本人退会しようとした場合に返します。
	// 退会すると管理画面からの権限復旧ができなくなるため、先に別ユーザーをADMINにする必要があります。
	ErrLastAdminCannotDeleteAccount = errors.New("last admin cannot delete own account")
	// ErrMaintenanceMode はメンテナンス中にスタッフ以外の利用を拒否した場合に返します。
	ErrMaintenanceMode = errors.New("maintenance mode")
	// ErrInvalidMaintenanceComment はメンテナンスコメントが公開仕様を満たさない場合に返します。
	ErrInvalidMaintenanceComment = errors.New("invalid maintenance comment")
	// ErrInvalidMaintenanceSchedule はメンテナンスの開始予約日時が現在以前の場合に返します。
	ErrInvalidMaintenanceSchedule = errors.New("invalid maintenance schedule")
	// ErrMaintenanceAlreadyStarted はメンテナンス中に開始を予約しようとした場合に返します。
	ErrMaintenanceAlreadyStarted = errors.New("maintenance already started")
	// ErrNoPendingMaintenanceSchedule は開始前のメンテナンス予約がない状態で取り消そうとした場合に返します。
	ErrNoPendingMaintenanceSchedule = errors.New("no pending maintenance schedule")
	// ErrChartConstantResearchUnavailable は送信先URLが未設定の環境で譜面定数調査の送信を有効にしようとした場合に返します。
	ErrChartConstantResearchUnavailable = errors.New("chart constant research is unavailable")

	ErrRecordFilterNotFound      = errors.New("record filter not found")
	ErrRecordFilterLimitExceeded = errors.New("record filter limit exceeded")
	ErrInvalidRecordFilterInput  = errors.New("invalid record filter input")
	ErrInvalidRecordFilterID     = errors.New("invalid record filter id")

	ErrPlayerFavoriteSongLimitExceeded = errors.New("player favorite song limit exceeded")
	ErrPlayerLatestUpdateNotFound      = errors.New("player latest update not found")

	// ErrFriendNotFound は承認済み双方向フレンドではない比較対象を、存在有無と区別せず拒否する場合に返します。
	ErrFriendNotFound = errors.New("friend not found")
	// ErrFriendScoreComparisonUnavailable は承認済みフレンド関係の確認後、自分または相手がプレイヤー未連携の場合に返します。
	ErrFriendScoreComparisonUnavailable = errors.New("friend score comparison unavailable")
)
