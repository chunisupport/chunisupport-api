package entity

import (
	"cmp"
	"slices"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
)

type ChunirecDatePlan struct {
	InitialSyncAt    *time.Time
	Changes          []ChunirecDateChange
	Histories        []ChunirecDateHistory
	UnknownDateCount int
}

// chunirecComboLampRanks はコンボランプの強さ。NONE と未設定は0として扱う。
var chunirecComboLampRanks = map[string]int{"FULL COMBO": 1, "ALL JUSTICE": 2}

type chunirecChartKey struct {
	id        int
	worldsend bool
}

type chunirecTitleKey struct {
	title, difficulty, attribute string
}

// PlanChunirecDates は先行する単発のプレイ日時を初回同期と誤認しないよう、
// 同じ秒に記録された異なる譜面のまとまりから補正対象を選ぶ。
// 成績が一致しない譜面は、chunirec の記録が自分の最古の記録より前の成績と読める場合に履歴として追加する。
func PlanChunirecDates(snapshot ChunirecDateSnapshot, source []ChunirecDateRecord, minimumCharts int) ChunirecDatePlan {
	plan := ChunirecDatePlan{Changes: []ChunirecDateChange{}, Histories: []ChunirecDateHistory{}}
	for _, row := range source {
		if row.UpdatedAt.Unix() <= 0 {
			plan.UnknownDateCount++
		}
	}

	records := make(map[chunirecChartKey][]ChunirecDateStored)
	bySecond := make(map[time.Time]map[chunirecChartKey]struct{})
	historyCounts := make(map[chunirecChartKey]int)
	// 日時不明の行がある譜面は最古の記録を決められないため、履歴を追加しない。
	undated := make(map[chunirecChartKey]bool)
	for _, row := range snapshot.Records {
		key := chunirecChartKey{row.ChartID, row.Worldsend}
		if row.History {
			historyCounts[key]++
		}
		at := row.UpdatedAt.UTC().Truncate(time.Second)
		if at.Unix() <= 0 {
			undated[key] = true
			continue
		}
		row.UpdatedAt = at
		records[key] = append(records[key], row)
		if bySecond[at] == nil {
			bySecond[at] = make(map[chunirecChartKey]struct{})
		}
		bySecond[at][key] = struct{}{}
	}

	var initial time.Time
	if snapshot.InitialSyncAt != nil {
		initial = snapshot.InitialSyncAt.UTC().Truncate(time.Second)
	} else {
		for at, charts := range bySecond {
			if len(charts) >= minimumCharts && (initial.IsZero() || at.Before(initial)) {
				initial = at
			}
		}
	}
	if initial.IsZero() {
		return plan
	}
	plan.InitialSyncAt = &initial

	catalog := make(map[chunirecTitleKey][]ChunirecDateChart)
	for _, chart := range snapshot.Charts {
		key := chunirecTitleKey{chart.Title, chart.Difficulty, chart.Attribute}
		catalog[key] = append(catalog[key], chart)
	}

	matchCounts := make(map[chunirecChartKey]int)
	for _, incoming := range source {
		chart, found := resolveChunirecDateChart(catalog, incoming)
		if !found {
			continue
		}
		key := chunirecChartKey{chart.ChartID, chart.Worldsend}
		matchCounts[key]++
		if change, ok := planChunirecDateChange(chart, records[key], incoming, initial); ok {
			plan.Changes = append(plan.Changes, change)
			continue
		}
		// 追加した履歴は最古になるため、上限に達した譜面では追加直後に整理対象になる。
		if undated[key] || historyCounts[key] >= constants.MaxScoreHistoryEntriesPerChart {
			continue
		}
		if history, ok := planChunirecDateHistory(chart, records[key], incoming, initial); ok {
			plan.Histories = append(plan.Histories, history)
		}
	}

	plan.Changes = slices.DeleteFunc(plan.Changes, func(change ChunirecDateChange) bool {
		return matchCounts[chunirecChartKey{change.ChartID, change.Worldsend}] != 1
	})
	plan.Histories = slices.DeleteFunc(plan.Histories, func(history ChunirecDateHistory) bool {
		return matchCounts[chunirecChartKey{history.ChartID, history.Worldsend}] != 1
	})
	slices.SortFunc(plan.Changes, func(a, b ChunirecDateChange) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.Difficulty, b.Difficulty), cmp.Compare(a.ID, b.ID))
	})
	slices.SortFunc(plan.Histories, func(a, b ChunirecDateHistory) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.Difficulty, b.Difficulty), cmp.Compare(a.ID, b.ID))
	})
	return plan
}

func resolveChunirecDateChart(catalog map[chunirecTitleKey][]ChunirecDateChart, row ChunirecDateRecord) (ChunirecDateChart, bool) {
	charts := catalog[chunirecTitleKey{row.Title, row.Difficulty, row.Attribute}]
	if len(charts) == 1 {
		chart := charts[0]
		return chart, row.Notes == 0 || chart.Notes == 0 || chart.Notes == row.Notes
	}
	// Random のように同名・同属性の WORLD'S END 譜面は、ノーツ数で一意に照合できる場合に限る。
	if row.Difficulty != "WORLD'S END" || row.Notes <= 0 {
		return ChunirecDateChart{}, false
	}
	var match ChunirecDateChart
	for _, chart := range charts {
		if chart.Notes == row.Notes {
			if match.ChartID != 0 {
				return ChunirecDateChart{}, false
			}
			match = chart
		}
	}
	return match, match.ChartID != 0
}

