package masterdata

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/gamedate"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/jmoiron/sqlx"
)

// Cache は起動時にプリロードされるマスタのセットです。
type Cache struct {
	NameFolders          map[string]domainmasterdata.NameFolder
	versionsMu           sync.RWMutex
	versionsReloadMu     sync.Mutex
	db                   *sqlx.DB
	now                  func() time.Time
	allVersions          map[string]Version
	allVersionsByID      map[int]Version
	versionsStale        bool
	ClassEmblems         map[string]master.ClassEmblem
	ClassEmblemBases     map[string]master.ClassEmblemBase
	ClearLamps           map[string]master.ClearLampType
	ClearLampNamesByID   map[int]string
	ComboLamps           map[string]master.ComboLampType
	ComboLampNamesByID   map[int]string
	FullChains           map[string]master.FullChainType
	FullChainNamesByID   map[int]string
	Slots                map[string]master.Slot
	SlotNamesByID        map[int]string
	HonorTypes           map[string]master.HonorType
	Possessions          map[string]master.Possession
	Difficulties         map[string]master.ChartDifficulty
	DifficultyNamesByID  map[int]string
	Genres               map[string]master.Genre
	GenreNamesByID       map[int]string
	AccountTypes         map[string]master.AccountType
	VersionsByID         map[int]Version
	AchievementTypes     map[string]domainmasterdata.Item
	AchievementTypesByID map[int]string
}

// namedRow は name カラムを持つマスタテーブルの行を表します。
type namedRow struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
}

// achievementTypeRow は achievement_types テーブルの行を表します。
type achievementTypeRow struct {
	ID   int    `db:"id"`
	Code string `db:"code"`
}

// sortedRow は sort_order カラムを持つマスタテーブルの行を表します。
type sortedRow struct {
	ID        int    `db:"id"`
	Name      string `db:"name"`
	SortOrder int    `db:"sort_order"`
}

// genreRow は超ショート名を含む genres テーブルの行を表します。
type genreRow struct {
	ID        int    `db:"id"`
	Name      string `db:"name"`
	ShortName string `db:"short_name"`
	SortOrder int    `db:"sort_order"`
}

