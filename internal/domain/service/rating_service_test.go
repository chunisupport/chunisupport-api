package service

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

// floatEquals は浮動小数点数の比較を行います（許容誤差: 1e-9）
func floatEquals(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestCalcSingleRating(t *testing.T) {
	tests := []struct {
		name       string
		score      uint32
		chartConst float64
		want       float64
	}{
		// SSS+ ボーダー
		{"SSS+ 理論値", 1010000, 15.0, 17.15},
		{"SSS+ ボーダー", 1009000, 15.0, 17.15},
		{"SSS 上限", 1008999, 15.0, 17.14},

		// SSS ボーダー
		{"SSS ボーダー", 1007500, 15.0, 17.0},
		{"SS+ 上限", 1007499, 15.0, 16.99},

		// SS+ ボーダー
		{"SS+ ボーダー", 1005000, 15.0, 16.5},
		{"SS 上限", 1004999, 15.0, 16.49},

		// SS ボーダー
		{"SS ボーダー", 1000000, 15.0, 16.0},
		{"S+ 上限", 999999, 15.0, 15.99},

		// S+ ボーダー
		{"S+ ボーダー", 990000, 15.0, 15.6},
		{"S 上限", 989999, 15.0, 15.59},

		// S ボーダー
		{"S ボーダー", 975000, 15.0, 15.0},
		{"AAA 上限", 974999, 15.0, 14.99},

		// AAA ボーダー
		{"AAA ボーダー", 950000, 15.0, 13.33},
		{"AA 上限", 949999, 15.0, 13.32},

		// AA ボーダー
		{"AA ボーダー", 925000, 15.0, 11.66},
		{"A 上限", 924999, 15.0, 11.66},

		// A ボーダー
		{"A ボーダー", 900000, 15.0, 10.0},
		{"A ボーダー直前", 899999, 15.0, 9.99},

		// BBB ボーダー
		{"BBB ボーダー", 800000, 15.0, 5.0},
		{"BBB ボーダー直前", 799999, 15.0, 4.99},

		// C ボーダー
		{"C ボーダー", 500000, 15.0, 0.0},
		{"C ボーダー直前", 499999, 15.0, 0.0},

		// D（0未満は0）
		{"D ランク", 400000, 15.0, 0.0},

		// 低定数での確認
		{"低定数 SSS+", 1009000, 10.0, 12.15},
		{"低定数 S", 975000, 10.0, 10.0},
		{"低定数 A", 900000, 10.0, 5.0},

		// 定数5以下の場合（BBB以下で特殊処理）
		{"定数5 A", 900000, 5.0, 0.0},
		{"定数4 BBB", 800000, 4.0, 0.0},

		// 低定数でもA以上はクランプのみで求める（BBB以下の特殊処理とは別）
		{"低定数3 A 負値クランプ", 900000, 3.0, 0.0},
		{"低定数3 AAA 正値維持", 950000, 3.0, 1.33},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalcSingleRating(tt.score, tt.chartConst)
			if !floatEquals(got, tt.want) {
				assert.Failf(t, "アサーション失敗", "CalcSingleRating(%d, %.1f) = %.6f, want %.6f", tt.score, tt.chartConst, got, tt.want)
			}
		})
	}
}

func TestCalcSingleRatingHundredths_整数単位で境界値を計算する(t *testing.T) {
	tests := []struct {
		name       string
		score      uint32
		chartConst float64
		want       int64
	}{
		{name: "SSS上限", score: 1_008_999, chartConst: 15.7, want: 1_784},
		{name: "AAAの150点未満を切り捨てる", score: 950_149, chartConst: 15.7, want: 1_403},
		{name: "BBBの端数を切り捨てる", score: 800_001, chartConst: 15.7, want: 535},
		{name: "Cの端数を切り捨てる", score: 500_001, chartConst: 15.7, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, calcSingleRatingHundredths(tt.score, tt.chartConst))
		})
	}
}

