package goalcondition

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewParams(t *testing.T) {
	tests := []struct {
		name            string
		achievementType AchievementType
		fields          ParamsFields
		wantErr         error
	}{
		{name: "rank_countの件数", achievementType: RankCount, fields: ParamsFields{Score: Value(1009000), Count: Value(1)}},
		{name: "scoreは必須", achievementType: RankCount, fields: ParamsFields{Count: Value(1)}, wantErr: ErrInvalidParams},
		{name: "scoreのnullは不可", achievementType: ScoreCount, fields: ParamsFields{Score: Null[int]()}, wantErr: ErrInvalidParams},
		{name: "理論値を超えるscoreは不可", achievementType: ScoreCount, fields: ParamsFields{Score: Value(1010001)}, wantErr: ErrInvalidParams},
		{name: "件数0は不可", achievementType: ScoreCount, fields: ParamsFields{Score: Value(0), Count: Value(0)}, wantErr: ErrInvalidParams},
		{name: "残数0は可", achievementType: ScoreCount, fields: ParamsFields{Score: Value(0), Remaining: Value(0.0)}},
		{name: "件数系の小数の残数は不可", achievementType: RainbowCount, fields: ParamsFields{Remaining: Value(1.5)}, wantErr: ErrInvalidParams},
		{name: "残数と割合の同時指定は不可", achievementType: RainbowCount, fields: ParamsFields{Remaining: Value(1.0), Percent: Value(1.0)}, wantErr: ErrInvalidParams},
		{name: "nullは同時指定に数えない", achievementType: RainbowCount, fields: ParamsFields{Count: Null[int](), Remaining: Null[float64](), Percent: Value(1.0)}},
		{name: "rainbow_countはlampのnullも不可", achievementType: RainbowCount, fields: ParamsFields{Lamp: Null[string]()}, wantErr: ErrInvalidParams},
		{name: "hardlamp_countのランプ", achievementType: HardLampCount, fields: ParamsFields{Lamp: Value("CTS")}},
		{name: "別種別のランプは不可", achievementType: ComboLampCount, fields: ParamsFields{Lamp: Value("HRD")}, wantErr: ErrInvalidParams},
		{name: "fullchain_countのランプ", achievementType: FullChainCount, fields: ParamsFields{Lamp: Value("RAINBOW")}},
		{name: "rating_countの小数第2位", achievementType: RatingCount, fields: ParamsFields{Rating: Value(17.99)}},
		{name: "rating_countの小数第3位は不可", achievementType: RatingCount, fields: ParamsFields{Rating: Value(17.991)}, wantErr: ErrInvalidParams},
		{name: "avg_scoreはscoreのみ", achievementType: AvgScore, fields: ParamsFields{Score: Value(1), Count: Null[int]()}, wantErr: ErrInvalidParams},
		{name: "avg_scoreのnullは従来どおり可", achievementType: AvgScore, fields: ParamsFields{Score: Null[int]()}},
		{name: "avg_scoreの省略は不可", achievementType: AvgScore, wantErr: ErrInvalidParams},
		{name: "total_scoreの小数は不可", achievementType: TotalScore, fields: ParamsFields{Total: Value(1.5)}, wantErr: ErrInvalidParams},
		{name: "total_scoreの割合は小数桁数を制限しない", achievementType: TotalScore, fields: ParamsFields{Percent: Value(50.1234)}},
		{name: "overpower_valueの割合は小数第3位まで", achievementType: OverpowerValue, fields: ParamsFields{Percent: Value(50.1234)}, wantErr: ErrInvalidParams},
		{name: "overpower_percentのnullは従来どおり可", achievementType: OverpowerPercent, fields: ParamsFields{Total: Null[float64]()}},
		{name: "overpower_percentの省略は不可", achievementType: OverpowerPercent, wantErr: ErrInvalidParams},
		{name: "未知の成果種別", achievementType: "unknown", wantErr: ErrUnknownAchievementType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			params, err := NewParams(tt.achievementType, tt.fields)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.fields, params.Fields())
		})
	}
}

func TestNewAttributes_選択項目と定数範囲を正規化する(t *testing.T) {
	// Given
	folders := map[string]int{"ABCD": 1, "A": 7}
	exists := func(id int) bool { return id <= 4 }
	masters := AttributeMasters{
		HasDifficulty: exists,
		HasGenre:      exists,
		HasVersion:    exists,
		NameFolderSortOrder: func(code string) (int, bool) {
			order, ok := folders[code]
			return order, ok
		},
	}

	// When
	attributes, err := NewAttributes(ScoreCount, AttributesFields{
		DifficultyIDs:   List([]int{4, 3, 4}),
		GenreIDs:        List([]int{2, 2}),
		NameFolderCodes: List([]string{"A", "ABCD"}),
		Const:           Value(ConstRange{Min: Value(14.0)}),
	}, masters)

	// Then
	require.NoError(t, err)
	assert.Equal(t, AttributesFields{
		DifficultyIDs:   List([]int{3, 4}),
		GenreIDs:        Single(2),
		NameFolderCodes: List([]string{"ABCD", "A"}),
		Const:           Value(ConstRange{Min: Value(14.0), Max: Value(16.0)}),
	}, attributes.Fields())
}

func TestSelection_取得した値を変更しても元の選択に影響しない(t *testing.T) {
	// Given
	selection := List([]int{3, 4})

	// When
	selection.Values()[0] = 99

	// Then
	assert.Equal(t, []int{3, 4}, selection.Values())
}
