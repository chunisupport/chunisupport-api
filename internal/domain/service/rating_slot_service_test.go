package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRatingSlots_本枠と候補枠を決定的に選出する(t *testing.T) {
	records := make([]RatingSlotRecord, 0, 33)
	for i := 1; i <= 33; i++ {
		score := uint32(1_000_000)
		if i <= 30 {
			score = 1_008_998
		}
		records = append(records, RatingSlotRecord{
			ChartID:       i,
			Score:         score,
			ChartConst:    15,
			OfficialIndex: uint64(i),
		})
	}

	result := BuildRatingSlots(records, 30, 10)

	require.Len(t, result.Main, 30)
	assert.Equal(t, 1, result.Main[0].ChartID)
	assert.Equal(t, 30, result.Main[29].ChartID)
	require.Len(t, result.Candidates, 3)
	assert.Equal(t, []int{31, 32, 33}, []int{
		result.Candidates[0].ChartID,
		result.Candidates[1].ChartID,
		result.Candidates[2].ChartID,
	})
}

func TestBuildRatingSlots_本枠下限が1008999点なら同定数の譜面は候補外(t *testing.T) {
	// Given: 同じ譜面定数で、1,008,999点の譜面が本枠の下限になる。
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_008_999, ChartConst: 15, OfficialIndex: 1},
		{ChartID: 2, Score: 1_008_000, ChartConst: 15, OfficialIndex: 2},
	}

	// When
	result := BuildRatingSlots(records, 1, 10)

	// Then: 2曲目はSSS+を取っても並べ替え用レートが本枠下限と同値になる。
	require.Len(t, result.Main, 1)
	assert.Equal(t, 1, result.Main[0].ChartID)
	assert.Empty(t, result.Candidates)
}

func TestBuildRatingSlots_SSSPlus済みと仮定しても本枠に入れない譜面は候補外(t *testing.T) {
	records := make([]RatingSlotRecord, 0, 32)
	for i := 1; i <= 30; i++ {
		records = append(records, RatingSlotRecord{ChartID: i, Score: 1_009_000, ChartConst: 15, OfficialIndex: uint64(i)})
	}
	records = append(records,
		RatingSlotRecord{ChartID: 31, Score: 1_008_999, ChartConst: 10, OfficialIndex: 31},
		RatingSlotRecord{ChartID: 32, Score: 1_009_000, ChartConst: 16, OfficialIndex: 32},
	)

	result := BuildRatingSlots(records, 30, 10)

	assert.Empty(t, result.Candidates)
}

func TestBuildRatingSlots_SSSPlus仮定レートが本枠下限と同値なら候補外(t *testing.T) {
	records := make([]RatingSlotRecord, 0, 31)
	for i := 1; i <= 30; i++ {
		records = append(records, RatingSlotRecord{
			ChartID:       i,
			Score:         1_009_000,
			ChartConst:    15.3,
			OfficialIndex: uint64(i),
		})
	}
	records = append(records, RatingSlotRecord{
		ChartID:       31,
		Score:         1_008_999,
		ChartConst:    15.3,
		OfficialIndex: 31,
	})

	result := BuildRatingSlots(records, 30, 10)

	assert.Empty(t, result.Candidates)
}

func TestBuildRatingSlots_SSSPlus仮定レートが本枠下限を上回れば候補になる(t *testing.T) {
	records := make([]RatingSlotRecord, 0, 31)
	for i := 1; i <= 30; i++ {
		records = append(records, RatingSlotRecord{
			ChartID:       i,
			Score:         1_009_000,
			ChartConst:    15.3,
			OfficialIndex: uint64(i),
		})
	}
	records = append(records, RatingSlotRecord{
		ChartID:       31,
		Score:         1_000_000,
		ChartConst:    15.4,
		OfficialIndex: 31,
	})

	result := BuildRatingSlots(records, 30, 10)

	require.Len(t, result.Candidates, 1)
	assert.Equal(t, 31, result.Candidates[0].ChartID)
}