func TestCalcSingleOverpower(t *testing.T) {
	tests := []struct {
		name        string
		score       uint32
		chartConst  float64
		comboLampID int
		want        float64
	}{
		// AJC（理論値）: (15+2)*5 + (1010000-1007500)/2500*3.75 + 1.25 = 85 + 3.75 + 1.25 = 90.0
		// スコア==1010000の場合は+1.25が加算される（仕様: (譜面定数+3)×5）
		{"AJC 理論値", 1010000, 15.0, 3, 90.0},

		// SSS以上 + AJ: (15+2)*5 + (1009000-1007500)/2500*3.75 + 1.0 = 85 + 2.25 + 1.0 = 88.25
		{"SSS+ AJ", 1009000, 15.0, 3, 88.25},
		{"SSS AJ", 1007500, 15.0, 3, 86.0}, // 85 + 0 + 1.0 = 86

		// SSS以上 + FC
		{"SSS+ FC", 1009000, 15.0, 2, 87.75}, // 85 + 2.25 + 0.5 = 87.75
		{"SSS FC", 1007500, 15.0, 2, 85.5},   // 85 + 0 + 0.5 = 85.5

		// SSS以上 + ノーコンボ
		{"SSS+ NONE", 1009000, 15.0, 1, 87.25}, // 85 + 2.25 + 0 = 87.25
		{"SSS NONE", 1007500, 15.0, 1, 85.0},   // 85 + 0 + 0 = 85

		// S以上 + 各種コンボ
		{"S AJ", 975000, 15.0, 3, 76.0},   // 15*5 + 1.0 = 76
		{"S FC", 975000, 15.0, 2, 75.5},   // 15*5 + 0.5 = 75.5
		{"S NONE", 975000, 15.0, 1, 75.0}, // 15*5 = 75

		// SS
		{"SS AJ", 1000000, 15.0, 3, 81.0},   // (15+1)*5 + 1.0 = 81
		{"SS FC", 1000000, 15.0, 2, 80.5},   // (15+1)*5 + 0.5 = 80.5
		{"SS NONE", 1000000, 15.0, 1, 80.0}, // (15+1)*5 = 80

		// A～AAA（S未満なので0.05単位）
		// AAA: (15-5)*5 + (950000-900000)/75000*25 = 50 + 16.666... = 66.666... → 0.05単位で66.65
		{"AAA NONE", 950000, 15.0, 1, 66.65},
		{"A NONE", 900000, 15.0, 1, 50.0}, // (15-5)*5 = 50

		// 低スコア
		{"C NONE", 500000, 15.0, 1, 0.0},
		{"D NONE", 400000, 15.0, 1, 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalcSingleOverpower(tt.score, tt.chartConst, tt.comboLampID)
			if !floatEquals(got, tt.want) {
				assert.Failf(t, "アサーション失敗", "CalcSingleOverpower(%d, %.1f, %d) = %.6f, want %.6f", tt.score, tt.chartConst, tt.comboLampID, got, tt.want)
			}
		})
	}
}

func TestCalcSingleOverpowerThousandths_整数単位で精度調整する(t *testing.T) {
	tests := []struct {
		name        string
		score       uint32
		chartConst  float64
		comboLampID int
		want        int64
	}{
		{name: "S以上は5単位で切り捨てる", score: 1_007_501, chartConst: 15.4, comboLampID: 1, want: 87_000},
		{name: "S未満は50単位で切り捨てる", score: 950_000, chartConst: 15.0, comboLampID: 1, want: 66_650},
		{name: "理論値補正を整数で加算する", score: 1_010_000, chartConst: 15.4, comboLampID: 3, want: 92_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, calcSingleOverpowerThousandths(tt.score, tt.chartConst, tt.comboLampID))
		})
	}
}

func TestCalcSingleOverpower_WikiExample(t *testing.T) {
	// Wikiの例: 譜面定数15.4、スコア1,009,540、AJ
	// (15.4+2)×5+1.0+(1,009,540-1,007,500)×0.0015 = 87 + 1.0 + 3.06 = 91.06
	score := uint32(1009540)
	chartConst := 15.4
	comboLampID := 3 // AJ

	got := CalcSingleOverpower(score, chartConst, comboLampID)
	want := 91.06

	if !floatEquals(got, want) {
		assert.Failf(t, "アサーション失敗", "Wiki example: CalcSingleOverpower(%d, %.1f, %d) = %.6f, want %.6f", score, chartConst, comboLampID, got, want)
	}
}

func TestCalcSongMaxOP(t *testing.T) {
	tests := []struct {
		name          string
		maxChartConst float64
		want          float64
	}{
		{
			name:          "定数0の場合",
			maxChartConst: 0,
			want:          0,
		},
		{
			name:          "最大定数15.0で理論値を計算",
			maxChartConst: 15.0,
			want:          90,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalcSongMaxOP(tt.maxChartConst)
			if !floatEquals(got, tt.want) {
				assert.Failf(t, "アサーション失敗", "CalcSongMaxOP() = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

func TestCalcSingleOverpowerPercent(t *testing.T) {
	tests := []struct {
		name        string
		score       uint32
		chartConst  float64
		comboLampID int
		expected    float64
	}{
		{
			name:        "理論値の場合100%になる",
			score:       1010000,
			chartConst:  14.0,
			comboLampID: 3,
			expected:    100.0,
		},
		{
			name:        "譜面別理論値に対する割合を小数点以下5桁で切り捨てる",
			score:       1009000,
			chartConst:  14.0,
			comboLampID: 3,
			expected:    97.94117,
		},
		{
			name:        "譜面定数が0の場合0%になる",
			score:       1009000,
			chartConst:  0,
			comboLampID: 3,
			expected:    0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			actual := CalcSingleOverpowerPercent(tt.score, tt.chartConst, tt.comboLampID)

			// Then
			assert.Equal(t, tt.expected, actual)
		})
	}
}
