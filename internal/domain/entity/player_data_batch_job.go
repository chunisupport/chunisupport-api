package entity

import (
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/username"
)

// PlayerDataBatchJobErrorMessageMaxLength は保存する失敗・中断の理由の最大文字数です。
// DBエラー全文で行が肥大化しないよう、管理画面で状況を把握できる長さに制限します。
const PlayerDataBatchJobErrorMessageMaxLength = 1000

var (
	// ErrInvalidPlayerDataBatchJob はプレイヤーデータ再計算バッチジョブの不変条件を満たさないことを表します。
	ErrInvalidPlayerDataBatchJob = errors.New("invalid player data batch job")
	// ErrPlayerDataBatchJobAlreadyFinished は終了済みのジョブを再度終了しようとしたことを表します。
	ErrPlayerDataBatchJobAlreadyFinished = errors.New("player data batch job already finished")
)

// PlayerDataBatchJobStatus はプレイヤーデータ再計算バッチジョブの状態です。
type PlayerDataBatchJobStatus string

const (
	// PlayerDataBatchJobStatusRunning は実行中です。
	PlayerDataBatchJobStatusRunning PlayerDataBatchJobStatus = "RUNNING"
	// PlayerDataBatchJobStatusSucceeded は対象の全プレイヤーを再計算したことを表します。
	PlayerDataBatchJobStatusSucceeded PlayerDataBatchJobStatus = "SUCCEEDED"
	// PlayerDataBatchJobStatusFailed は処理を完了できなかったことを表します。
	// 再計算はプレイヤー単位のトランザクションのため、失敗前や失敗しなかったプレイヤーの更新は確定済みです。
	PlayerDataBatchJobStatusFailed PlayerDataBatchJobStatus = "FAILED"
	// PlayerDataBatchJobStatusInterrupted はプロセス停止などで処理が中断されたことを表します。
	// 中断までに処理したプレイヤーの更新は確定済みで、未処理のプレイヤーは次回の実行で再計算されます。
	PlayerDataBatchJobStatusInterrupted PlayerDataBatchJobStatus = "INTERRUPTED"
)

func (s PlayerDataBatchJobStatus) isValid() bool {
	switch s {
	case PlayerDataBatchJobStatusRunning, PlayerDataBatchJobStatusSucceeded, PlayerDataBatchJobStatusFailed, PlayerDataBatchJobStatusInterrupted:
		return true
	default:
		return false
	}
}

// PlayerDataBatchJobTrigger はプレイヤーデータ再計算バッチジョブの起動元です。
type PlayerDataBatchJobTrigger string

const (
	// PlayerDataBatchJobTriggerCLI は cron などから CLI で起動したことを表します。
	PlayerDataBatchJobTriggerCLI PlayerDataBatchJobTrigger = "CLI"
	// PlayerDataBatchJobTriggerAdmin は管理画面から起動したことを表します。
	PlayerDataBatchJobTriggerAdmin PlayerDataBatchJobTrigger = "ADMIN"
)

func (t PlayerDataBatchJobTrigger) isValid() bool {
	return t == PlayerDataBatchJobTriggerCLI || t == PlayerDataBatchJobTriggerAdmin
}

// PlayerDataBatchJobRequester は管理画面からジョブを起動したユーザーです。
type PlayerDataBatchJobRequester struct {
	UserID   int
	Username username.UserName
}

// PlayerDataBatchJob はプレイヤーデータ再計算バッチ1回分の実行を表す集約です。
type PlayerDataBatchJob struct {
	id           uuid.UUID
	trigger      PlayerDataBatchJobTrigger
	requester    *PlayerDataBatchJobRequester
	status       PlayerDataBatchJobStatus
	startedAt    time.Time
	finishedAt   *time.Time
	errorMessage string
}

// StartPlayerDataBatchJobFromCLI は CLI から起動した実行中のジョブを生成します。
func StartPlayerDataBatchJobFromCLI(id uuid.UUID, startedAt time.Time) *PlayerDataBatchJob {
	return &PlayerDataBatchJob{
		id:        id,
		trigger:   PlayerDataBatchJobTriggerCLI,
		status:    PlayerDataBatchJobStatusRunning,
		startedAt: startedAt,
	}
}

