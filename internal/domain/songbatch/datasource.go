// Package songbatch は楽曲データ収集バッチのドメインルールを提供します。
package songbatch

import (
	"errors"
	"slices"
)

// DataSourceType は楽曲データソースの種類を表します。
type DataSourceType string

const (
	// DataSourceOfficial は公式のデータソースです。
	DataSourceOfficial DataSourceType = "official"
	// DataSourceAdditionalSongs は追加楽曲データソースです。
	DataSourceAdditionalSongs DataSourceType = "additional_songs"
	// DataSourceSt1027 はst1027のデータソースです。
	DataSourceSt1027 DataSourceType = "st1027"
	// DataSourceMainframe はMainframeのデータソースです。
	DataSourceMainframe DataSourceType = "mainframe"
	// DataSourceOtogeDb はotoge-dbのデータソースです。
	DataSourceOtogeDb DataSourceType = "otoge_db"
)

// ErrSourceValidation はデータソースの内容が業務上の前提を満たさないことを表します。
// 解析失敗と検証失敗を別の段階として記録するため、インポーターはこのエラーをラップして返します。
var ErrSourceValidation = errors.New("datasource validation failed")

// SupportedDataSources は通常実行で取得するデータソースを返します。
// 後続のソースほど前のソースの値を補完・上書きするため、並び順は統合順を兼ねます。
func SupportedDataSources() []DataSourceType {
	return []DataSourceType{
		DataSourceOfficial,
		DataSourceAdditionalSongs,
		DataSourceSt1027,
		DataSourceMainframe,
		DataSourceOtogeDb,
	}
}

// ErrInvalidDataSourceType は未定義のデータソースが指定されたことを表します。
var ErrInvalidDataSourceType = errors.New("invalid song batch datasource type")

// ParseDataSourceType は文字列からデータソースの種類を生成します。
func ParseDataSourceType(value string) (DataSourceType, error) {
	sourceType := DataSourceType(value)
	if !slices.Contains(SupportedDataSources(), sourceType) {
		return "", ErrInvalidDataSourceType
	}
	return sourceType, nil
}

// LocationKind はデータソースの取得先の表し方です。
type LocationKind string

const (
	// LocationKindURL は取得先をURLで指定するデータソースです。
	LocationKindURL LocationKind = "URL"
	// LocationKindSheetID は取得先をGoogleスプレッドシートのIDで指定するデータソースです。
	LocationKindSheetID LocationKind = "SHEET_ID"
)

// LocationKind はデータソースの取得先をURLとスプレッドシートIDのどちらで指定するかを返します。
func (t DataSourceType) LocationKind() LocationKind {
	if t == DataSourceMainframe || t == DataSourceAdditionalSongs {
		return LocationKindSheetID
	}
	return LocationKindURL
}

// CanBeDisabled は管理画面からデータソースの利用を止められるかを返します。
// 公式データと追加楽曲はどの実行モードでも必須で、止めると楽曲を同期できなくなるため止められません。
// 大型アップデートの必須データソースが、全実行モードに共通する必須データソースと一致する前提で判定しています。
func (t DataSourceType) CanBeDisabled() bool {
	return !RunModeMajorUpdate.IsRequired(t)
}

// ImportedSource は取り込み・検証を終えたデータソースです。
// Data の具体的な型はデータソースの形式に依存するため、インフラ層だけが解釈します。
type ImportedSource struct {
	Type DataSourceType
	Data any
}
