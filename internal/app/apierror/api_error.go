package apierror

import (
	"fmt"
	"net/http"
)

// APIError はAPIエラーレスポンスを表す構造体
// クライアントにはCodeのみを返し、詳細はサーバーログに記録する
type APIError struct {
	Code       string
	HTTPStatus int
	Internal   error // 詳細をクライアントへ漏らさないため、ログにだけ使用します。
}

// Error はerrorインターフェースを実装
func (e *APIError) Error() string {
	if e.Internal != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.Internal)
	}
	return e.Code
}

// Unwrap は内部エラーを返す（errors.Unwrap対応）
func (e *APIError) Unwrap() error {
	return e.Internal
}

// Is はコードが同じAPIErrorに一致させる（errors.Is対応）
// WithInternal は新しいインスタンスを返すため、原因エラーを保持したまま定義済みエラーで判定できるようにする。
func (e *APIError) Is(target error) bool {
	t, ok := target.(*APIError)
	return ok && e.Code == t.Code
}

// WithInternal は内部エラーを設定した新しいAPIErrorを返す
func (e *APIError) WithInternal(err error) *APIError {
	return &APIError{
		Code:       e.Code,
		HTTPStatus: e.HTTPStatus,
		Internal:   err,
	}
}

// New は新しいAPIErrorを生成する
func New(code string, httpStatus int) *APIError {
	return &APIError{
		Code:       code,
		HTTPStatus: httpStatus,
	}
}

// NewWithInternal は内部エラー付きのAPIErrorを生成する
func NewWithInternal(code string, httpStatus int, internal error) *APIError {
	return &APIError{
		Code:       code,
		HTTPStatus: httpStatus,
		Internal:   internal,
	}
}

