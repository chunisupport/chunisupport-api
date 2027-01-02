package repository

import (
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/ratingband"
)

// PlayerDataMasterProvider は、プレイヤーデータ登録時に必要なマスタデータを提供します。
// Interface Segregation Principleに従い、PlayerDataUsecaseが必要とするメソッドのみを定義します。
type PlayerDataMasterProvider interface {
	PlayerDataMasters() *masterdata.PlayerDataMasters
}

// SongMasterProvider は、楽曲検索時に必要なマスタデータを提供します。
// Interface Segregation Principleに従い、SongUsecaseが必要とするメソッドのみを定義します。
type SongMasterProvider interface {
	SongMasters() *masterdata.SongMasters
}

// AccountTypeMasterProvider は、アカウントタイプ情報を提供します。
// Interface Segregation Principleに従い、AuthUsecaseが必要とするメソッドのみを定義します。
type AccountTypeMasterProvider interface {
	GetAccountTypeNameByID(id int) string
}

// PlayerEmblemMasterProvider はプロフィールの数値IDを表示用のマスタ名へ解決します。
// DBの数値IDをAPIへ公開しないため、プロフィールのマスタ参照は名称で返します。
type PlayerEmblemMasterProvider interface {
	GetClassEmblemNameByID(id int) string
	GetClassEmblemBaseNameByID(id int) string
	GetPossessionNameByID(id int) string
}

// ChartStatsMasterProvider は譜面統計取得で必要なマスタデータを提供します。
// Interface Segregation Principleに従い、ChartStatsUsecaseが必要とするメソッドのみを定義します。
type ChartStatsMasterProvider interface {
	RatingBands() []*ratingband.RatingBand
}

// GoalMasterProvider は目標機能で必要なマスタデータを提供します。
type GoalMasterProvider interface {
	GoalMasters() *masterdata.GoalMasters
}

// MasterDataMasterProvider はマスタデータAPIで必要なマスタデータを提供します。
type MasterDataMasterProvider interface {
	// MasterDataMasters はバージョンを含む全マスタを返します。バージョンが古い場合はDBからの再読込を待ちます。
	MasterDataMasters() *masterdata.MasterDataMasters
	// MasterDataMastersWithoutVersions は Versions を空にした全マスタを返します。
	// バージョンを使わない処理がDBの復旧を待たずに済むよう、再読込は行いません。
	MasterDataMastersWithoutVersions() *masterdata.MasterDataMasters
}