// Preload は固定値が INSERT されているマスタを読み込み、キャッシュを構築します。
func Preload(ctx context.Context, db *sqlx.DB) (*Cache, error) {
	classEmblemRows, err := loadSortedRows(ctx, db, "SELECT id, name, sort_order FROM class_emblems")
	if err != nil {
		return nil, fmt.Errorf("failed to preload class_emblems: %w", err)
	}
	classEmblems := make(map[string]master.ClassEmblem, len(classEmblemRows))
	for _, row := range classEmblemRows {
		classEmblems[row.Name] = master.ClassEmblem{ID: row.ID, Name: row.Name, SortOrder: row.SortOrder}
	}

	classEmblemBaseRows, err := loadSortedRows(ctx, db, "SELECT id, name, sort_order FROM class_emblem_bases")
	if err != nil {
		return nil, fmt.Errorf("failed to preload class_emblem_bases: %w", err)
	}
	classEmblemBases := make(map[string]master.ClassEmblemBase, len(classEmblemBaseRows))
	for _, row := range classEmblemBaseRows {
		classEmblemBases[row.Name] = master.ClassEmblemBase{ID: row.ID, Name: row.Name, SortOrder: row.SortOrder}
	}

	clearLampRows, err := loadSortedRows(ctx, db, "SELECT id, name, sort_order FROM clear_lamp_types")
	if err != nil {
		return nil, fmt.Errorf("failed to preload clear_lamp_types: %w", err)
	}
	clearLamps := make(map[string]master.ClearLampType, len(clearLampRows))
	clearLampNamesByID := make(map[int]string, len(clearLampRows))
	for _, row := range clearLampRows {
		clearLamps[strings.ToLower(row.Name)] = master.ClearLampType{ID: row.ID, Name: row.Name, SortOrder: row.SortOrder}
		clearLampNamesByID[row.ID] = row.Name
	}

	comboLampRows, err := loadSortedRows(ctx, db, "SELECT id, name, sort_order FROM combo_lamp_types")
	if err != nil {
		return nil, fmt.Errorf("failed to preload combo_lamp_types: %w", err)
	}
	comboLamps := make(map[string]master.ComboLampType, len(comboLampRows))
	comboLampNamesByID := make(map[int]string, len(comboLampRows))
	for _, row := range comboLampRows {
		comboLamps[strings.ToLower(row.Name)] = master.ComboLampType{ID: row.ID, Name: row.Name, SortOrder: row.SortOrder}
		comboLampNamesByID[row.ID] = row.Name
	}

	fullChainRows, err := loadSortedRows(ctx, db, "SELECT id, name, sort_order FROM full_chain_types")
	if err != nil {
		return nil, fmt.Errorf("failed to preload full_chain_types: %w", err)
	}
	fullChains := make(map[string]master.FullChainType, len(fullChainRows))
	fullChainNamesByID := make(map[int]string, len(fullChainRows))
	for _, row := range fullChainRows {
		fullChains[strings.ToLower(row.Name)] = master.FullChainType{ID: row.ID, Name: row.Name, SortOrder: row.SortOrder}
		fullChainNamesByID[row.ID] = row.Name
	}

	slotRows, err := loadNamedRows(ctx, db, "SELECT id, name FROM slots")
	if err != nil {
		return nil, fmt.Errorf("failed to preload slots: %w", err)
	}
	slots := make(map[string]master.Slot, len(slotRows))
	slotNamesByID := make(map[int]string, len(slotRows))
	for _, row := range slotRows {
		slots[strings.ToLower(row.Name)] = master.Slot{ID: row.ID, Name: row.Name}
		slotNamesByID[row.ID] = row.Name
	}

	honorTypeRows, err := loadNamedRows(ctx, db, "SELECT id, name FROM honor_types")
	if err != nil {
		return nil, fmt.Errorf("failed to preload honor_types: %w", err)
	}
	honorTypes := make(map[string]master.HonorType, len(honorTypeRows))
	for _, row := range honorTypeRows {
		honorTypes[strings.ToLower(row.Name)] = master.HonorType{ID: row.ID, Name: row.Name}
	}

	possessionRows, err := loadNamedRows(ctx, db, "SELECT id, name FROM possessions")
	if err != nil {
		return nil, fmt.Errorf("failed to preload possessions: %w", err)
	}
	possessions := make(map[string]master.Possession, len(possessionRows))
	for _, row := range possessionRows {
		possessions[strings.ToLower(row.Name)] = master.Possession{ID: row.ID, Name: row.Name}
	}

	difficultyRows, err := loadSortedRows(ctx, db, "SELECT id, name, sort_order FROM difficulties")
	if err != nil {
		return nil, fmt.Errorf("failed to preload difficulties: %w", err)
	}
	difficulties := make(map[string]master.ChartDifficulty, len(difficultyRows))
	difficultyNamesByID := make(map[int]string, len(difficultyRows))
	for _, row := range difficultyRows {
		difficulties[row.Name] = master.ChartDifficulty{ID: row.ID, Name: row.Name, SortOrder: row.SortOrder}
		difficultyNamesByID[row.ID] = row.Name
	}

	var genreRows []genreRow
	if err := db.SelectContext(ctx, &genreRows, "SELECT id, name, short_name, sort_order FROM genres"); err != nil {
		return nil, fmt.Errorf("failed to preload genres: %w", err)
	}
	genres := make(map[string]master.Genre, len(genreRows))
	genreNamesByID := make(map[int]string, len(genreRows))
	for _, row := range genreRows {
		genres[row.Name] = master.Genre{ID: row.ID, Name: row.Name, ShortName: row.ShortName, SortOrder: row.SortOrder}
		genreNamesByID[row.ID] = row.Name
	}

	var nameFolderRows []nameFolderRow
	if err := db.SelectContext(ctx, &nameFolderRows, "SELECT id, code, name, sort_order FROM name_folders"); err != nil {
		return nil, fmt.Errorf("failed to preload name_folders: %w", err)
	}
	nameFolders := make(map[string]domainmasterdata.NameFolder, len(nameFolderRows))
	for _, row := range nameFolderRows {
		nameFolders[row.Code] = domainmasterdata.NameFolder{ID: row.ID, Code: row.Code, Name: row.Name, SortOrder: row.SortOrder}
	}

	accountTypeRows, err := loadNamedRows(ctx, db, "SELECT id, name FROM account_types")
	if err != nil {
		return nil, fmt.Errorf("failed to preload account_types: %w", err)
	}
	accountTypes := make(map[string]master.AccountType, len(accountTypeRows))
	for _, row := range accountTypeRows {
		accountTypes[row.Name] = master.AccountType{ID: row.ID, Name: row.Name}
	}

	const versionQuery = `SELECT id, name, short_name, released_at FROM versions`
	allVersions, err := loadVersionMasters(ctx, db, versionQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to preload versions: %w", err)
	}
	allVersionsByID := make(map[int]Version, len(allVersions))
	for _, item := range allVersions {
		allVersionsByID[int(item.ID)] = item
	}
	versionsByID := filterReleasedVersions(allVersions, time.Now())

	achievementTypeRows, err := loadAchievementTypeRows(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("failed to preload achievement_types: %w", err)
	}
	achievementTypes := make(map[string]domainmasterdata.Item, len(achievementTypeRows))
	achievementTypesByID := make(map[int]string, len(achievementTypeRows))
	for _, row := range achievementTypeRows {
		achievementTypes[strings.ToLower(row.Code)] = domainmasterdata.Item{ID: row.ID, Name: row.Code}
		achievementTypesByID[row.ID] = row.Code
	}

	return &Cache{
		NameFolders:          nameFolders,
		db:                   db,
		now:                  time.Now,
		allVersions:          allVersions,
		allVersionsByID:      allVersionsByID,
		ClassEmblems:         classEmblems,
		ClassEmblemBases:     classEmblemBases,
		ClearLamps:           clearLamps,
		ClearLampNamesByID:   clearLampNamesByID,
		ComboLamps:           comboLamps,
		ComboLampNamesByID:   comboLampNamesByID,
		FullChains:           fullChains,
		FullChainNamesByID:   fullChainNamesByID,
		Slots:                slots,
		SlotNamesByID:        slotNamesByID,
		HonorTypes:           honorTypes,
		Possessions:          possessions,
		Difficulties:         difficulties,
		DifficultyNamesByID:  difficultyNamesByID,
		Genres:               genres,
		GenreNamesByID:       genreNamesByID,
		AccountTypes:         accountTypes,
		VersionsByID:         versionsByID,
		AchievementTypes:     achievementTypes,
		AchievementTypesByID: achievementTypesByID,
	}, nil
}