// 事前定義済みAPIエラー（よく使うものを定義）
var (
	// 汎用エラー
	ErrBadRequest    = New(CodeBadRequest, http.StatusBadRequest)
	ErrInternalError = New(CodeInternalError, http.StatusInternalServerError)

	// 認証・認可エラー
	ErrUnauthorized             = New(CodeUnauthorized, http.StatusUnauthorized)
	ErrInvalidCredentials       = New(CodeInvalidCredentials, http.StatusUnauthorized)
	ErrInvalidToken             = New(CodeInvalidToken, http.StatusUnauthorized)
	ErrInvalidTurnstileToken    = New(CodeInvalidTurnstileToken, http.StatusUnauthorized)
	ErrTokenExpired             = New(CodeTokenExpired, http.StatusUnauthorized)
	ErrMissingToken             = New(CodeMissingToken, http.StatusUnauthorized)
	ErrForbidden                = New(CodeForbidden, http.StatusForbidden)
	ErrFirebaseUIDAlreadyLinked = New(CodeFirebaseUIDAlreadyLinked, http.StatusConflict)
	ErrRecentSignInRequired     = New(CodeRecentSignInRequired, http.StatusUnauthorized)
	ErrFirebaseAccountUnchanged = New(CodeFirebaseAccountUnchanged, http.StatusBadRequest)

	// ユーザー関連エラー
	ErrRegistrationFailed = New(CodeRegistrationFailed, http.StatusBadRequest)
	ErrUserNotFound       = New(CodeUserNotFound, http.StatusNotFound)
	ErrOperationFailed    = New(CodeOperationFailed, http.StatusBadRequest)
	// ErrLastAdminCannotDeleteAccount は最後のADMINの本人退会を、現在の状態と競合する操作として409で返します。
	ErrLastAdminCannotDeleteAccount = New(CodeLastAdminCannotDeleteAccount, http.StatusConflict)

	// プレイヤー関連エラー
	ErrPlayerNotLinked             = New(CodePlayerNotLinked, http.StatusNotFound)
	ErrPlayerNotFound              = New(CodePlayerNotFound, http.StatusNotFound)
	ErrPlayerMetricHistoryNotFound = New(CodePlayerMetricHistoryNotFound, http.StatusNotFound)

	ErrDataTransferPlayerNotFound      = New(CodeDataTransferPlayerNotFound, http.StatusBadRequest)
	ErrDataTransferInvalidFile         = New(CodeDataTransferInvalidFile, http.StatusBadRequest)
	ErrDataTransferInvalidSignature    = New(CodeDataTransferInvalidSignature, http.StatusBadRequest)
	ErrDataTransferUnsupportedSchema   = New(CodeDataTransferUnsupportedSchema, http.StatusBadRequest)
	ErrDataTransferInvalidData         = New(CodeDataTransferInvalidData, http.StatusBadRequest)
	ErrDataTransferUnresolvedReference = New(CodeDataTransferUnresolvedReference, http.StatusBadRequest)
	ErrDataTransferDestinationNotEmpty = New(CodeDataTransferDestinationNotEmpty, http.StatusConflict)

	ErrChunirecUserNotFound  = New(CodeChunirecUserNotFound, http.StatusNotFound)
	ErrChunirecUserProtected = New(CodeChunirecUserProtected, http.StatusForbidden)
	ErrChunirecScoreHigher   = New(CodeChunirecScoreHigher, http.StatusConflict)

	// 楽曲・譜面関連エラー
	ErrSongNotFound                      = New(CodeSongNotFound, http.StatusNotFound)
	ErrChartNotFound                     = New(CodeChartNotFound, http.StatusNotFound)
	ErrChartConstantOutOfLevel           = New(CodeChartConstantOutOfLevel, http.StatusUnprocessableEntity)
	ErrInvalidDifficulty                 = New(CodeInvalidDifficulty, http.StatusBadRequest)
	ErrUltimaAlreadyExists               = New(CodeUltimaAlreadyExists, http.StatusConflict)
	ErrUltimaInUse                       = New(CodeUltimaInUse, http.StatusConflict)
	ErrDuplicateOfficialIdx              = New(CodeDuplicateOfficialIdx, http.StatusConflict)
	ErrScoreHistoryNotFound              = New(CodeScoreHistoryNotFound, http.StatusNotFound)
	ErrScoreHistoryUnsupportedDifficulty = New(CodeScoreHistoryUnsupportedDifficulty, http.StatusBadRequest)

	// データ関連エラー
	ErrValidationFailed           = New(CodeValidationFailed, http.StatusUnprocessableEntity)
	ErrValidationFailedBadRequest = New(CodeValidationFailed, http.StatusBadRequest)
	ErrResourceNotFound           = New(CodeResourceNotFound, http.StatusBadRequest)
	ErrConflict                   = New(CodeConflict, http.StatusConflict)
	ErrAPITokenNotFound           = New(CodeAPITokenNotFound, http.StatusNotFound)
	ErrAPITokenLimitExceeded      = New(CodeAPITokenLimitExceeded, http.StatusBadRequest)
	ErrAPITokenNameConflict       = New(CodeAPITokenNameConflict, http.StatusConflict)
	ErrInvalidAPITokenName        = New(CodeInvalidAPITokenName, http.StatusBadRequest)
	ErrInvalidAPITokenID          = New(CodeInvalidAPITokenID, http.StatusBadRequest)
	ErrInvalidAPITokenPermission  = New(CodeInvalidAPITokenPermission, http.StatusBadRequest)
	ErrPayloadTooLarge            = New(CodePayloadTooLarge, http.StatusRequestEntityTooLarge)
	ErrUnsupportedMedia           = New(CodeUnsupportedMedia, http.StatusUnsupportedMediaType)
	ErrMethodNotAllowed           = New(CodeMethodNotAllowed, http.StatusMethodNotAllowed)
	ErrNotFound                   = New(CodeNotFound, http.StatusNotFound)
	ErrTooManyRequests            = New(CodeTooManyRequests, http.StatusTooManyRequests)
	ErrServiceUnavailable         = New(CodeServiceUnavailable, http.StatusServiceUnavailable)
	ErrMaintenanceMode            = New(CodeMaintenanceMode, http.StatusServiceUnavailable)

	// 入力バリデーション詳細エラー
	ErrCommentTooLong       = New(CodeCommentTooLong, http.StatusBadRequest)
	ErrCommentInvalidChar   = New(CodeCommentInvalidChar, http.StatusBadRequest)
	ErrCommentInappropriate = New(CodeCommentInappropriate, http.StatusBadRequest)
	// ErrCommentModerationUnavailable は判定できないコメントを保存しない方針のため、外部APIの障害として 502 を返します。
	ErrCommentModerationUnavailable = New(CodeCommentModerationUnavailable, http.StatusBadGateway)

	ErrUsernameEmpty       = New(CodeUsernameEmpty, http.StatusBadRequest)
	ErrUsernameTooShort    = New(CodeUsernameTooShort, http.StatusBadRequest)
	ErrUsernameTooLong     = New(CodeUsernameTooLong, http.StatusBadRequest)
	ErrUsernameInvalidChar = New(CodeUsernameInvalidChar, http.StatusBadRequest)
	ErrUsernameForbidden   = New(CodeUsernameForbidden, http.StatusUnprocessableEntity)
	ErrUsernameTaken       = New(CodeUsernameTaken, http.StatusConflict)

	ErrGoalNotFound                 = New(CodeGoalNotFound, http.StatusNotFound)
	ErrGoalLimitExceeded            = New(CodeGoalLimitExceeded, http.StatusBadRequest)
	ErrGoalInvalidTitle             = New(CodeGoalInvalidTitle, http.StatusBadRequest)
	ErrGoalInvalidAchievementType   = New(CodeGoalInvalidAchievementType, http.StatusBadRequest)
	ErrGoalInvalidAchievementParams = New(CodeGoalInvalidAchievementParams, http.StatusBadRequest)
	ErrGoalInvalidAttributes        = New(CodeGoalInvalidAttributes, http.StatusBadRequest)
	ErrGoalInvalidGaugeStart        = New(CodeGoalInvalidGaugeStart, http.StatusBadRequest)
	ErrInvalidGoalInput             = New(CodeInvalidGoalInput, http.StatusBadRequest)
	ErrGoalInvalidOrder             = New(CodeGoalInvalidOrder, http.StatusBadRequest)
	ErrGoalGroupNotFound            = New(CodeGoalGroupNotFound, http.StatusNotFound)
	ErrGoalGroupLimitExceeded       = New(CodeGoalGroupLimitExceeded, http.StatusBadRequest)
	ErrGoalGroupInvalidName         = New(CodeGoalGroupInvalidName, http.StatusBadRequest)
	ErrGoalGroupConflict            = New(CodeGoalGroupConflict, http.StatusConflict)
	ErrGoalGroupInvalidOrder        = New(CodeGoalGroupInvalidOrder, http.StatusBadRequest)

	ErrRecordFilterNotFound      = New(CodeRecordFilterNotFound, http.StatusNotFound)
	ErrRecordFilterLimitExceeded = New(CodeRecordFilterLimitExceeded, http.StatusBadRequest)
	ErrInvalidRecordFilterInput  = New(CodeInvalidRecordFilterInput, http.StatusBadRequest)
	ErrInvalidRecordFilterID     = New(CodeInvalidRecordFilterID, http.StatusBadRequest)

	ErrFavoriteSongLimitExceeded = New(CodeFavoriteSongLimitExceeded, http.StatusBadRequest)

	ErrFriendshipLimitExceeded          = New(CodeFriendshipLimitExceeded, http.StatusBadRequest)
	ErrFriendshipConflict               = New(CodeFriendshipConflict, http.StatusConflict)
	ErrFriendRequestNotFound            = New(CodeFriendRequestNotFound, http.StatusNotFound)
	ErrFriendNotFound                   = New(CodeFriendNotFound, http.StatusNotFound)
	ErrFriendScoreComparisonUnavailable = New(CodeFriendScoreComparisonUnavailable, http.StatusConflict)

	ErrXAccountNotLinked = New(CodeXAccountNotLinked, http.StatusConflict)
	// ErrInvalidXCredentials は X のトークンの問題であり ChuniSupport のセッションは有効なため、401 ではなく 400 を返します。
	ErrInvalidXCredentials = New(CodeInvalidXCredentials, http.StatusBadRequest)
	ErrXAPIUnavailable     = New(CodeXAPIUnavailable, http.StatusBadGateway)

	ErrInvalidVersionInput = New(CodeInvalidVersionInput, http.StatusUnprocessableEntity)
	ErrVersionNotFound     = New(CodeVersionNotFound, http.StatusNotFound)
	ErrVersionNameConflict = New(CodeVersionNameConflict, http.StatusConflict)
	ErrVersionNotLatest    = New(CodeVersionNotLatest, http.StatusConflict)
	ErrVersionInUse        = New(CodeVersionInUse, http.StatusConflict)

	ErrSongBatchAlreadyRunning = New(CodeSongBatchAlreadyRunning, http.StatusConflict)
	ErrSongBatchJobNotFound    = New(CodeSongBatchJobNotFound, http.StatusNotFound)
	ErrInvalidSongBatchJobID   = New(CodeInvalidSongBatchJobID, http.StatusBadRequest)
	ErrInvalidSongBatchMode    = New(CodeInvalidSongBatchMode, http.StatusBadRequest)

	ErrSongBatchDatasourceNotFound         = New(CodeSongBatchDatasourceNotFound, http.StatusNotFound)
	ErrInvalidSongBatchDatasourceLocation  = New(CodeInvalidSongBatchDatasourceLocation, http.StatusBadRequest)
	ErrSongBatchDatasourceCannotBeDisabled = New(CodeSongBatchDatasourceCannotBeDisabled, http.StatusBadRequest)

	ErrChartStatsBatchAlreadyRunning = New(CodeChartStatsBatchAlreadyRunning, http.StatusConflict)
	ErrChartStatsBatchJobNotFound    = New(CodeChartStatsBatchJobNotFound, http.StatusNotFound)
	ErrInvalidChartStatsBatchJobID   = New(CodeInvalidChartStatsBatchJobID, http.StatusBadRequest)

	ErrPlayerDataBatchAlreadyRunning = New(CodePlayerDataBatchAlreadyRunning, http.StatusConflict)
	ErrPlayerDataBatchJobNotFound    = New(CodePlayerDataBatchJobNotFound, http.StatusNotFound)
	ErrInvalidPlayerDataBatchJobID   = New(CodeInvalidPlayerDataBatchJobID, http.StatusBadRequest)
)

// ErrorResponse はエラーレスポンスの構造体です
// クライアントにはエラーコードとステータスを返します
type ErrorResponse struct {
	Error struct {
		Status  int                     `json:"status"`
		Code    string                  `json:"code"`
		Message string                  `json:"message,omitempty"`
		Details []ValidationErrorDetail `json:"details,omitempty"`
	} `json:"error"`
}

// ValidationErrorDetail は入力バリデーション失敗時の詳細情報です。
// 入力フォーマットに関する情報のみを返し、認証成否などの機微情報は含めません。
type ValidationErrorDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}
