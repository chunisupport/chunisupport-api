package entity

import (
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanChunirecDates(t *testing.T) {
	syncAt := time.Date(2026, 6, 22, 7, 5, 13, 0, time.UTC)
	older := syncAt.Add(-30 * 24 * time.Hour)
	snapshot := ChunirecDateSnapshot{
		Charts: []ChunirecDateChart{
			{ChartID: 1, ID: "one", Title: "曲1", Difficulty: "MASTER"},
			{ChartID: 2, ID: "two", Title: "曲2", Difficulty: "MASTER"},
			{ChartID: 3, ID: "three", Title: "曲3", Difficulty: "MASTER"},
			{ChartID: 4, ID: "four", Title: "曲4", Difficulty: "MASTER"},
			{ChartID: 5, ID: "five", Title: "曲5", Difficulty: "MASTER"},
			{ChartID: 6, ID: "six", Title: "曲6", Difficulty: "MASTER"},
		},
		Records: []ChunirecDateStored{
			{ChartID: 1, UpdatedAt: syncAt, Score: 1005000, ClearLamp: "ABSOLUTE"},
			{ChartID: 2, History: true, UpdatedAt: syncAt, Score: 1005000, ClearLamp: "CLEAR"},
			{ChartID: 2, UpdatedAt: syncAt.Add(time.Hour), Score: 1006000, ClearLamp: "CLEAR"},
			{ChartID: 3, UpdatedAt: syncAt, Score: 1005000},
			{ChartID: 4, UpdatedAt: syncAt, Score: 1005000},
			{ChartID: 5, UpdatedAt: syncAt, Score: 1005000},
			{ChartID: 6, UpdatedAt: syncAt.Add(-time.Hour), Score: 1005000},
		},
	}
	source := []ChunirecDateRecord{
		{Title: "曲1", Difficulty: "MASTER", Score: 1005000, UpdatedAt: older},
		{Title: "曲2", Difficulty: "MASTER", Score: 1005000, Clear: true, UpdatedAt: older},
		{Title: "曲3", Difficulty: "MASTER", Score: 1005000, UpdatedAt: time.Unix(0, 0)},
		{Title: "曲4", Difficulty: "MASTER", Score: 1004000, UpdatedAt: older},
		{Title: "曲5", Difficulty: "MASTER", Score: 1005000, UpdatedAt: syncAt.Add(time.Hour)},
		{Title: "曲6", Difficulty: "MASTER", Score: 1005000, UpdatedAt: older},
	}

	got := PlanChunirecDates(snapshot, source, 5)

	require.NotNil(t, got.InitialSyncAt)
	assert.Equal(t, syncAt, *got.InitialSyncAt)
	require.Len(t, got.Changes, 2)
	assert.Equal(t, "one", got.Changes[0].ID)
	assert.Equal(t, older, got.Changes[0].After)
	assert.Equal(t, syncAt, got.Changes[0].Before)
	assert.False(t, got.Changes[0].History)
	assert.Equal(t, "two", got.Changes[1].ID)
	assert.True(t, got.Changes[1].History)
	assert.Equal(t, 1, got.UnknownDateCount)
}

func TestPlanChunirecDatesRejectsAmbiguousChartAndTimestampCollision(t *testing.T) {
	syncAt := time.Date(2026, 6, 22, 7, 5, 13, 0, time.UTC)
	older := syncAt.Add(-time.Hour)
	snapshot := ChunirecDateSnapshot{
		Charts: []ChunirecDateChart{
			{ChartID: 1, Title: "同名", Difficulty: "MASTER"},
			{ChartID: 2, Title: "同名", Difficulty: "MASTER"},
			{ChartID: 3, Title: "Random", Difficulty: "WORLD'S END", Worldsend: true, Attribute: "分", Notes: 1000},
			{ChartID: 4, Title: "Random", Difficulty: "WORLD'S END", Worldsend: true, Attribute: "分", Notes: 2000},
		},
		Records: []ChunirecDateStored{
			{ChartID: 1, Score: 100, UpdatedAt: syncAt},
			{ChartID: 3, Worldsend: true, Score: 100, UpdatedAt: syncAt},
			{ChartID: 4, Worldsend: true, Score: 100, UpdatedAt: syncAt},
			{ChartID: 4, Worldsend: true, History: true, Score: 90, UpdatedAt: older},
		},
	}
	source := []ChunirecDateRecord{
		{Title: "同名", Difficulty: "MASTER", Score: 100, UpdatedAt: older},
		{Title: "Random", Difficulty: "WORLD'S END", Attribute: "分", Notes: 1000, Score: 100, UpdatedAt: older},
		{Title: "Random", Difficulty: "WORLD'S END", Attribute: "分", Notes: 2000, Score: 100, UpdatedAt: older},
	}

	got := PlanChunirecDates(snapshot, source, 3)

	require.Len(t, got.Changes, 1)
	assert.Equal(t, 3, got.Changes[0].ChartID)
	assert.Nil(t, PlanChunirecDates(snapshot, source, 4).InitialSyncAt)
}

func TestPlanChunirecDatesKeepsConfirmedInitialSync(t *testing.T) {
	initial := time.Date(2026, 6, 22, 7, 5, 13, 0, time.UTC)
	later := initial.Add(time.Hour)
	before := initial.Add(-time.Hour)
	snapshot := ChunirecDateSnapshot{
		InitialSyncAt: &initial,
		Charts: []ChunirecDateChart{
			{ChartID: 1, ID: "one", Title: "曲1", Difficulty: "MASTER"},
			{ChartID: 2, ID: "two", Title: "曲2", Difficulty: "MASTER"},
			{ChartID: 3, ID: "three", Title: "曲3", Difficulty: "MASTER"},
		},
		Records: []ChunirecDateStored{
			{ChartID: 1, UpdatedAt: initial, Score: 100},
			{ChartID: 2, UpdatedAt: later, Score: 100},
			{ChartID: 3, UpdatedAt: later, Score: 100},
		},
	}
	source := []ChunirecDateRecord{
		{Title: "曲1", Difficulty: "MASTER", Score: 100, UpdatedAt: before},
		{Title: "曲2", Difficulty: "MASTER", Score: 100, UpdatedAt: before},
		{Title: "曲3", Difficulty: "MASTER", Score: 100, UpdatedAt: before},
	}

	got := PlanChunirecDates(snapshot, source, 2)

	require.Len(t, got.Changes, 1)
	assert.Equal(t, initial, got.Changes[0].Before)
	assert.Equal(t, 1, got.Changes[0].ChartID)
}

func TestPlanChunirecDatesPlansHistories(t *testing.T) {
	initial := time.Date(2026, 6, 22, 7, 5, 13, 0, time.UTC)
	before := initial.Add(-time.Hour)
	older := initial.Add(-2 * time.Hour)
	after := initial.Add(time.Hour)
	current := ChunirecDateStored{ChartID: 1, Score: 1005000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN PLATINUM", UpdatedAt: initial}
	lower := ChunirecDateRecord{Title: "曲1", Difficulty: "MASTER", Score: 1000000, Clear: true, FullCombo: true, FullChain: true, UpdatedAt: before}
	inserted := ChunirecDateHistory{
		ChartID: 1, ID: "one", Title: "曲1", Difficulty: "MASTER",
		Score: 1000000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: before,
	}
	fullHistories := make([]ChunirecDateStored, 0, constants.MaxScoreHistoryEntriesPerChart+1)
	for i := range constants.MaxScoreHistoryEntriesPerChart {
		fullHistories = append(fullHistories, ChunirecDateStored{ChartID: 1, History: true, Score: 1004000 + i, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: initial.Add(time.Duration(i+1) * time.Second)})
	}
	fullHistories = append(fullHistories, current)
	with := func(change func(*ChunirecDateRecord)) []ChunirecDateRecord {
		record := lower
		change(&record)
		return []ChunirecDateRecord{record}
	}
	tests := []struct {
		name string
		// Given: 自分の記録と chunirec の記録
		records []ChunirecDateStored
		source  []ChunirecDateRecord
		// Then: 追加する履歴
		expected []ChunirecDateHistory
	}{
		{
			name:     "最古の記録より古く成績が低いchunirecの記録を履歴として追加する",
			records:  []ChunirecDateStored{current},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{inserted},
		},
		{
			name:    "chunirecのランプがなければFAILED・NONEで追加する",
			records: []ChunirecDateStored{current},
			source: with(func(r *ChunirecDateRecord) {
				r.Clear, r.FullCombo, r.FullChain = false, false, false
			}),
			expected: []ChunirecDateHistory{{
				ChartID: 1, ID: "one", Title: "曲1", Difficulty: "MASTER",
				Score: 1000000, ClearLamp: "FAILED", ComboLamp: "NONE", FullChain: "NONE", UpdatedAt: before,
			}},
		},
		{
			name:    "ALL JUSTICEはALL JUSTICEとして追加する",
			records: []ChunirecDateStored{{ChartID: 1, Score: 1009000, ClearLamp: "CLEAR", ComboLamp: "ALL JUSTICE", FullChain: "NONE", UpdatedAt: initial}},
			source: with(func(r *ChunirecDateRecord) {
				r.AllJustice, r.FullChain = true, false
			}),
			expected: []ChunirecDateHistory{{
				ChartID: 1, ID: "one", Title: "曲1", Difficulty: "MASTER",
				Score: 1000000, ClearLamp: "CLEAR", ComboLamp: "ALL JUSTICE", FullChain: "NONE", UpdatedAt: before,
			}},
		},
		{
			name:     "最古の記録と成績が同じなら追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, Score: 1000000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: after}},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "スコアが最古の記録を上回るなら追加しない",
			records:  []ChunirecDateStored{current},
			source:   with(func(r *ChunirecDateRecord) { r.Score = 1005001 }),
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "クリアが最古の記録を上回るなら追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, Score: 1005000, ClearLamp: "FAILED", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: initial}},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "コンボランプが最古の記録を上回るなら追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, Score: 1005000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: initial}},
			source:   with(func(r *ChunirecDateRecord) { r.AllJustice = true }),
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "最古の記録にFULL CHAINがなければ追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, Score: 1005000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "NONE", UpdatedAt: initial}},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "chunirecの日時が最古の記録以降なら追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, History: true, Score: 990000, ClearLamp: "CLEAR", ComboLamp: "NONE", FullChain: "NONE", UpdatedAt: older}, current},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "chunirecの日時が初回同期以降なら追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, Score: 1005000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: after.Add(time.Hour)}},
			source:   with(func(r *ChunirecDateRecord) { r.UpdatedAt = after }),
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "chunirecの日時が不明なら追加しない",
			records:  []ChunirecDateStored{current},
			source:   with(func(r *ChunirecDateRecord) { r.UpdatedAt = time.Unix(0, 0) }),
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "現行レコードがない譜面には追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, History: true, Score: 1005000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: initial}},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "日時不明の自分の行がある譜面には追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, History: true, Score: 990000, ClearLamp: "CLEAR", ComboLamp: "NONE", FullChain: "NONE", UpdatedAt: time.Unix(0, 0)}, current},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "履歴が上限に達した譜面には追加しない",
			records:  fullHistories,
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "移行で扱えないランプの組み合わせになる記録は追加しない",
			records:  []ChunirecDateStored{current},
			source:   with(func(r *ChunirecDateRecord) { r.FullCombo = false }),
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "照合先が一意でない譜面には追加しない",
			records:  []ChunirecDateStored{current},
			source:   []ChunirecDateRecord{lower, lower},
			expected: []ChunirecDateHistory{},
		},
		{
			name:     "追加済みの履歴と同じ記録は再び追加しない",
			records:  []ChunirecDateStored{{ChartID: 1, History: true, Score: 1000000, ClearLamp: "CLEAR", ComboLamp: "FULL COMBO", FullChain: "FULL CHAIN GOLD", UpdatedAt: before}, current},
			source:   []ChunirecDateRecord{lower},
			expected: []ChunirecDateHistory{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			snapshot := ChunirecDateSnapshot{
				InitialSyncAt: &initial,
				Charts:        []ChunirecDateChart{{ChartID: 1, ID: "one", Title: "曲1", Difficulty: "MASTER"}},
				Records:       tt.records,
			}

			// When
			got := PlanChunirecDates(snapshot, tt.source, 1)

			// Then
			assert.Equal(t, tt.expected, got.Histories)
			assert.Empty(t, got.Changes)
		})
	}
}
