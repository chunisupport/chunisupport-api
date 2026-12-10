package api_internal

import (
	"encoding/json"
	"strings"
	"testing"

	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToPlayerDataResponse_JSON契約を維持する(t *testing.T) {
	ratingBefore := 16.42
	ratingAfter := 16.45
	ratingDelta := 0.03
	overpowerPercentBefore := 76.26789
	overpowerPercentAfter := 76.27011
	overpowerPercentDelta := 0.00222
	response := toPlayerDataResponse(&playerdataresult.Result{
		PlayerID: 42,
		Profile: playerdataresult.Profile{
			PlayerID: 42, PossessionID: 3, Possession: "gold",
		},
		MetricDiffs: playerdataresult.MetricDiffs{
			Rating: playerdataresult.Float64Diff{
				Before: &ratingBefore,
				After:  &ratingAfter,
				Delta:  &ratingDelta,
			},
			OverpowerPercent: playerdataresult.Float64Diff{
				Before: &overpowerPercentBefore,
				After:  &overpowerPercentAfter,
				Delta:  &overpowerPercentDelta,
			},
		},
		Changes: []playerdataresult.RecordChange{{
			RecordType: "standard",
			ChangeType: "new",
			Idx:        "1",
			After:      playerdataresult.RecordState{Score: 1_000_000},
		}},
		SkippedRecords: []playerdataresult.SkippedRecord{},
	})

	encoded, err := json.Marshal(response)
	require.NoError(t, err)
	// DBの数値IDは公開せず、マスタ参照は名称で返す
	assert.NotContains(t, string(encoded), `"player_id"`)
	assert.NotContains(t, string(encoded), `"possession_id"`)
	assert.Contains(t, string(encoded), `"class_emblem":null,"class_emblem_base":null,"possession":"gold"`)
	assert.Contains(t, string(encoded), `"metric_diffs":{"rating":{"before":16.42,"after":16.45,"delta":0.03},"overpower_value":{"before":null,"after":null,"delta":null},"overpower_percent":{"before":76.26789,"after":76.27011,"delta":0.00222}}`)
	assert.Contains(t, string(encoded), `"changes":[{"record_type":"standard","change_type":"new","idx":"1","before":null,"after":{"score":1000000,"clear_lamp":null,"combo_lamp":null,"full_chain":null}}]`)
	assert.Contains(t, string(encoded), `"skipped_records":[]`)
}

func TestToPlayerDataResponse_ランプ別件数を返す(t *testing.T) {
	// Given
	group := playerdataresult.StatisticsGroup{RecordStatistics: playerdataresult.RecordStatisticsDiff{
		FCHPlatinum: playerdataresult.IntDiff{Before: 1, After: 2, Delta: 1},
		FCHRainbow:  playerdataresult.IntDiff{Before: 0, After: 1, Delta: 1},
		Hard:        playerdataresult.IntDiff{Before: 5, After: 6, Delta: 1},
		Brave:       playerdataresult.IntDiff{Before: 4, After: 4, Delta: 0},
		Absolute:    playerdataresult.IntDiff{Before: 2, After: 3, Delta: 1},
		Catastrophy: playerdataresult.IntDiff{Before: 0, After: 1, Delta: 1},
	}}

	// When
	response := toPlayerDataResponse(&playerdataresult.Result{
		Statistics: playerdataresult.Statistics{Overall: group, ByDifficulty: map[string]playerdataresult.StatisticsGroup{"WE": group}},
	})

	// Then
	encoded, err := json.Marshal(response.Statistics)
	require.NoError(t, err)
	lampDiffs := `"fch_platinum":{"before":1,"after":2,"delta":1},"fch_rainbow":{"before":0,"after":1,"delta":1},` +
		`"hard":{"before":5,"after":6,"delta":1},"brave":{"before":4,"after":4,"delta":0},` +
		`"absolute":{"before":2,"after":3,"delta":1},"catastrophy":{"before":0,"after":1,"delta":1}`
	assert.Equal(t, 2, strings.Count(string(encoded), lampDiffs))
}