func TestEntersMainSlotAt(t *testing.T) {
	// 本枠は定数15.0・SSS（1,007,500点 = 17.00）の譜面を1件と、それより高い譜面で埋める。
	fullMain := make([]RatingSlotRecord, 0, 30)
	for i := 1; i < 30; i++ {
		fullMain = append(fullMain, RatingSlotRecord{ChartID: i, Score: 1_009_000, ChartConst: 15.5})
	}
	fullMain = append(fullMain, RatingSlotRecord{ChartID: 30, Score: 1_007_500, ChartConst: 15})

	tests := []struct {
		name string
		// Given
		record RatingSlotRecord
		main   []RatingSlotRecord
		// Then
		expected bool
	}{
		{
			name:     "SSSを達成したときのレートが本枠下限を上回れば入る",
			record:   RatingSlotRecord{Score: 1_000_000, ChartConst: 15.1},
			main:     fullMain,
			expected: true,
		},
		{
			name:     "SSSを達成したときのレートが本枠下限と同値なら入らない",
			record:   RatingSlotRecord{Score: 1_000_000, ChartConst: 15},
			main:     fullMain,
			expected: false,
		},
		{
			name:     "すでにSSS以上の譜面は伸ばしても判定が変わらないため対象外",
			record:   RatingSlotRecord{Score: 1_007_500, ChartConst: 15.4},
			main:     fullMain,
			expected: false,
		},
		{
			name:     "本枠が埋まっていなければSSSを達成すれば必ず入る",
			record:   RatingSlotRecord{Score: 1_000_000, ChartConst: 1},
			main:     fullMain[:29],
			expected: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			result := EntersMainSlotAt(tt.record, tt.main, 30, 1_007_500)

			// Then
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestAggregateOfficialRating_公式本枠が各1件でも規定枠数で平均する(t *testing.T) {
	stats := AggregateOfficialRating(
		[]RatingSlotRecord{{Score: 1_009_000, ChartConst: 15}},
		[]RatingSlotRecord{{Score: 1_009_000, ChartConst: 14}},
	)

	assert.Equal(t, 0.666, stats.PlayerRating)
	assert.Equal(t, 0.5716, stats.BestAverage)
	assert.Equal(t, 0.8075, stats.NewAverage)
}

func TestBuildRatingSlots_レート定数スコアが同じ時は公式IDを数値昇順で並べる(t *testing.T) {
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_009_000, ChartConst: 15, OfficialIndex: 10},
		{ChartID: 2, Score: 1_009_000, ChartConst: 15, OfficialIndex: 2},
	}
	result := BuildRatingSlots(records, 2, 10)
	assert.Equal(t, []int{2, 1}, []int{result.Main[0].ChartID, result.Main[1].ChartID})
}

func TestBuildRatingSlots_レートと定数が同じでSSSPlus未満の時はスコア昇順で並ぶ(t *testing.T) {
	// Given: 1,009,000点未満で単曲レート(17.00)・定数(15.0)が同じ2譜面
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_007_550, ChartConst: 15, OfficialIndex: 1},
		{ChartID: 2, Score: 1_007_500, ChartConst: 15, OfficialIndex: 2},
	}

	// When
	result := BuildRatingSlots(records, 2, 10)

	// Then: 公式IDよりスコアの低さが優先される
	assert.Equal(t, []int{2, 1}, []int{result.Main[0].ChartID, result.Main[1].ChartID})
}

func TestBuildRatingSlots_SSSPlus同士でレートと定数が同じ時は公式ID昇順で並ぶ(t *testing.T) {
	// Given: 両方とも1,009,000点以上で単曲レート(17.15)・定数(15.0)が同じ2譜面
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_009_078, ChartConst: 15, OfficialIndex: 2089},
		{ChartID: 2, Score: 1_009_617, ChartConst: 15, OfficialIndex: 2060},
	}

	// When
	result := BuildRatingSlots(records, 2, 10)

	// Then: 1,009,000点以上のスコア差は無視され、公式IDの昇順で並ぶ
	assert.Equal(t, []int{2, 1}, []int{result.Main[0].ChartID, result.Main[1].ChartID})
}