func planChunirecDateChange(chart ChunirecDateChart, rows []ChunirecDateStored, incoming ChunirecDateRecord, initial time.Time) (ChunirecDateChange, bool) {
	at := incoming.UpdatedAt.UTC().Truncate(time.Second)
	if at.Unix() <= 0 || !at.Before(initial) {
		return ChunirecDateChange{}, false
	}
	var candidate ChunirecDateStored
	hasCurrent := false
	for _, row := range rows {
		hasCurrent = hasCurrent || !row.History
		if row.UpdatedAt.Equal(initial) {
			if !candidate.UpdatedAt.IsZero() {
				return ChunirecDateChange{}, false
			}
			candidate = row
		} else if !row.UpdatedAt.Before(at) && row.UpdatedAt.Before(initial) {
			return ChunirecDateChange{}, false
		}
	}
	if !hasCurrent || candidate.UpdatedAt.IsZero() || !sameChunirecDateScore(candidate, incoming) {
		return ChunirecDateChange{}, false
	}
	return ChunirecDateChange{
		ChartID: chart.ChartID, Worldsend: chart.Worldsend, History: candidate.History,
		ID: chart.ID, Title: chart.Title, Difficulty: chart.Difficulty, Attribute: chart.Attribute,
		Score: candidate.Score, Before: initial, After: at,
	}, true
}

// planChunirecDateHistory は、自分の最古の記録より前で、その記録を上回らない chunirec の記録を履歴行にする。
// 自己ベストは下がらないため、上回る記録は同期漏れなど時系列と矛盾するものとして追加しない。
// 追加後は追加した行が最古になり成績も一致するため、再実行しても重複しない。
func planChunirecDateHistory(chart ChunirecDateChart, rows []ChunirecDateStored, incoming ChunirecDateRecord, initial time.Time) (ChunirecDateHistory, bool) {
	at := incoming.UpdatedAt.UTC().Truncate(time.Second)
	if at.Unix() <= 0 || !at.Before(initial) {
		return ChunirecDateHistory{}, false
	}
	var oldest ChunirecDateStored
	hasCurrent := false
	for _, row := range rows {
		hasCurrent = hasCurrent || !row.History
		if oldest.UpdatedAt.IsZero() || row.UpdatedAt.Before(oldest.UpdatedAt) {
			oldest = row
		}
	}
	if !hasCurrent || !at.Before(oldest.UpdatedAt) || sameChunirecDateScore(oldest, incoming) {
		return ChunirecDateHistory{}, false
	}

	history := ChunirecDateHistory{
		ChartID: chart.ChartID, Worldsend: chart.Worldsend,
		ID: chart.ID, Title: chart.Title, Difficulty: chart.Difficulty, Attribute: chart.Attribute,
		Score: incoming.Score, ClearLamp: "FAILED", ComboLamp: "NONE", FullChain: "NONE", UpdatedAt: at,
	}
	if incoming.Clear {
		history.ClearLamp = "CLEAR"
	}
	switch {
	case incoming.AllJustice:
		history.ComboLamp = "ALL JUSTICE"
	case incoming.FullCombo:
		history.ComboLamp = "FULL COMBO"
	}
	if incoming.FullChain {
		history.FullChain = "FULL CHAIN GOLD"
	}

	noFullChain := oldest.FullChain == "" || oldest.FullChain == "NONE"
	if history.Score > oldest.Score ||
		(incoming.Clear && oldest.ClearLamp == "FAILED") ||
		chunirecComboLampRanks[history.ComboLamp] > chunirecComboLampRanks[oldest.ComboLamp] ||
		(incoming.FullChain && noFullChain) {
		return ChunirecDateHistory{}, false
	}
	// chunirec の値が矛盾していると、ユーザーデータ移行で拒否される行になるため追加しない。
	if history.Score < 0 || history.Score > constants.TheoreticalScore {
		return ChunirecDateHistory{}, false
	}
	if validateScoreAndLampNames("", score.Score(history.Score), history.ClearLamp, history.ComboLamp, history.FullChain) != nil {
		return ChunirecDateHistory{}, false
	}
	return history, true
}

func sameChunirecDateScore(row ChunirecDateStored, remote ChunirecDateRecord) bool {
	// 実データの is_clear は通常 CLEAR に対応し、HARD などの値は false になる。
	return row.Score == remote.Score &&
		(row.ClearLamp == "CLEAR") == remote.Clear &&
		(row.ComboLamp == "FULL COMBO" || row.ComboLamp == "ALL JUSTICE") == remote.FullCombo &&
		(row.ComboLamp == "ALL JUSTICE") == remote.AllJustice &&
		(row.FullChain != "" && row.FullChain != "NONE") == remote.FullChain
}
