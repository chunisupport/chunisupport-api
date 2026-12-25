package goalcondition

import (
	"cmp"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo"
)

var ErrInvalidAttributes = errors.New("invalid goal attributes")

// ConstRange は譜面定数の範囲です。
type ConstRange struct {
	Min Field[float64]
	Max Field[float64]
}

// AttributesFields は対象譜面の絞り込み条件が取り得る項目の全体です。
type AttributesFields struct {
	DifficultyIDs   Selection[int]
	GenreIDs        Selection[int]
	VersionIDs      Selection[int]
	NameFolderCodes Selection[string]
	Const           Field[ConstRange]
	ConstFilterMode Field[string]
	ChartTarget     Field[string]
}

// AttributeMasters は絞り込み条件が参照するマスタの照会です。
type AttributeMasters struct {
	HasDifficulty func(id int) bool
	HasGenre      func(id int) bool
	HasVersion    func(id int) bool
	// NameFolderSortOrder は楽曲名順フォルダの表示順と、存在するかどうかを返します。
	NameFolderSortOrder func(code string) (int, bool)
}

// Attributes は目標の対象譜面を絞り込む条件です。
type Attributes struct {
	fields       AttributesFields
	unrecognized string
}

// NewAttributes は絞り込み条件を検証し、保存用の形へ正規化して生成します。
// 選択項目は並べ替え・重複除去を行い、譜面定数の範囲は省略された上下限を補完します。
func NewAttributes(achievementType AchievementType, fields AttributesFields, masters AttributeMasters) (Attributes, error) {
	// 虹枠は楽曲単位で数えるため、譜面単位の条件は指定できない。
	if achievementType == RainbowCount &&
		(fields.DifficultyIDs.IsPresent() || fields.Const.IsPresent() || fields.ConstFilterMode.IsPresent() || fields.ChartTarget.IsPresent()) {
		return Attributes{}, ErrInvalidAttributes
	}
	if fields.ChartTarget.IsPresent() {
		if target, _ := fields.ChartTarget.Get(); target != constants.GoalChartTargetOP || fields.DifficultyIDs.IsPresent() {
			return Attributes{}, ErrInvalidAttributes
		}
	}
	if fields.ConstFilterMode.IsPresent() {
		if mode, _ := fields.ConstFilterMode.Get(); mode != constants.GoalConstFilterModeLevel && mode != constants.GoalConstFilterModeNumber {
			return Attributes{}, ErrInvalidAttributes
		}
	}
	if constRange, ok := fields.Const.Get(); ok {
		normalized, err := normalizeConstRange(constRange)
		if err != nil {
			return Attributes{}, err
		}
		fields.Const = Value(normalized)
	}

	var err error
	if fields.DifficultyIDs, err = normalizeSelection(fields.DifficultyIDs, masters.HasDifficulty, cmp.Compare[int]); err != nil {
		return Attributes{}, err
	}
	if fields.GenreIDs, err = normalizeSelection(fields.GenreIDs, masters.HasGenre, cmp.Compare[int]); err != nil {
		return Attributes{}, err
	}
	if fields.VersionIDs, err = normalizeSelection(fields.VersionIDs, masters.HasVersion, cmp.Compare[int]); err != nil {
		return Attributes{}, err
	}
	hasNameFolder := func(code string) bool {
		_, ok := masters.NameFolderSortOrder(code)
		return ok
	}
	compareNameFolders := func(a, b string) int {
		orderA, _ := masters.NameFolderSortOrder(a)
		orderB, _ := masters.NameFolderSortOrder(b)
		return cmp.Or(cmp.Compare(orderA, orderB), cmp.Compare(a, b))
	}
	if fields.NameFolderCodes, err = normalizeSelection(fields.NameFolderCodes, hasNameFolder, compareNameFolders); err != nil {
		return Attributes{}, err
	}
	return Attributes{fields: fields}, nil
}

// RestoreAttributes は保存済みの絞り込み条件を復元します。
// マスタや検証規則の変更後も過去の目標を同じ形で返せるよう、検証と正規化は行いません。
func RestoreAttributes(fields AttributesFields) Attributes {
	return Attributes{fields: fields}
}

// RestoreUnrecognizedAttributes は現行の項目では表せない保存値を復元します。
// 用途は RestoreUnrecognizedParams と同じです。
func RestoreUnrecognizedAttributes(source string) Attributes {
	return Attributes{unrecognized: source}
}

// Fields は絞り込み条件の項目を返します。
func (a Attributes) Fields() AttributesFields {
	return a.fields
}

// Unrecognized は現行の項目では表せない保存値と、該当するかどうかを返します。
func (a Attributes) Unrecognized() (string, bool) {
	return a.unrecognized, a.unrecognized != ""
}

func normalizeSelection[T comparable](selection Selection[T], exists func(T) bool, compare func(a, b T) int) (Selection[T], error) {
	if !selection.IsPresent() {
		return selection, nil
	}
	if len(selection.values) == 0 {
		return Selection[T]{}, ErrInvalidAttributes
	}
	for _, value := range selection.values {
		if !exists(value) {
			return Selection[T]{}, ErrInvalidAttributes
		}
	}
	return selection.normalize(compare), nil
}

func normalizeConstRange(constRange ConstRange) (ConstRange, error) {
	minConst, hasMin := constRange.Min.Get()
	if !hasMin {
		minConst = constants.ChartConstMin
	}
	maxConst, hasMax := constRange.Max.Get()
	if !hasMax {
		maxConst = constants.ChartConstMax
	}
	if !vo.IsScale(minConst, 1) || !vo.IsScale(maxConst, 1) ||
		minConst < constants.ChartConstMin || maxConst > constants.ChartConstMax || minConst > maxConst {
		return ConstRange{}, ErrInvalidAttributes
	}
	return ConstRange{Min: Value(minConst), Max: Value(maxConst)}, nil
}
