package entity

import (
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
)

// BatchJobErrorMessageMaxLength は保存する失敗・中断の理由の最大文字数です。
// DBエラー全文で行が肥大化しないよう、管理画面で状況を把握できる長さに制限します。
const BatchJobErrorMessageMaxLength = 1000

var (
	// ErrInvalidBatchJob はバッチジョブの不変条件を満たさないことを表します。
	ErrInvalidBatchJob = errors.New("invalid batch job")
	// ErrBatchJobAlreadyFinished は終了済みのジョブを再度終了しようとしたことを表します。
	ErrBatchJobAlreadyFinished = errors.New("batch job already finished")
)

// BatchJobStatus はバッチジョブの状態です。
// 失敗・中断の時点でどこまでの更新が確定済みかはバッチごとに異なるため、各バッチの文書に記載します。
type BatchJobStatus string

const (
	// BatchJobStatusRunning は実行中です。
	BatchJobStatusRunning BatchJobStatus = "RUNNING"
	// BatchJobStatusSucceeded は処理を完了したことを表します。
	BatchJobStatusSucceeded BatchJobStatus = "SUCCEEDED"
	// BatchJobStatusFailed は処理を完了できなかったことを表します。
	BatchJobStatusFailed BatchJobStatus = "FAILED"
	// BatchJobStatusInterrupted はプロセス停止などで処理が中断されたことを表します。
	BatchJobStatusInterrupted BatchJobStatus = "INTERRUPTED"
)

func (s BatchJobStatus) isValid() bool {
	switch s {
	case BatchJobStatusRunning, BatchJobStatusSucceeded, BatchJobStatusFailed, BatchJobStatusInterrupted:
		return true
	default:
		return false
	}
}

// BatchJobTrigger はバッチジョブの起動元です。
type BatchJobTrigger string

const (
	// BatchJobTriggerCLI は cron などから CLI で起動したことを表します。
	BatchJobTriggerCLI BatchJobTrigger = "CLI"
	// BatchJobTriggerAdmin は管理画面から起動したことを表します。
	BatchJobTriggerAdmin BatchJobTrigger = "ADMIN"
)

func (t BatchJobTrigger) isValid() bool {
	return t == BatchJobTriggerCLI || t == BatchJobTriggerAdmin
}

// BatchJobRequester は管理画面からジョブを起動したユーザーです。
type BatchJobRequester struct {
	UserID   int
	Username username.UserName
}

// BatchJob は実行条件を取らないバッチ（譜面統計バッチ・プレイヤーデータ再計算バッチ）1回分の実行を表す集約です。
// 実行条件以外の状態遷移はバッチの種類によらず同じため、1つの集約を共有し、種類ごとに別のテーブルへ保存します。
type BatchJob struct {
	id           uuid.UUID
	trigger      BatchJobTrigger
	requester    *BatchJobRequester
	status       BatchJobStatus
	startedAt    time.Time
	finishedAt   *time.Time
	errorMessage string
}

// StartBatchJobFromCLI は CLI から起動した実行中のジョブを生成します。
func StartBatchJobFromCLI(id uuid.UUID, startedAt time.Time) *BatchJob {
	return &BatchJob{
		id:        id,
		trigger:   BatchJobTriggerCLI,
		status:    BatchJobStatusRunning,
		startedAt: startedAt,
	}
}

// StartBatchJobFromAdmin は管理画面から起動した実行中のジョブを生成します。
func StartBatchJobFromAdmin(id uuid.UUID, requester BatchJobRequester, startedAt time.Time) *BatchJob {
	return &BatchJob{
		id:        id,
		trigger:   BatchJobTriggerAdmin,
		requester: &requester,
		status:    BatchJobStatusRunning,
		startedAt: startedAt,
	}
}

// ReconstructBatchJob は永続化済みデータから不変条件を満たすジョブを復元します。
// 要求者のユーザーが削除された場合、管理画面ジョブでも requester は nil になります。
func ReconstructBatchJob(
	id uuid.UUID,
	trigger BatchJobTrigger,
	requester *BatchJobRequester,
	status BatchJobStatus,
	startedAt time.Time,
	finishedAt *time.Time,
	errorMessage string,
) (*BatchJob, error) {
	if !trigger.isValid() || !status.isValid() {
		return nil, ErrInvalidBatchJob
	}
	if (status == BatchJobStatusRunning) != (finishedAt == nil) {
		return nil, ErrInvalidBatchJob
	}
	return &BatchJob{
		id:           id,
		trigger:      trigger,
		requester:    requester,
		status:       status,
		startedAt:    startedAt,
		finishedAt:   finishedAt,
		errorMessage: errorMessage,
	}, nil
}

// ID はジョブIDを返します。
func (j *BatchJob) ID() uuid.UUID { return j.id }

// Trigger は起動元を返します。
func (j *BatchJob) Trigger() BatchJobTrigger { return j.trigger }

// Requester は管理画面から起動したユーザーを返します。CLI 起動や要求者削除後は nil です。
func (j *BatchJob) Requester() *BatchJobRequester { return j.requester }

// Status は状態を返します。
func (j *BatchJob) Status() BatchJobStatus { return j.status }

// StartedAt は開始日時を返します。
func (j *BatchJob) StartedAt() time.Time { return j.startedAt }

// FinishedAt は終了日時を返します。実行中は nil です。
func (j *BatchJob) FinishedAt() *time.Time { return j.finishedAt }

// ErrorMessage は失敗・中断の理由を返します。成功・実行中、および理由なしで中断扱いにしたジョブでは空文字です。
func (j *BatchJob) ErrorMessage() string { return j.errorMessage }

// IsRunning は実行中かどうかを返します。
func (j *BatchJob) IsRunning() bool { return j.status == BatchJobStatusRunning }

// Complete は処理の完了を記録します。
func (j *BatchJob) Complete(finishedAt time.Time) error {
	return j.finish(BatchJobStatusSucceeded, "", finishedAt)
}

// Fail は処理の失敗を記録します。失敗理由は上限文字数で切り詰めます。
func (j *BatchJob) Fail(message string, finishedAt time.Time) error {
	message = normalizeBatchJobMessage(message)
	if message == "" {
		return ErrInvalidBatchJob
	}
	return j.finish(BatchJobStatusFailed, message, finishedAt)
}

// Interrupt は処理の中断を記録します。
// キャンセルと同時に別のエラーが起きた場合も原因を追えるよう、実行が返したエラーを理由として残します。
// 取り残されたジョブを後から中断扱いにする場合は理由が分からないため、空文字を渡します。
func (j *BatchJob) Interrupt(message string, finishedAt time.Time) error {
	return j.finish(BatchJobStatusInterrupted, normalizeBatchJobMessage(message), finishedAt)
}

// normalizeBatchJobMessage は理由の前後の空白を除き、上限文字数で切り詰めます。
func normalizeBatchJobMessage(message string) string {
	message = strings.TrimSpace(message)
	if runes := []rune(message); len(runes) > BatchJobErrorMessageMaxLength {
		message = string(runes[:BatchJobErrorMessageMaxLength])
	}
	return message
}

func (j *BatchJob) finish(status BatchJobStatus, message string, finishedAt time.Time) error {
	if !j.IsRunning() {
		return ErrBatchJobAlreadyFinished
	}
	j.status = status
	j.errorMessage = message
	j.finishedAt = &finishedAt
	return nil
}
