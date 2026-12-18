package service

import (
	"slices"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

const (
	// DifficultyIDBasic はBASIC難易度のマスターIDです。
	DifficultyIDBasic = entity.DifficultyIDBasic
	// DifficultyIDAdvanced はADVANCED難易度のマスターIDです。
	DifficultyIDAdvanced = entity.DifficultyIDAdvanced
	// DifficultyIDExpert はEXPERT難易度のマスターIDです。
	DifficultyIDExpert = entity.DifficultyIDExpert
	// DifficultyIDMaster はMASTER難易度のマスターIDです。
	DifficultyIDMaster = entity.DifficultyIDMaster
	// DifficultyIDUltima はULTIMA難易度のマスターIDです。
	DifficultyIDUltima = entity.DifficultyIDUltima
)

const (
	playerRatingSlotCount = 50
)

const (
	playerRecordScoreMax     = 1010000
	playerRecordScoreSSSPlus = 1009000
	playerRecordScoreSSS     = 1007500
	playerRecordScoreSSPlus  = 1005000
	playerRecordScoreSS      = 1000000
	playerRecordScoreSPlus   = 990000
	playerRecordScoreS       = 975000
)

// ランプ統計は「そのランプ以上」の累積件数なので、ランプ名を強さの順位へ変換して比較する。
const (
	_ = iota // どのランプ統計にも含めない順位（FAILED・CLEAR、フルチェインなし）
	lampRankFirst
	lampRankSecond
	lampRankThird
	lampRankFourth
)

// clearLampAchievementRanks はクリアランプ名を HARD 以上の強さの順位へ変換します。FAILED・CLEAR は含めず順位0として扱います。
var clearLampAchievementRanks = map[string]int{
	"HARD":        lampRankFirst,
	"BRAVE":       lampRankSecond,
	"ABSOLUTE":    lampRankThird,
	"CATASTROPHY": lampRankFourth,
}

// fullChainAchievementRanks はフルチェイン名を GOLD 以上の強さの順位へ変換します。
var fullChainAchievementRanks = map[string]int{
	"FULL CHAIN GOLD":              lampRankFirst,
	"FULL CHAIN PLATINUM":          lampRankSecond,
	constants.FullChainRainbowName: lampRankThird,
}

var playerRecordDifficultyNames = [...]string{"BASIC", "ADVANCED", "EXPERT", "MASTER", "ULTIMA"}

// IsExactStandardDifficulty は大文字正規形の通常難易度だけを許可します。
func IsExactStandardDifficulty(name string) bool {
	for _, difficulty := range playerRecordDifficultyNames {
		if name == difficulty {
			return true
		}
	}
	return false
}

const playerRecordStatisticsWorldsendName = "WE"

var playerRecordStatisticsGroupNames = [...]string{"BASIC", "ADVANCED", "EXPERT", "MASTER", "ULTIMA", playerRecordStatisticsWorldsendName}

const (
	// comboLampAllJustice は ALL JUSTICE のコンボランプIDです。
	comboLampAllJustice = 3
	// comboLampFullCombo は FULL COMBO のコンボランプIDです。
	comboLampFullCombo = 2
)

var difficultyNamesByID = map[int]string{
	DifficultyIDBasic:    "BASIC",
	DifficultyIDAdvanced: "ADVANCED",
	DifficultyIDExpert:   "EXPERT",
	DifficultyIDMaster:   "MASTER",
	DifficultyIDUltima:   "ULTIMA",
}

// DifficultyNameByID は難易度IDに対応する難易度名を返します。
func DifficultyNameByID(difficultyID int) (string, bool) {
	name, ok := difficultyNamesByID[difficultyID]
	return name, ok
}

// DifficultySortOrder は難易度名（BASIC〜ULTIMA、WE）の表示順を返します。
// 定義外の値は ok=false を返します。
func DifficultySortOrder(name string) (int, bool) {
	idx := slices.Index(playerRecordStatisticsGroupNames[:], name)
	return idx, idx >= 0
}
