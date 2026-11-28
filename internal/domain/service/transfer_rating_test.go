package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateTransferRating_削除済み譜面がある本枠だけを再構築する(t *testing.T) {
	record := func(id int, slot string, deleted bool) TransferRatingRecord {
		return TransferRatingRecord{
			RatingSlotRecord: RatingSlotRecord{ChartID: id, Score: 1_000_000, ChartConst: 14, OfficialIndex: 1},
			SlotName:         slot,
			IsDeleted:        deleted,
		}
	}
	tests := []struct {
		main, candidate, other, otherCandidate string
	}{
		{"best", "best_candidate", "new", "new_candidate"},
		{"new", "new_candidate", "best", "best_candidate"},
	}
	for _, tt := range tests {
		t.Run(tt.main, func(t *testing.T) {
			activeOther := record(3, tt.other, false)
			promoted := record(2, tt.candidate, false)
			promoted.ChartConst = 15
			stats, assignments := CalculateTransferRating([]TransferRatingRecord{
				record(1, tt.main, true), promoted, activeOther,
				record(4, tt.otherCandidate, true),
				record(5, tt.candidate, true),
			})
			assert.Equal(t, TransferSlotAssignment{Name: "none"}, assignments[1])
			require.Len(t, assignments, 3)
			assert.Equal(t, TransferSlotAssignment{Name: tt.main, Order: new(1)}, assignments[2])
			assert.Equal(t, TransferSlotAssignment{Name: "none"}, assignments[5])
			expectedGroups := map[string][]RatingSlotRecord{tt.main: {promoted.RatingSlotRecord}, tt.other: {activeOther.RatingSlotRecord}}
			want := AggregateOfficialRating(expectedGroups["best"], expectedGroups["new"])
			assert.Equal(t, want, stats)
		})
	}
}
