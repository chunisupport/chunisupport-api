package entity

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/chunisupport/chunisupport-api/internal/domain/songbatch"
)

// SongBatchDatasourceLocationMaxLength は取得先として保存できる最大文字数です（DBの列長に合わせます）。
const SongBatchDatasourceLocationMaxLength = 500

var (
	ErrSongBatchDatasourceCannotBeDisabled  = errors.New("song batch datasource cannot be disabled")
	ErrSongBatchDatasourceLocationInvalid   = errors.New("song batch datasource location is invalid")
	ErrSongBatchDatasourceUpdaterIDInvalid  = errors.New("song batch datasource updater user id is invalid")
	ErrSongBatchDatasourceUpdatedAtRequired = errors.New("song batch datasource updated_at is required")
)

// sheetIDPattern は Google スプレッドシートのIDに使われる文字だけを許可します。
// IDはAPIのURLパスへ埋め込むため、区切り文字などを含む値を受け付けないようにします。
var sheetIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// SongBatchDatasource は楽曲バッチがデータソースを使うかと、その取得先を表す集約です。
// 大型アップデートなどでデータソースごとに取得先が変わったり更新が止まったりするため、
// 再起動や環境変数の書き換えなしに管理画面から切り替えられるようDBに持ちます。
type SongBatchDatasource struct {
	Type    songbatch.DataSourceType
	Enabled bool
	// Location は取得先のURLまたはスプレッドシートIDです。未設定は空文字です。
	Location        string
	UpdatedByUserID *int
	UpdatedAt       time.Time
}

// RestoreSongBatchDatasource は永続化済みデータから不変条件を満たす状態を復元します。
// 取得先はマイグレーション直後に未設定のため、空文字を許可します。
func RestoreSongBatchDatasource(sourceType songbatch.DataSourceType, enabled bool, location string, updatedByUserID *int, updatedAt time.Time) (*SongBatchDatasource, error) {
	if _, err := songbatch.ParseDataSourceType(string(sourceType)); err != nil {
		return nil, err
	}
	if !enabled && !sourceType.CanBeDisabled() {
		return nil, ErrSongBatchDatasourceCannotBeDisabled
	}
	if location != "" {
		if err := validateSongBatchDatasourceLocation(sourceType, location); err != nil {
			return nil, err
		}
	}
	if err := validateSongBatchDatasourceUpdate(updatedByUserID, updatedAt); err != nil {
		return nil, err
	}
	return &SongBatchDatasource{
		Type:            sourceType,
		Enabled:         enabled,
		Location:        location,
		UpdatedByUserID: cloneIntPointer(updatedByUserID),
		UpdatedAt:       updatedAt,
	}, nil
}

// Update は利用の有無と取得先、変更した管理者・日時を記録します。
// 未設定の追加楽曲シートを止めるために、無効化時は未設定のまま保存できます。
func (d *SongBatchDatasource) Update(enabled bool, location string, updaterUserID int, now time.Time) error {
	if !enabled && !d.Type.CanBeDisabled() {
		return ErrSongBatchDatasourceCannotBeDisabled
	}
	keepAdditionalSongsLocationUnset := d.Type == songbatch.DataSourceAdditionalSongs && !enabled && d.Location == "" && location == ""
	if !keepAdditionalSongsLocationUnset {
		if err := validateSongBatchDatasourceLocation(d.Type, location); err != nil {
			return err
		}
	}
	if err := validateSongBatchDatasourceUpdate(&updaterUserID, now); err != nil {
		return err
	}
	d.Enabled = enabled
	d.Location = location
	d.UpdatedByUserID = &updaterUserID
	d.UpdatedAt = now
	return nil
}

// validateSongBatchDatasourceLocation は取得先がデータソースの種類に合った形式かを検証します。
// URLは取得に使えるHTTP(S)の絶対URLだけを許可し、file: などのスキームを受け付けないようにします。
// 認証情報入りのURLは画面やログに資格情報が残るため拒否します。
// コピー時に混ざりやすい空白も、取得時まで気づけないため保存時に拒否します。
// shortcut: 内部ホスト宛てのURLは拒否しない。設定できるのはADMINだけのため許容し、権限を広げるときに宛先制限を足す。
func validateSongBatchDatasourceLocation(sourceType songbatch.DataSourceType, location string) error {
	if location == "" || utf8.RuneCountInString(location) > SongBatchDatasourceLocationMaxLength {
		return ErrSongBatchDatasourceLocationInvalid
	}
	if sourceType.LocationKind() == songbatch.LocationKindSheetID {
		if !sheetIDPattern.MatchString(location) {
			return ErrSongBatchDatasourceLocationInvalid
		}
		return nil
	}
	parsed, err := url.Parse(location)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil || strings.ContainsFunc(location, unicode.IsSpace) {
		return ErrSongBatchDatasourceLocationInvalid
	}
	return nil
}

func validateSongBatchDatasourceUpdate(updatedByUserID *int, updatedAt time.Time) error {
	if updatedByUserID != nil && *updatedByUserID <= 0 {
		return ErrSongBatchDatasourceUpdaterIDInvalid
	}
	if updatedAt.IsZero() {
		return ErrSongBatchDatasourceUpdatedAtRequired
	}
	return nil
}