// ReloadVersions はDBの全バージョンを読み込み、完成したスナップショットを一括で公開します。
func (c *Cache) ReloadVersions(ctx context.Context) error {
	if c == nil || c.db == nil {
		return errors.New("version cache database is not initialized")
	}
	c.versionsReloadMu.Lock()
	defer c.versionsReloadMu.Unlock()
	return c.reloadVersionsLocked(ctx)
}

// reloadVersionsLocked は再読込の本体です。versionsReloadMu を保持した状態で呼び出します。
func (c *Cache) reloadVersionsLocked(ctx context.Context) error {
	const query = `SELECT id, name, short_name, released_at FROM versions`
	allVersions, err := loadVersionMasters(ctx, c.db, query)
	if err != nil {
		c.versionsMu.Lock()
		c.versionsStale = true
		c.versionsMu.Unlock()
		return err
	}
	allVersionsByID := make(map[int]Version, len(allVersions))
	for _, item := range allVersions {
		allVersionsByID[int(item.ID)] = item
	}
	versionsByID := filterReleasedVersions(allVersions, c.currentTime())
	c.versionsMu.Lock()
	c.allVersions = allVersions
	c.allVersionsByID = allVersionsByID
	c.VersionsByID = versionsByID
	c.versionsStale = false
	c.versionsMu.Unlock()
	return nil
}

// AdminVersions は稼働前のバージョンを含む全バージョンのスナップショットを返します。
func (c *Cache) AdminVersions() map[int]Version {
	if c == nil {
		return nil
	}
	c.reloadVersionsIfStale()
	c.versionsMu.RLock()
	defer c.versionsMu.RUnlock()
	if c.allVersionsByID == nil {
		return maps.Clone(c.VersionsByID)
	}
	return maps.Clone(c.allVersionsByID)
}

// PublicVersionsByID は読取時点で稼働開始済みのバージョンを返します。
// 稼働開始は稼働日の日本時間7時です。暦日の0時では公開しません。
func (c *Cache) PublicVersionsByID() map[int]Version {
	if c == nil {
		return nil
	}
	c.reloadVersionsIfStale()
	c.versionsMu.RLock()
	defer c.versionsMu.RUnlock()
	allVersions := maps.Clone(c.allVersions)
	if allVersions == nil {
		return maps.Clone(c.VersionsByID)
	}
	now := c.currentTime()
	versionsByID := filterReleasedVersions(allVersions, now)
	return versionsByID
}

// reloadVersionsIfStale は前回の再読込に失敗している場合だけDBから読み直します。
// 先に待っていた参照が復旧を終えていることがあるため、ロックの取得後に状態を再確認します。
// 期限はロック待ちも含めて数えます。DB障害が続く間、待機した参照が順に期限いっぱい待つのを防ぐためです。
func (c *Cache) reloadVersionsIfStale() {
	if !c.isVersionsStale() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), info.VersionCacheReloadTimeout)
	defer cancel()
	c.versionsReloadMu.Lock()
	defer c.versionsReloadMu.Unlock()
	if !c.isVersionsStale() {
		return
	}
	_ = c.reloadVersionsLocked(ctx)
}

