package entity

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSongChangeChartConstant(t *testing.T) {
	// Given
	original, err := chartconstant.NewChartConstant(14.5)
	require.NoError(t, err)
	updated, err := chartconstant.NewChartConstant(14.7)
	require.NoError(t, err)
	song := &Song{Charts: []*Chart{{
		DifficultyID:   4,
		Const:          original,
		IsConstUnknown: true,
	}}}

	// When
	err = song.ChangeChartConstant(4, updated, false)

	// Then
	require.NoError(t, err)
	assert.Equal(t, updated, song.Charts[0].Const)
	assert.False(t, song.Charts[0].IsConstUnknown)
}

func TestSongChangeChartConstant_譜面集約の派生値を再計算する(t *testing.T) {
	// Given
	master, err := chartconstant.NewChartConstant(14.5)
	require.NoError(t, err)
	ultima, err := chartconstant.NewChartConstant(14.7)
	require.NoError(t, err)
	updated, err := chartconstant.NewChartConstant(14.8)
	require.NoError(t, err)
	song := &Song{
		Charts: []*Chart{
			{DifficultyID: 4, Const: master, IsConstUnknown: true},
			{DifficultyID: 5, Const: ultima},
		},
		MaxChartConst:        14.7,
		IsMaxOPUnknown:       true,
		OpTargetDifficultyID: 5,
	}

	// When
	err = song.ChangeChartConstant(4, updated, false)

	// Then
	require.NoError(t, err)
	assert.Equal(t, 14.8, song.MaxChartConst)
	assert.False(t, song.IsMaxOPUnknown)
	assert.Equal(t, 4, song.OpTargetDifficultyID)
}

func TestSongChangeChartConstant_対象譜面がなければエラー(t *testing.T) {
	// Given
	constant, err := chartconstant.NewChartConstant(14.7)
	require.NoError(t, err)
	song := &Song{Charts: []*Chart{}}

	// When
	err = song.ChangeChartConstant(4, constant, false)

	// Then
	require.ErrorIs(t, err, ErrChartNotFound)
}

func TestSongChangeChartConstant_確定済み譜面を定数不明に戻す(t *testing.T) {
	// Given
	master, err := chartconstant.NewChartConstant(14.7)
	require.NoError(t, err)
	provisional, err := chartconstant.NewChartConstant(14.5)
	require.NoError(t, err)
	song := &Song{
		Charts:               []*Chart{{DifficultyID: 4, Const: master}},
		MaxChartConst:        14.7,
		OpTargetDifficultyID: 4,
	}

	// When
	err = song.ChangeChartConstant(4, provisional, true)

	// Then
	require.NoError(t, err)
	assert.Equal(t, provisional, song.Charts[0].Const)
	assert.True(t, song.Charts[0].IsConstUnknown)
	assert.Equal(t, 14.5, song.MaxChartConst)
	assert.True(t, song.IsMaxOPUnknown)
}

func TestSongChangeChartConstant_公式レベル帯から外れたの定数を拒否する(t *testing.T) {
	tests := []struct {
		name    string
		current float64
		next    float64
	}{
		{name: "15に15.5", current: 15.0, next: 15.5},
		{name: "15に14.9", current: 15.2, next: 14.9},
		{name: "14+に14.4", current: 14.5, next: 14.4},
		{name: "10未満で別の値", current: 9.5, next: 9.6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			current, err := chartconstant.NewChartConstant(tt.current)
			require.NoError(t, err)
			next, err := chartconstant.NewChartConstant(tt.next)
			require.NoError(t, err)
			song := &Song{
				Charts:               []*Chart{{DifficultyID: 4, Const: current, IsConstUnknown: true}},
				MaxChartConst:        tt.current,
				IsMaxOPUnknown:       true,
				OpTargetDifficultyID: 4,
			}

			// When
			err = song.ChangeChartConstant(4, next, false)

			// Then
			require.ErrorIs(t, err, ErrChartConstantOutOfLevel)
			assert.Equal(t, current, song.Charts[0].Const)
			assert.True(t, song.Charts[0].IsConstUnknown)
			assert.Equal(t, tt.current, song.MaxChartConst)
		})
	}
}
