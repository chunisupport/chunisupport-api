package service

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculatePlayerRecordStatistics_全体と難易度別に累積集計する(t *testing.T) {
	// Given
	records := []*entity.PlayerRecord{
		newStatisticsRecord(t, "BASIC", 1010000, "CLEAR", "ALL JUSTICE", "FULL CHAIN GOLD"),
		newStatisticsRecord(t, "MASTER", 1008999, "FAILED", "FULL COMBO", "NONE"),
		newStatisticsRecord(t, "ULTIMA", 1000000, "CLEAR", "NONE", "FULL CHAIN PLATINUM"),
	}
	worldsendRecords := []*entity.PlayerWorldsendRecord{
		newWorldsendStatisticsRecord(t, 1009000, "HARD", "FULL COMBO", "FULL CHAIN GOLD"),
	}

	// When
	result, err := CalculatePlayerRecordStatistics(records, worldsendRecords)

	// Then
	require.NoError(t, err)
	assert.Equal(t, int64(3018999), result.Overall.TotalHighScore)
	assert.Equal(t, RecordAchievementStatistics{AJ: 1, FC: 2, CLR: 2, FCH: 2, MAX: 1, SSSPlus: 1, SSS: 2, SSPlus: 2, SS: 3, SPlus: 3, S: 3, LampAchievements: LampAchievements{FCHPlatinum: 1}}, result.Overall.Achievements)
	assert.Equal(t, int64(1010000), result.ByDifficulty["BASIC"].TotalHighScore)
	assert.Equal(t, int64(1008999), result.ByDifficulty["MASTER"].TotalHighScore)
	assert.Equal(t, int64(1009000), result.ByDifficulty["WE"].TotalHighScore)
	assert.Equal(t, RecordAchievementStatistics{FC: 1, CLR: 1, FCH: 1, SSSPlus: 1, SSS: 1, SSPlus: 1, SS: 1, SPlus: 1, S: 1, LampAchievements: LampAchievements{Hard: 1}}, result.ByDifficulty["WE"].Achievements)
	assert.Len(t, result.ByDifficulty, 6)
	assert.Zero(t, result.ByDifficulty["ADVANCED"].TotalHighScore)
}

func TestCalculatePlayerRecordStatistics_鉑から虹に変わってもFCH件数を維持する(t *testing.T) {
	standard := newStatisticsRecord(t, "MASTER", 1009000, "CLEAR", "ALL JUSTICE", "FULL CHAIN PLATINUM")
	worldsend := newWorldsendStatisticsRecord(t, 1009000, "CLEAR", "ALL JUSTICE", "FULL CHAIN PLATINUM")
	before, err := CalculatePlayerRecordStatistics([]*entity.PlayerRecord{standard}, []*entity.PlayerWorldsendRecord{worldsend})
	require.NoError(t, err)

	standard.FullChain = &entity.FullChainType{Name: "FULL CHAIN RAINBOW"}
	worldsend.FullChain = &entity.FullChainType{Name: "FULL CHAIN RAINBOW"}
	after, err := CalculatePlayerRecordStatistics([]*entity.PlayerRecord{standard}, []*entity.PlayerWorldsendRecord{worldsend})
	require.NoError(t, err)

	assert.Equal(t, 1, after.Overall.Achievements.FCH)
	assert.Equal(t, 1, after.ByDifficulty["MASTER"].Achievements.FCH)
	assert.Equal(t, 1, after.ByDifficulty["WE"].Achievements.FCH)
	// RAINBOW の件数だけが増え、それ以外の集計は変わらない
	assert.Equal(t, 1, after.Overall.Achievements.FCHRainbow)
	after.Overall.Achievements.FCHRainbow = 0
	for _, group := range []string{"MASTER", "WE"} {
		stats := after.ByDifficulty[group]
		assert.Equal(t, 1, stats.Achievements.FCHRainbow)
		stats.Achievements.FCHRainbow = 0
		after.ByDifficulty[group] = stats
	}
	assert.Equal(t, before, after)
}

func TestCalculatePlayerRecordStatistics_ランプ別にそのランプ以上の件数を集計する(t *testing.T) {
	tests := []struct {
		name string
		// Given: 1譜面のランプ
		clearLamp string
		fullChain string
		// Then: ランプ別の累積件数
		expected LampAchievements
	}{
		{name: "CLEARとNONEはどのランプにも含めない", clearLamp: "CLEAR", fullChain: "NONE", expected: LampAchievements{}},
		{name: "HARD", clearLamp: "HARD", fullChain: "NONE", expected: LampAchievements{Hard: 1}},
		{name: "BRAVEはHARDにも含める", clearLamp: "BRAVE", fullChain: "NONE", expected: LampAchievements{Hard: 1, Brave: 1}},
		{name: "ABSOLUTEはBRAVEとHARDにも含める", clearLamp: "ABSOLUTE", fullChain: "NONE", expected: LampAchievements{Hard: 1, Brave: 1, Absolute: 1}},
		{name: "CATASTROPHYはすべてのクリアランプに含める", clearLamp: "CATASTROPHY", fullChain: "NONE", expected: LampAchievements{Hard: 1, Brave: 1, Absolute: 1, Catastrophy: 1}},
		{name: "FULL CHAIN GOLDはPLATINUM以上に含めない", clearLamp: "FAILED", fullChain: "FULL CHAIN GOLD", expected: LampAchievements{}},
		{name: "FULL CHAIN PLATINUM", clearLamp: "FAILED", fullChain: "FULL CHAIN PLATINUM", expected: LampAchievements{FCHPlatinum: 1}},
		{name: "FULL CHAIN RAINBOWはPLATINUM以上にも含める", clearLamp: "FAILED", fullChain: "FULL CHAIN RAINBOW", expected: LampAchievements{FCHPlatinum: 1, FCHRainbow: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			record := newStatisticsRecord(t, "MASTER", 1000000, tt.clearLamp, "NONE", tt.fullChain)
			worldsend := newWorldsendStatisticsRecord(t, 1000000, tt.clearLamp, "NONE", tt.fullChain)

			// When
			result, err := CalculatePlayerRecordStatistics([]*entity.PlayerRecord{record}, []*entity.PlayerWorldsendRecord{worldsend})

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result.Overall.Achievements.LampAchievements)
			assert.Equal(t, tt.expected, result.ByDifficulty["MASTER"].Achievements.LampAchievements)
			assert.Equal(t, tt.expected, result.ByDifficulty["WE"].Achievements.LampAchievements)
		})
	}
}

