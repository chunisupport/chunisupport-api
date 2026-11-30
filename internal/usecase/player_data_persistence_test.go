package usecase

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRatingTestRecord(t *testing.T, chartID int, slotName string, value uint32, constant float64) *entity.PlayerRecord {
	t.Helper()
	parsedScore, err := score.NewScore(value)
	require.NoError(t, err)
	parsedConst, err := chartconstant.NewChartConstant(constant)
	require.NoError(t, err)
	return &entity.PlayerRecord{
		ChartID: chartID,
		Score:   parsedScore,
		Chart:   &entity.Chart{ID: chartID, Const: parsedConst},
		Slot:    &entity.Slot{Name: slotName},
	}
}

func TestCalculateRatingStats_ベスト枠と新曲枠だけを集計する(t *testing.T) {
	// Given: 本枠・候補枠・枠外のレコード
	records := []*entity.PlayerRecord{
		newRatingTestRecord(t, 1, "best", 1007500, 14.0),
		newRatingTestRecord(t, 2, "new", 1005000, 13.5),
		newRatingTestRecord(t, 3, "best_candidate", 1010000, 15.0),
		newRatingTestRecord(t, 4, "none", 1010000, 15.4),
	}

	// When
	stats, err := calculateRatingStats(records)

	// Then: 候補枠と枠外はレーティングに含めない
	require.NoError(t, err)
	want := service.AggregateOfficialRating(
		[]service.RatingSlotRecord{{ChartID: 1, Score: 1007500, ChartConst: 14.0}},
		[]service.RatingSlotRecord{{ChartID: 2, Score: 1005000, ChartConst: 13.5}},
	)
	assert.Equal(t, want, stats)
}

func TestCalculateRatingStats_関連が欠けたレコードはエラーにする(t *testing.T) {
	// Given
	record := newRatingTestRecord(t, 1, "best", 1007500, 14.0)
	record.Slot = nil

	// When
	_, err := calculateRatingStats([]*entity.PlayerRecord{record})

	// Then
	assert.Error(t, err)
}
