package masterdata

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
)

// Item は単一のマスタ項目を表します。
// sort_order を持たないマスタ（achievement_types など）への汎用型として使用します。
type Item struct {
	ID   int
	Name string
}

// Version はバージョンマスタの1件を表します。
type Version struct {
	ID         uint8
	Name       string
	ShortName  string
	ReleasedAt time.Time
}

// Genre はジャンルマスタの1件を表します。
type Genre struct {
	ID        int
	Name      string
	ShortName string
}

// CommonMasters は複数の集約で共有されるマスタ集合です。
type CommonMasters struct {
	DifficultyNamesByID map[int]string
}

// PlayerDataMasters はプレイヤーデータ登録で必要になるマスタ集合です。
type PlayerDataMasters struct {
	CommonMasters
	ClassEmblems       map[string]master.ClassEmblem
	ClassEmblemBases   map[string]master.ClassEmblemBase
	ClearLamps         map[string]master.ClearLampType
	ClearLampNamesByID map[int]string
	ComboLamps         map[string]master.ComboLampType
	ComboLampNamesByID map[int]string
	FullChains         map[string]master.FullChainType
	FullChainNamesByID map[int]string
	Slots              map[string]master.Slot
	SlotNamesByID      map[int]string
	HonorTypes         map[string]master.HonorType
	Possessions        map[string]master.Possession
	Difficulties       map[string]master.ChartDifficulty
}

// ProfileMasterNames はプレイヤープロフィールのマスタ参照をAPI公開用の名称で表します。
type ProfileMasterNames struct {
	// ClassEmblem はクラスエンブレム名です。未設定または未知のIDでは nil です。
	ClassEmblem *string
	// ClassEmblemBase はクラスエンブレムベース名です。未設定または未知のIDでは nil です。
	ClassEmblemBase *string
	// Possession はポゼッション名です。未知のIDでは既定値の normal です。
	Possession string
}

// ProfileNames はプロフィールが保持するマスタIDを名称へ解決します。
// DBの数値IDをAPI契約に含めないため、登録直後の結果と保存済み結果の両方で同じ解決規則を使います。
func (m *PlayerDataMasters) ProfileNames(classEmblemID, classEmblemBaseID *int, possessionID int) ProfileMasterNames {
	// ポゼッションは公開契約上必ず名称を持つため、解決できない場合は既定値にします。
	names := ProfileMasterNames{Possession: entity.PossessionNameNormal}
	if m == nil {
		return names
	}
	if classEmblemID != nil {
		for _, item := range m.ClassEmblems {
			if item.ID == *classEmblemID {
				names.ClassEmblem = &item.Name
				break
			}
		}
	}
	if classEmblemBaseID != nil {
		for _, item := range m.ClassEmblemBases {
			if item.ID == *classEmblemBaseID {
				names.ClassEmblemBase = &item.Name
				break
			}
		}
	}
	for _, item := range m.Possessions {
		if item.ID == possessionID {
			names.Possession = item.Name
			break
		}
	}
	return names
}

// SongMasters は楽曲関連で必要になるマスタ集合です。
type SongMasters struct {
	CommonMasters
	Genres         map[string]master.Genre
	GenreNamesByID map[int]string
	Difficulties   map[string]master.ChartDifficulty
}

// DifficultySortOrderByID は難易度ID→SortOrderのマップを返します。
// レコード一覧をゲームの正規表示順（BASIC < ADVANCED < EXPERT < MASTER < ULTIMA）でソートする際に使用します。
func (m *SongMasters) DifficultySortOrderByID() map[int]int {
	if m == nil || len(m.Difficulties) == 0 {
		return nil
	}
	result := make(map[int]int, len(m.Difficulties))
	for _, d := range m.Difficulties {
		result[d.ID] = d.SortOrder
	}
	return result
}

// GoalMasters は目標機能で必要になるマスタ集合です。
type GoalMasters struct {
	AchievementTypesByCode map[string]Item
	AchievementTypesByID   map[int]string
	DifficultyNamesByID    map[int]string
	GenreNamesByID         map[int]string
	VersionsByID           map[int]Version
	NameFoldersByCode      map[string]NameFolder
	ClearLampNamesByID     map[int]string
	ComboLampNamesByID     map[int]string
}

// TransformGoalAttributes は目標属性に含まれるマスター名と内部IDを相互変換します。
// 移行ファイルとDB保存値で同じ変換規則を使うため、変換方向に応じたマップだけを受け取ります。
func TransformGoalAttributes(raw json.RawMessage, namesToIDs map[string]map[string]int, idsToNames map[string]map[int]string, toExternal bool) (json.RawMessage, error) {
	var attrs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &attrs); err != nil {
		return nil, err
	}
	for _, key := range []string{"diff", "genre", "ver"} {
		value, ok := attrs[key]
		if !ok {
			continue
		}
		var decoded any
		if err := json.Unmarshal(value, &decoded); err != nil {
			return nil, err
		}
		items := []any{decoded}
		isArray := false
		if array, ok := decoded.([]any); ok {
			items = array
			isArray = true
		}
		converted := make([]any, 0, len(items))
		for _, item := range items {
			if toExternal {
				number, ok := item.(float64)
				if !ok || number != float64(int(number)) {
					return nil, fmt.Errorf("goal attribute %s contains a non-integer ID", key)
				}
				name, ok := idsToNames[key][int(number)]
				if !ok {
					return nil, fmt.Errorf("goal attribute %s contains an unknown ID", key)
				}
				converted = append(converted, name)
				continue
			}
			name, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("goal attribute %s must contain master names: expected string", key)
			}
			id, ok := namesToIDs[key][name]
			if !ok {
				return nil, fmt.Errorf("goal attribute %s contains an unknown master name", key)
			}
			converted = append(converted, id)
		}
		var normalized any = converted
		if !isArray && len(converted) == 1 {
			normalized = converted[0]
		}
		encoded, err := json.Marshal(normalized)
		if err != nil {
			return nil, err
		}
		attrs[key] = encoded
	}
	return json.Marshal(attrs)
}

// MasterDataMasters はマスタデータAPIで必要になるマスタ集合です。
type MasterDataMasters struct {
	NameFolders      map[string]NameFolder
	Genres           map[string]master.Genre
	Difficulties     map[string]master.ChartDifficulty
	AccountTypes     map[string]master.AccountType
	Versions         map[int]Version
	AchievementTypes map[string]Item
	ClassEmblems     map[string]master.ClassEmblem
	ClassEmblemBases map[string]master.ClassEmblemBase
	ClearLamps       map[string]master.ClearLampType
	ComboLamps       map[string]master.ComboLampType
	FullChains       map[string]master.FullChainType
	Slots            map[string]master.Slot
	HonorTypes       map[string]master.HonorType
	Possessions      map[string]master.Possession
}

// NameFolder は楽曲名順フォルダのマスタ項目です。
type NameFolder struct {
	ID        int
	Code      string
	Name      string
	SortOrder int
}
