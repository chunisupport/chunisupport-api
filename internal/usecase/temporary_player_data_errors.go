package usecase

import "errors"

var (
	ErrTemporaryPlayerDataNotFound = errors.New("temporary player data not found")
	// ErrTemporaryPlayerDataInProgress は同じトークンの確定処理が実行中であることを表します。
	ErrTemporaryPlayerDataInProgress = errors.New("temporary player data commit in progress")
	ErrTempDataPerIPLimitExceeded    = errors.New("temporary player data per ip limit exceeded")
	ErrTempDataCapacityExceeded      = errors.New("temporary player data capacity exceeded")
	ErrTempDataPayloadInvalidJSON    = errors.New("temporary player data payload is invalid json")
	ErrUnauthorizedOperation         = errors.New("unauthorized operation")
	// ErrTemporaryPlayerDataConfirmationRequired は、送信元が一時登録時と異なるため本人の確認が必要なことを表します。
	ErrTemporaryPlayerDataConfirmationRequired = errors.New("temporary player data confirmation required")
)

// TemporaryPlayerDataConfirmationRequiredError は、確認画面に表示する公式プロフィールを伴う確認要求です。
// errors.Is で ErrTemporaryPlayerDataConfirmationRequired と判定できます。
type TemporaryPlayerDataConfirmationRequiredError struct {
	Profile *TemporaryPlayerDataProfile
}

func (e *TemporaryPlayerDataConfirmationRequiredError) Error() string {
	return ErrTemporaryPlayerDataConfirmationRequired.Error()
}

func (e *TemporaryPlayerDataConfirmationRequiredError) Unwrap() error {
	return ErrTemporaryPlayerDataConfirmationRequired
}