func TestBuildRatingSlots_1008999点はSSSPlus相当レートかつ低スコア扱いで先に来る(t *testing.T) {
	// Given: 同定数(15.0)の 1,008,998点 / 1,008,999点 / 1,009,000点
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_009_000, ChartConst: 15, OfficialIndex: 1},
		{ChartID: 2, Score: 1_008_998, ChartConst: 15, OfficialIndex: 2},
		{ChartID: 3, Score: 1_008_999, ChartConst: 15, OfficialIndex: 3},
	}

	// When
	result := BuildRatingSlots(records, 3, 10)

	// Then: 1,008,999点(並べ替えレート17.15・低スコア) -> 1,009,000点(17.15) -> 1,008,998点(17.14) の順になる
	assert.Equal(t, []int{3, 1, 2}, []int{result.Main[0].ChartID, result.Main[1].ChartID, result.Main[2].ChartID})
}

func TestBuildRatingSlots_900000から974999点は最後に小数第2位で切り捨てて並べる(t *testing.T) {
	// Given:
	// ChartID 1: 定数14.0・950,100点 -> 14.0 + (950,100 - 975,000) / 15,000 = 12.34（途中切り捨てだと12.33）
	// ChartID 2: 定数15.0・935,050点 -> 15.0 + (935,050 - 975,000) / 15,000 = 12.336... -> 12.33
	records := []RatingSlotRecord{
		{ChartID: 2, Score: 935_050, ChartConst: 15.0, OfficialIndex: 1},
		{ChartID: 1, Score: 950_100, ChartConst: 14.0, OfficialIndex: 2},
	}

	// When
	result := BuildRatingSlots(records, 2, 10)

	// Then: 並べ替えレートが 12.34 > 12.33 となる ChartID 1 が先に来る
	assert.Equal(t, []int{1, 2}, []int{result.Main[0].ChartID, result.Main[1].ChartID})
}

func TestBuildRatingSlots_レートとスコアが同じ時は定数降順で並ぶ(t *testing.T) {
	// Given: 500,000点はどの定数でも単曲レートが0になるため、レートとスコアが同じで定数だけが違う
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 500_000, ChartConst: 13, OfficialIndex: 1},
		{ChartID: 2, Score: 500_000, ChartConst: 14, OfficialIndex: 2},
	}

	// When
	result := BuildRatingSlots(records, 2, 10)

	// Then: 公式ID順より定数の高さが優先される
	assert.Equal(t, []int{2, 1}, []int{result.Main[0].ChartID, result.Main[1].ChartID})
}

func TestAggregateOfficialRating_両枠とも空のときはゼロを返す(t *testing.T) {
	// Given: ベスト枠も新曲枠も空（データ連携直後の状態）
	// When: 公式レーティングを集計する
	got := AggregateOfficialRating(nil, nil)

	// Then: ゼロ除算にならず三値すべて0になる
	assert.Equal(t, RatingStats{PlayerRating: 0, BestAverage: 0, NewAverage: 0}, got)
}

func TestBuildRatingSlots_候補枠は上限件数で切り詰めて単曲レート順に残す(t *testing.T) {
	// Given: 本枠2件（SSS+・定数15.0 → 単曲17.15）と候補相当4件（SS・定数15.1〜15.4 → 単曲16.10〜16.40）
	// 候補相当のSSS+仮定レート（定数+2.15 = 17.25〜17.55）は本枠下限17.15を上回る
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_009_000, ChartConst: 15.0, OfficialIndex: 1},
		{ChartID: 2, Score: 1_009_000, ChartConst: 15.0, OfficialIndex: 2},
		{ChartID: 3, Score: 1_000_000, ChartConst: 15.4, OfficialIndex: 3},
		{ChartID: 4, Score: 1_000_000, ChartConst: 15.3, OfficialIndex: 4},
		{ChartID: 5, Score: 1_000_000, ChartConst: 15.2, OfficialIndex: 5},
		{ChartID: 6, Score: 1_000_000, ChartConst: 15.1, OfficialIndex: 6},
	}

	// When: 本枠2・候補枠2で選出する
	result := BuildRatingSlots(records, 2, 2)

	// Then: 本枠は単曲レート上位2件、候補枠は単曲レート順の上位2件に切り詰められる
	require.Len(t, result.Main, 2)
	assert.Equal(t, []int{1, 2}, []int{result.Main[0].ChartID, result.Main[1].ChartID})
	require.Len(t, result.Candidates, 2)
	assert.Equal(t, []int{3, 4}, []int{result.Candidates[0].ChartID, result.Candidates[1].ChartID})
}