// isVersionsStale は前回の再読込に失敗し、読み直しが必要な状態かを返します。
func (c *Cache) isVersionsStale() bool {
	c.versionsMu.RLock()
	defer c.versionsMu.RUnlock()
	return c.versionsStale
}

func (c *Cache) currentTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// filterReleasedVersions は稼働日の日本時間7時以降のバージョンだけを残します。
// 公開一覧と再計算バッチの現行バージョンがずれないよう、切り替わりは gamedate に任せます。
func filterReleasedVersions(allVersions map[string]Version, now time.Time) map[int]Version {
	versionsByID := make(map[int]Version, len(allVersions))
	for _, item := range allVersions {
		if !gamedate.IsReleased(item.ReleasedAt, now) {
			continue
		}
		versionsByID[int(item.ID)] = item
	}
	return versionsByID
}

// loadNamedRows は name カラムをそのまま使うマスタに限定して使用します。
func loadNamedRows(ctx context.Context, db *sqlx.DB, query string) ([]namedRow, error) {
	var rows []namedRow
	if err := db.SelectContext(ctx, &rows, query); err != nil {
		return nil, err
	}
	return rows, nil
}

// loadAchievementTypeRows は code カラムを持つ achievement_types 専用ローダです。
func loadAchievementTypeRows(ctx context.Context, db *sqlx.DB) ([]achievementTypeRow, error) {
	const query = "SELECT id, code FROM achievement_types"

	var rows []achievementTypeRow
	if err := db.SelectContext(ctx, &rows, query); err != nil {
		return nil, err
	}
	return rows, nil
}

func loadSortedRows(ctx context.Context, db *sqlx.DB, query string) ([]sortedRow, error) {
	var rows []sortedRow
	if err := db.SelectContext(ctx, &rows, query); err != nil {
		return nil, err
	}
	return rows, nil
}

