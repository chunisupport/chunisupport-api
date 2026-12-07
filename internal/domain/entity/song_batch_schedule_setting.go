package entity

import (
	"errors"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
)

// SongBatchScheduleSettingID は楽曲バッチの定期実行設定を保持するsingleton集約の固定IDです。
const SongBatchScheduleSettingID = 1

var (
	ErrSongBatchScheduleSettingIDInvalid         = errors.New("song batch schedule setting id is invalid")
	ErrSongBatchScheduleSettingUpdaterIDInvalid  = errors.New("song batch schedule setting updater user id is invalid")
	ErrSongBatchScheduleSettingUpdatedAtRequired = errors.New("song batch schedule setting updated_at is required")
)

// SongBatchScheduleSetting は cron などから CLI で起動した楽曲バッチを止めるかを表す単一の集約です。
// 大型アップデートで mainframe のスプレッドシートを切り替えるまで、古いスプレッドシートを読む定期実行を
// サーバーに入らず管理画面から止められるよう、DBに持ちます。
type SongBatchScheduleSetting struct {
	ID              int
	Paused          bool
	UpdatedByUserID *int
	UpdatedAt       time.Time
}

// RestoreSongBatchScheduleSetting は永続化済みデータから不変条件を満たす状態を復元します。
func RestoreSongBatchScheduleSetting(id int, paused bool, updatedByUserID *int, updatedAt time.Time) (*SongBatchScheduleSetting, error) {
	if id != SongBatchScheduleSettingID {
		return nil, ErrSongBatchScheduleSettingIDInvalid
	}
	if err := validateSongBatchScheduleSettingUpdate(updatedByUserID, updatedAt); err != nil {
		return nil, err
	}
	return &SongBatchScheduleSetting{
		ID:              id,
		Paused:          paused,
		UpdatedByUserID: cloneIntPointer(updatedByUserID),
		UpdatedAt:       updatedAt,
	}, nil
}

// SetPaused は定期実行の停止・再開と、変更した管理者・日時を記録します。
// 不正な更新者や日時では状態を変更しません。
func (s *SongBatchScheduleSetting) SetPaused(paused bool, updaterUserID int, now time.Time) error {
	if err := validateSongBatchScheduleSettingUpdate(&updaterUserID, now); err != nil {
		return err
	}
	s.Paused = paused
	s.UpdatedByUserID = &updaterUserID
	s.UpdatedAt = now
	return nil
}

// SkipsCLIRun は CLI から起動した楽曲バッチを実行せずに終えるべきかを返します。
// 止めたいのは mainframe を読む実行だけなので、mainframe を読まない大型アップデートは停止中も実行します。
// 大型アップデートは停止中に運用者が手動で起動するものでもあります。
func (s *SongBatchScheduleSetting) SkipsCLIRun(req songbatch.RunRequest) bool {
	return s.Paused && req.Mode != songbatch.RunModeMajorUpdate
}

func validateSongBatchScheduleSettingUpdate(updatedByUserID *int, updatedAt time.Time) error {
	if updatedByUserID != nil && *updatedByUserID <= 0 {
		return ErrSongBatchScheduleSettingUpdaterIDInvalid
	}
	if updatedAt.IsZero() {
		return ErrSongBatchScheduleSettingUpdatedAtRequired
	}
	return nil
}
