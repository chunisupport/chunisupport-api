package usecase

import "time"

// MaintenanceState はリクエスト処理が参照するメンテナンス状態の不変スナップショットです。
// ScheduledStartAt はメンテナンス開始の予約日時で、予約がない場合はゼロ値です。
type MaintenanceState struct {
	Enabled          bool
	Comment          string
	ScheduledStartAt time.Time
	UpdatedAt        time.Time
}

// MaintenanceStateProvider はメンテナンス状態の読み取り専用アクセスを提供します。
// 実装はリクエストごとのDBアクセスや、読み取りを待たせるロックを行わないことを前提とします。
type MaintenanceStateProvider interface {
	Current() MaintenanceState
}

// hasStartedScheduleAt は指定日時に予約日時を過ぎた予約があるかを返します。
func (s MaintenanceState) hasStartedScheduleAt(now time.Time) bool {
	return !s.ScheduledStartAt.IsZero() && !now.Before(s.ScheduledStartAt)
}

// at は指定日時に公開する状態を返します。
// 予約日時を過ぎた予約は、予約日時に更新されたメンテナンス中の状態として扱います。
func (s MaintenanceState) at(now time.Time) MaintenanceState {
	if !s.hasStartedScheduleAt(now) {
		return s
	}
	return MaintenanceState{
		Enabled:   true,
		Comment:   s.Comment,
		UpdatedAt: s.ScheduledStartAt,
	}
}