func loadVersionMasters(ctx context.Context, db *sqlx.DB, query string, args ...any) (map[string]Version, error) {
	rows, err := db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	versions := make(map[string]Version)
	for rows.Next() {
		var version Version
		if err := rows.StructScan(&version); err != nil {
			return nil, err
		}
		versions[version.Name] = version
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return versions, nil
}

// PlayerDataMasters はプレイヤーデータ登録に必要なマスタ集合を返します。
func (c *Cache) PlayerDataMasters() *domainmasterdata.PlayerDataMasters {
	if c == nil {
		return nil
	}

	return &domainmasterdata.PlayerDataMasters{
		DifficultyNamesByID: maps.Clone(c.DifficultyNamesByID),
		ClassEmblems:        maps.Clone(c.ClassEmblems),
		ClassEmblemBases:    maps.Clone(c.ClassEmblemBases),
		ClearLamps:          maps.Clone(c.ClearLamps),
		ClearLampNamesByID:  maps.Clone(c.ClearLampNamesByID),
		ComboLamps:          maps.Clone(c.ComboLamps),
		ComboLampNamesByID:  maps.Clone(c.ComboLampNamesByID),
		FullChains:          maps.Clone(c.FullChains),
		FullChainNamesByID:  maps.Clone(c.FullChainNamesByID),
		Slots:               maps.Clone(c.Slots),
		SlotNamesByID:       maps.Clone(c.SlotNamesByID),
		HonorTypes:          maps.Clone(c.HonorTypes),
		Possessions:         maps.Clone(c.Possessions),
		Difficulties:        maps.Clone(c.Difficulties),
	}
}

// SongMasters は楽曲更新に必要なマスタ集合を返します。
func (c *Cache) SongMasters() *domainmasterdata.SongMasters {
	if c == nil {
		return nil
	}

	return &domainmasterdata.SongMasters{
		DifficultyNamesByID: maps.Clone(c.DifficultyNamesByID),
		GenreNamesByID:      maps.Clone(c.GenreNamesByID),
		Genres:              maps.Clone(c.Genres),
		Difficulties:        maps.Clone(c.Difficulties),
	}
}

// GetClassEmblemNameByID はIDからClassEmblem名を取得します。
// 見つからない場合は空文字列を返します。
func (c *Cache) GetClassEmblemNameByID(id int) string {
	if c == nil {
		return ""
	}
	for _, item := range c.ClassEmblems {
		if item.ID == id {
			return item.Name
		}
	}
	return ""
}

// GetClassEmblemBaseNameByID はIDからClassEmblemBase名を取得します。
// 見つからない場合は空文字列を返します。
func (c *Cache) GetClassEmblemBaseNameByID(id int) string {
	if c == nil {
		return ""
	}
	for _, item := range c.ClassEmblemBases {
		if item.ID == id {
			return item.Name
		}
	}
	return ""
}

// GetPossessionNameByID はIDからポゼッション名を取得します。
// プロフィール取得ごとにDBへ問い合わせないよう、起動時に読み込んだマスタから解決します。
// 公開契約上ポゼッションは必ず名称を持つため、見つからない場合は既定値の normal を返します。
func (c *Cache) GetPossessionNameByID(id int) string {
	if c != nil {
		for _, item := range c.Possessions {
			if item.ID == id {
				return item.Name
			}
		}
	}
	return entity.PossessionNameNormal
}

// GetAccountTypeNameByID はIDからAccountType名を取得します。
// 見つからない場合は"UNKNOWN"を返します。
func (c *Cache) GetAccountTypeNameByID(id int) string {
	if c == nil {
		return "UNKNOWN"
	}
	for _, item := range c.AccountTypes {
		if item.ID == id {
			return item.Name
		}
	}
	return "UNKNOWN"
}

// GoalMasters は目標機能で必要なマスタ集合を返します。
func (c *Cache) GoalMasters() *domainmasterdata.GoalMasters {
	if c == nil {
		return nil
	}

	publicVersions := c.PublicVersionsByID()
	versionsByID := make(map[int]domainmasterdata.Version, len(publicVersions))
	for k, v := range publicVersions {
		versionsByID[k] = domainmasterdata.Version{
			ID:         v.ID,
			Name:       v.Name,
			ShortName:  v.ShortName,
			ReleasedAt: v.ReleasedAt,
		}
	}

	return &domainmasterdata.GoalMasters{
		AchievementTypesByCode: maps.Clone(c.AchievementTypes),
		AchievementTypesByID:   maps.Clone(c.AchievementTypesByID),
		DifficultyNamesByID:    maps.Clone(c.DifficultyNamesByID),
		GenreNamesByID:         maps.Clone(c.GenreNamesByID),
		VersionsByID:           versionsByID,
		NameFoldersByCode:      maps.Clone(c.NameFolders),
		ClearLampNamesByID:     maps.Clone(c.ClearLampNamesByID),
		ComboLampNamesByID:     maps.Clone(c.ComboLampNamesByID),
	}
}

// MasterDataMasters はマスタデータAPIで必要なマスタ集合を、公開済みのバージョンを含めて返します。
func (c *Cache) MasterDataMasters() *domainmasterdata.MasterDataMasters {
	masters := c.MasterDataMastersWithoutVersions()
	if masters == nil {
		return nil
	}

	publicVersions := c.PublicVersionsByID()
	masters.Versions = make(map[int]domainmasterdata.Version, len(publicVersions))
	for k, v := range publicVersions {
		masters.Versions[k] = domainmasterdata.Version{
			ID:         v.ID,
			Name:       v.Name,
			ShortName:  v.ShortName,
			ReleasedAt: v.ReleasedAt,
		}
	}
	return masters
}

// MasterDataMastersWithoutVersions は Versions を除くマスタ集合をメモリ上の値だけで返します。
// バージョンの参照はDBからの再読込を待つことがあるため、バージョンを使わない取得ではこちらを使います。
func (c *Cache) MasterDataMastersWithoutVersions() *domainmasterdata.MasterDataMasters {
	if c == nil {
		return nil
	}

	return &domainmasterdata.MasterDataMasters{
		NameFolders:      maps.Clone(c.NameFolders),
		Genres:           maps.Clone(c.Genres),
		Difficulties:     maps.Clone(c.Difficulties),
		AccountTypes:     maps.Clone(c.AccountTypes),
		AchievementTypes: maps.Clone(c.AchievementTypes),
		ClassEmblems:     maps.Clone(c.ClassEmblems),
		ClassEmblemBases: maps.Clone(c.ClassEmblemBases),
		ClearLamps:       maps.Clone(c.ClearLamps),
		ComboLamps:       maps.Clone(c.ComboLamps),
		FullChains:       maps.Clone(c.FullChains),
		Slots:            maps.Clone(c.Slots),
		HonorTypes:       maps.Clone(c.HonorTypes),
		Possessions:      maps.Clone(c.Possessions),
	}
}

// nameFolderRow は名前順フォルダマスタの永続化モデルです。
type nameFolderRow struct {
	ID        int    `db:"id"`
	Code      string `db:"code"`
	Name      string `db:"name"`
	SortOrder int    `db:"sort_order"`
}