func TestBuildRatingSlots_逆順入力でも単曲レート降順に並ぶ(t *testing.T) {
	// Given: 単曲レート昇順（SSS+・定数14.6〜15.0 → 単曲16.75〜17.15）の入力
	records := []RatingSlotRecord{
		{ChartID: 1, Score: 1_009_000, ChartConst: 14.6, OfficialIndex: 1},
		{ChartID: 2, Score: 1_009_000, ChartConst: 14.7, OfficialIndex: 2},
		{ChartID: 3, Score: 1_009_000, ChartConst: 14.8, OfficialIndex: 3},
		{ChartID: 4, Score: 1_009_000, ChartConst: 14.9, OfficialIndex: 4},
		{ChartID: 5, Score: 1_009_000, ChartConst: 15.0, OfficialIndex: 5},
	}

	// When: 全件を本枠として選出する
	result := BuildRatingSlots(records, 5, 10)

	// Then: 単曲レート降順に並び替わる
	require.Len(t, result.Main, 5)
	assert.Equal(t, []int{5, 4, 3, 2, 1}, []int{
		result.Main[0].ChartID,
		result.Main[1].ChartID,
		result.Main[2].ChartID,
		result.Main[3].ChartID,
		result.Main[4].ChartID,
	})
	assert.Empty(t, result.Candidates)
}

func TestBuildRatingSlots_本枠不足時は全件本枠で候補なし(t *testing.T) {
	result := BuildRatingSlots([]RatingSlotRecord{{ChartID: 1}}, 30, 10)
	assert.Len(t, result.Main, 1)
	assert.Empty(t, result.Candidates)
}

func TestFindCandidatesAboveMainThreshold(t *testing.T) {
	main := []RatingSlotRecord{
		{ChartID: 1, Score: 1_009_000, ChartConst: 15},
		{ChartID: 2, Score: 1_000_000, ChartConst: 15},
	}
	tests := []struct {
		name       string
		main       []RatingSlotRecord
		candidates []RatingSlotRecord
		expected   []int
	}{
		{
			name:       "本枠下限を上回る候補だけを返す",
			main:       main,
			candidates: []RatingSlotRecord{{ChartID: 3, Score: 1_005_000, ChartConst: 15}, {ChartID: 4, Score: 990_000, ChartConst: 15}},
			expected:   []int{3},
		},
		{
			name:       "本枠下限と同値なら返さない",
			main:       main,
			candidates: []RatingSlotRecord{{ChartID: 3, Score: 1_000_000, ChartConst: 15}},
			expected:   nil,
		},
		{
			name:       "並び替え用レートで比較するため1008999点はSSS+と同値として扱う",
			main:       []RatingSlotRecord{{ChartID: 1, Score: 1_009_000, ChartConst: 15}},
			candidates: []RatingSlotRecord{{ChartID: 3, Score: 1_008_999, ChartConst: 15}},
			expected:   nil,
		},
		{
			name:       "本枠が空なら比較しない",
			main:       nil,
			candidates: []RatingSlotRecord{{ChartID: 3, Score: 1_009_000, ChartConst: 15}},
			expected:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			result := FindCandidatesAboveMainThreshold(tt.main, tt.candidates)

			// Then
			var chartIDs []int
			for _, record := range result {
				chartIDs = append(chartIDs, record.ChartID)
			}
			assert.Equal(t, tt.expected, chartIDs)
		})
	}
}