func TestLampAchievements_Add_負の件数で登録前のランプを差し引く(t *testing.T) {
	// Given
	var delta LampAchievements

	// When
	delta.Add("ABSOLUTE", "FULL CHAIN RAINBOW", 1)
	delta.Add("HARD", "FULL CHAIN GOLD", -1)

	// Then
	assert.Equal(t, LampAchievements{FCHPlatinum: 1, FCHRainbow: 1, Brave: 1, Absolute: 1}, delta)
}

func TestCalculatePlayerRecordStatistics_スコア境界値を集計する(t *testing.T) {
	tests := []struct {
		name     string
		score    uint32
		expected RecordAchievementStatistics
	}{
		{name: "MAX", score: 1010000, expected: RecordAchievementStatistics{MAX: 1, SSSPlus: 1, SSS: 1, SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "MAX直前", score: 1009999, expected: RecordAchievementStatistics{SSSPlus: 1, SSS: 1, SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "SSS+境界", score: 1009000, expected: RecordAchievementStatistics{SSSPlus: 1, SSS: 1, SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "SSS+直前", score: 1008999, expected: RecordAchievementStatistics{SSS: 1, SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "SSS境界", score: 1007500, expected: RecordAchievementStatistics{SSS: 1, SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "SSS直前", score: 1007499, expected: RecordAchievementStatistics{SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "SS+境界", score: 1005000, expected: RecordAchievementStatistics{SSPlus: 1, SS: 1, SPlus: 1, S: 1}},
		{name: "SS+直前", score: 1004999, expected: RecordAchievementStatistics{SS: 1, SPlus: 1, S: 1}},
		{name: "SS境界", score: 1000000, expected: RecordAchievementStatistics{SS: 1, SPlus: 1, S: 1}},
		{name: "SS直前", score: 999999, expected: RecordAchievementStatistics{SPlus: 1, S: 1}},
		{name: "S+境界", score: 990000, expected: RecordAchievementStatistics{SPlus: 1, S: 1}},
		{name: "S+直前", score: 989999, expected: RecordAchievementStatistics{S: 1}},
		{name: "S境界", score: 975000, expected: RecordAchievementStatistics{S: 1}},
		{name: "S未満", score: 974999, expected: RecordAchievementStatistics{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			record := newStatisticsRecord(t, "EXPERT", tt.score, "FAILED", "NONE", "NONE")

			// When
			result, err := CalculatePlayerRecordStatistics([]*entity.PlayerRecord{record}, nil)

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result.Overall.Achievements)
		})
	}
}

func TestCalculatePlayerRecordStatistics_不正な関連情報を拒否する(t *testing.T) {
	tests := []struct {
		name   string
		record *entity.PlayerRecord
	}{
		{name: "nilレコード", record: nil},
		{name: "未知の難易度", record: newStatisticsRecord(t, "WORLD'S END", 1000000, "CLEAR", "NONE", "NONE")},
		{name: "コンボランプ欠損", record: func() *entity.PlayerRecord {
			r := newStatisticsRecord(t, "MASTER", 1000000, "CLEAR", "NONE", "NONE")
			r.ComboLamp = nil
			return r
		}()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			_, err := CalculatePlayerRecordStatistics([]*entity.PlayerRecord{tt.record}, nil)

			// Then
			assert.Error(t, err)
		})
	}
}

func TestCalculatePlayerRecordStatistics_WEクリアランプ欠損を拒否する(t *testing.T) {
	// Given
	record := newWorldsendStatisticsRecord(t, 1009000, "HARD", "FULL COMBO", "FULL CHAIN GOLD")
	record.ClearLamp = nil

	// When
	_, err := CalculatePlayerRecordStatistics(nil, []*entity.PlayerWorldsendRecord{record})

	// Then
	assert.Error(t, err)
}

func newWorldsendStatisticsRecord(t *testing.T, value uint32, clearLamp string, comboLamp string, fullChain string) *entity.PlayerWorldsendRecord {
	t.Helper()
	recordScore, err := score.NewScore(value)
	require.NoError(t, err)
	return &entity.PlayerWorldsendRecord{
		Score:     recordScore,
		ClearLamp: &entity.ClearLampType{Name: clearLamp},
		ComboLamp: &entity.ComboLampType{Name: comboLamp},
		FullChain: &entity.FullChainType{Name: fullChain},
	}
}

func newStatisticsRecord(t *testing.T, difficulty string, value uint32, clearLamp string, comboLamp string, fullChain string) *entity.PlayerRecord {
	t.Helper()
	recordScore, err := score.NewScore(value)
	require.NoError(t, err)
	return &entity.PlayerRecord{
		Score:           recordScore,
		ChartDifficulty: &entity.ChartDifficulty{Name: difficulty},
		ClearLamp:       &entity.ClearLampType{Name: clearLamp},
		ComboLamp:       &entity.ComboLampType{Name: comboLamp},
		FullChain:       &entity.FullChainType{Name: fullChain},
	}
}
