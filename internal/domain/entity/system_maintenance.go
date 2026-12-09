package entity

import (
	"errors"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/maintenancecomment"
)

// SystemMaintenanceID はメンテナンス状態を保持するsingleton集約の固定IDです。
const SystemMaintenanceID = 1

var (
	ErrSystemMaintenanceIDInvalid          = errors.New("system maintenance id is invalid")
	ErrSystemMaintenanceCommentRequired    = errors.New("enabled system maintenance requires a comment")
	ErrSystemMaintenanceCommentMustBeEmpty = errors.New("disabled system maintenance requires an empty comment")
	ErrSystemMaintenanceUpdaterIDInvalid   = errors.New("system maintenance updater user id is invalid")
	ErrSystemMaintenanceUpdatedAtRequired  = errors.New("system maintenance updated_at is required")
	// ErrSystemMaintenanceScheduledWhileEnabled はメンテナンス中の状態に開始予約が残っている場合に返します。
	ErrSystemMaintenanceScheduledWhileEnabled = errors.New("enabled system maintenance cannot have a scheduled start")
	// ErrSystemMaintenanceScheduledStartNotFuture は開始予約の日時が現在以前の場合に返します。
	ErrSystemMaintenanceScheduledStartNotFuture = errors.New("system maintenance scheduled start must be in the future")
	// ErrSystemMaintenanceAlreadyStarted はメンテナンス中に開始を予約しようとした場合に返します。
	ErrSystemMaintenanceAlreadyStarted = errors.New("system maintenance has already started")
	// ErrSystemMaintenanceNoPendingSchedule は開始前の予約がない状態で予約を取り消そうとした場合に返します。
	ErrSystemMaintenanceNoPendingSchedule = errors.New("system maintenance has no pending schedule")
)

// SystemMaintenance はシステム全体のメンテナンス状態を表す単一の集約です。
// ScheduledStartAt は開始予約の日時で、その日時以降は Enabled が false のままでもメンテナンス中として扱います。
// 予約時刻の到来で行を書き換えないため、APIの再起動やDB更新の失敗で開始が漏れることはありません。
type SystemMaintenance struct {
	ID               int
	Enabled          bool
	Comment          maintenancecomment.MaintenanceComment
	ScheduledStartAt *time.Time
	UpdatedByUserID  *int
	UpdatedAt        time.Time
}

// RestoreSystemMaintenance は永続化済みデータから不変条件を満たす状態を復元します。
func RestoreSystemMaintenance(
	id int,
	enabled bool,
	comment string,
	scheduledStartAt *time.Time,
	updatedByUserID *int,
	updatedAt time.Time,
) (*SystemMaintenance, error) {
	if id != SystemMaintenanceID {
		return nil, ErrSystemMaintenanceIDInvalid
	}
	validatedComment, err := maintenancecomment.RestoreMaintenanceComment(comment)
	if err != nil {
		return nil, err
	}
	if enabled && scheduledStartAt != nil {
		return nil, ErrSystemMaintenanceScheduledWhileEnabled
	}
	// 開始予約中は、開始時に公開するコメントを保持します。
	requiresComment := enabled || scheduledStartAt != nil
	if requiresComment && validatedComment.IsEmpty() {
		return nil, ErrSystemMaintenanceCommentRequired
	}
	if !requiresComment && !validatedComment.IsEmpty() {
		return nil, ErrSystemMaintenanceCommentMustBeEmpty
	}
	if err := validateSystemMaintenanceUpdate(updatedByUserID, updatedAt); err != nil {
		return nil, err
	}

	return &SystemMaintenance{
		ID:               id,
		Enabled:          enabled,
		Comment:          validatedComment,
		ScheduledStartAt: cloneTimePointer(scheduledStartAt),
		UpdatedByUserID:  cloneIntPointer(updatedByUserID),
		UpdatedAt:        updatedAt,
	}, nil
}

// Enable は検証済みコメントを設定してメンテナンスを即時に開始します。開始予約があれば取り消します。
func (m *SystemMaintenance) Enable(comment string, updaterUserID int, now time.Time) error {
	validatedComment, err := maintenancecomment.NewMaintenanceComment(comment)
	if err != nil {
		return err
	}
	if err := validateSystemMaintenanceUpdate(&updaterUserID, now); err != nil {
		return err
	}

	m.Enabled = true
	m.Comment = validatedComment
	m.ScheduledStartAt = nil
	m.UpdatedByUserID = &updaterUserID
	m.UpdatedAt = now
	return nil
}

// Schedule は検証済みコメントと開始日時を設定し、メンテナンスの開始を予約します。
// 既存の予約は置き換えます。開始済みのメンテナンスを予約へ戻すことはできません。
func (m *SystemMaintenance) Schedule(comment string, startAt time.Time, updaterUserID int, now time.Time) error {
	validatedComment, err := maintenancecomment.NewMaintenanceComment(comment)
	if err != nil {
		return err
	}
	if err := validateSystemMaintenanceUpdate(&updaterUserID, now); err != nil {
		return err
	}
	if m.IsEnabledAt(now) {
		return ErrSystemMaintenanceAlreadyStarted
	}
	if !startAt.After(now) {
		return ErrSystemMaintenanceScheduledStartNotFuture
	}

	m.Enabled = false
	m.Comment = validatedComment
	m.ScheduledStartAt = &startAt
	m.UpdatedByUserID = &updaterUserID
	m.UpdatedAt = now
	return nil
}

// CancelSchedule は開始前の予約だけを取り消します。
// 予約日時を過ぎて開始済みのメンテナンスは終了させず、ErrSystemMaintenanceNoPendingSchedule を返します。
func (m *SystemMaintenance) CancelSchedule(updaterUserID int, now time.Time) error {
	if err := validateSystemMaintenanceUpdate(&updaterUserID, now); err != nil {
		return err
	}
	if m.ScheduledStartAt == nil || m.IsEnabledAt(now) {
		return ErrSystemMaintenanceNoPendingSchedule
	}
	return m.Disable(updaterUserID, now)
}

// Disable はコメントを空にしてメンテナンスを終了します。開始予約があれば取り消します。
func (m *SystemMaintenance) Disable(updaterUserID int, now time.Time) error {
	if err := validateSystemMaintenanceUpdate(&updaterUserID, now); err != nil {
		return err
	}
	emptyComment, err := maintenancecomment.RestoreMaintenanceComment("")
	if err != nil {
		return err
	}

	m.Enabled = false
	m.Comment = emptyComment
	m.ScheduledStartAt = nil
	m.UpdatedByUserID = &updaterUserID
	m.UpdatedAt = now
	return nil
}

// IsEnabledAt は指定日時にメンテナンス中かを返します。開始予約の日時ちょうどからメンテナンス中とします。
func (m *SystemMaintenance) IsEnabledAt(now time.Time) bool {
	return m.Enabled || (m.ScheduledStartAt != nil && !now.Before(*m.ScheduledStartAt))
}

func validateSystemMaintenanceUpdate(updatedByUserID *int, updatedAt time.Time) error {
	if updatedByUserID != nil && *updatedByUserID <= 0 {
		return ErrSystemMaintenanceUpdaterIDInvalid
	}
	if updatedAt.IsZero() {
		return ErrSystemMaintenanceUpdatedAtRequired
	}
	return nil
}

func cloneIntPointer(value *int) *int {
	if value == nil {
		return nil
	}
	return new(*value)
}
