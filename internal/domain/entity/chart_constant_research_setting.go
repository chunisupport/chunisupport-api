package entity

import (
	"errors"
	"time"
)

// ChartConstantResearchSettingID は譜面定数調査の送信設定を保持するsingleton集約の固定IDです。
const ChartConstantResearchSettingID = 1

var (
	ErrChartConstantResearchSettingIDInvalid         = errors.New("chart constant research setting id is invalid")
	ErrChartConstantResearchSettingUpdaterIDInvalid  = errors.New("chart constant research setting updater user id is invalid")
	ErrChartConstantResearchSettingUpdatedAtRequired = errors.New("chart constant research setting updated_at is required")
)

// ChartConstantResearchSetting は譜面定数調査サイトへの送信を行うかを表す単一の集約です。
// 再ビルドなしで運営者が切り替えられるよう、フィーチャーフラグではなくDBに持ちます。
type ChartConstantResearchSetting struct {
	ID              int
	Enabled         bool
	UpdatedByUserID *int
	UpdatedAt       time.Time
}

// RestoreChartConstantResearchSetting は永続化済みデータから不変条件を満たす状態を復元します。
func RestoreChartConstantResearchSetting(id int, enabled bool, updatedByUserID *int, updatedAt time.Time) (*ChartConstantResearchSetting, error) {
	if id != ChartConstantResearchSettingID {
		return nil, ErrChartConstantResearchSettingIDInvalid
	}
	if err := validateChartConstantResearchSettingUpdate(updatedByUserID, updatedAt); err != nil {
		return nil, err
	}
	return &ChartConstantResearchSetting{
		ID:              id,
		Enabled:         enabled,
		UpdatedByUserID: cloneIntPointer(updatedByUserID),
		UpdatedAt:       updatedAt,
	}, nil
}

// SetEnabled は送信の有効・無効と、変更した管理者・日時を記録します。
// 不正な更新者や日時では状態を変更しません。
func (s *ChartConstantResearchSetting) SetEnabled(enabled bool, updaterUserID int, now time.Time) error {
	if err := validateChartConstantResearchSettingUpdate(&updaterUserID, now); err != nil {
		return err
	}
	s.Enabled = enabled
	s.UpdatedByUserID = &updaterUserID
	s.UpdatedAt = now
	return nil
}

func validateChartConstantResearchSettingUpdate(updatedByUserID *int, updatedAt time.Time) error {
	if updatedByUserID != nil && *updatedByUserID <= 0 {
		return ErrChartConstantResearchSettingUpdaterIDInvalid
	}
	if updatedAt.IsZero() {
		return ErrChartConstantResearchSettingUpdatedAtRequired
	}
	return nil
}