// StartPlayerDataBatchJobFromAdmin は管理画面から起動した実行中のジョブを生成します。
func StartPlayerDataBatchJobFromAdmin(id uuid.UUID, requester PlayerDataBatchJobRequester, startedAt time.Time) *PlayerDataBatchJob {
	return &PlayerDataBatchJob{
		id:        id,
		trigger:   PlayerDataBatchJobTriggerAdmin,
		requester: &requester,
		status:    PlayerDataBatchJobStatusRunning,
		startedAt: startedAt,
	}
}

// ReconstructPlayerDataBatchJob は永続化済みデータから不変条件を満たすジョブを復元します。
// 要求者のユーザーが削除された場合、管理画面ジョブでも requester は nil になります。
func ReconstructPlayerDataBatchJob(
	id uuid.UUID,
	trigger PlayerDataBatchJobTrigger,
	requester *PlayerDataBatchJobRequester,
	status PlayerDataBatchJobStatus,
	startedAt time.Time,
	finishedAt *time.Time,
	errorMessage string,
) (*PlayerDataBatchJob, error) {
	if !trigger.isValid() || !status.isValid() {
		return nil, ErrInvalidPlayerDataBatchJob
	}
	if (status == PlayerDataBatchJobStatusRunning) != (finishedAt == nil) {
		return nil, ErrInvalidPlayerDataBatchJob
	}
	return &PlayerDataBatchJob{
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
func (j *PlayerDataBatchJob) ID() uuid.UUID { return j.id }

// Trigger は起動元を返します。
func (j *PlayerDataBatchJob) Trigger() PlayerDataBatchJobTrigger { return j.trigger }

// Requester は管理画面から起動したユーザーを返します。CLI 起動や要求者削除後は nil です。
func (j *PlayerDataBatchJob) Requester() *PlayerDataBatchJobRequester { return j.requester }

// Status は状態を返します。
func (j *PlayerDataBatchJob) Status() PlayerDataBatchJobStatus { return j.status }

// StartedAt は開始日時を返します。
func (j *PlayerDataBatchJob) StartedAt() time.Time { return j.startedAt }

// FinishedAt は終了日時を返します。実行中は nil です。
func (j *PlayerDataBatchJob) FinishedAt() *time.Time { return j.finishedAt }

// ErrorMessage は失敗・中断の理由を返します。成功・実行中、および理由なしで中断扱いにしたジョブでは空文字です。
func (j *PlayerDataBatchJob) ErrorMessage() string { return j.errorMessage }

// IsRunning は実行中かどうかを返します。
func (j *PlayerDataBatchJob) IsRunning() bool { return j.status == PlayerDataBatchJobStatusRunning }

// Complete は処理の完了を記録します。
func (j *PlayerDataBatchJob) Complete(finishedAt time.Time) error {
	return j.finish(PlayerDataBatchJobStatusSucceeded, "", finishedAt)
}

// Fail は処理の失敗を記録します。失敗理由は上限文字数で切り詰めます。
func (j *PlayerDataBatchJob) Fail(message string, finishedAt time.Time) error {
	message = normalizePlayerDataBatchJobMessage(message)
	if message == "" {
		return ErrInvalidPlayerDataBatchJob
	}
	return j.finish(PlayerDataBatchJobStatusFailed, message, finishedAt)
}

// Interrupt は処理の中断を記録します。
// キャンセルと同時に別のエラーが起きた場合も原因を追えるよう、実行が返したエラーを理由として残します。
// 取り残されたジョブを後から中断扱いにする場合は理由が分からないため、空文字を渡します。
func (j *PlayerDataBatchJob) Interrupt(message string, finishedAt time.Time) error {
	return j.finish(PlayerDataBatchJobStatusInterrupted, normalizePlayerDataBatchJobMessage(message), finishedAt)
}

// normalizePlayerDataBatchJobMessage は理由の前後の空白を除き、上限文字数で切り詰めます。
func normalizePlayerDataBatchJobMessage(message string) string {
	message = strings.TrimSpace(message)
	if runes := []rune(message); len(runes) > PlayerDataBatchJobErrorMessageMaxLength {
		message = string(runes[:PlayerDataBatchJobErrorMessageMaxLength])
	}
	return message
}

func (j *PlayerDataBatchJob) finish(status PlayerDataBatchJobStatus, message string, finishedAt time.Time) error {
	if !j.IsRunning() {
		return ErrPlayerDataBatchJobAlreadyFinished
	}
	j.status = status
	j.errorMessage = message
	j.finishedAt = &finishedAt
	return nil
}
