package entity

import (
	"testing"
	"time"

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
