package entity

import (
	"cmp"
	"slices"
	"time"
)

type ChunirecDatePlan struct {
	InitialSyncAt    *time.Time
	Changes          []ChunirecDateChange
	UnknownDateCount int
	// HigherScoreCount は、自分の最高スコアを上回る chunirec の記録の件数。
	// ChuniSupport に最新のスコアを同期していれば、同じゲームアカウントの記録では0になる。
	HigherScoreCount int
}

type chunirecChartKey struct {
	id        int
	worldsend bool
}

type chunirecTitleKey struct {
	title, difficulty, attribute string
}

// PlanChunirecDates は先行する単発のプレイ日時を初回同期と誤認しないよう、
// 同じ秒に記録された異なる譜面のまとまりから補正対象を選ぶ。
func PlanChunirecDates(snapshot ChunirecDateSnapshot, source []ChunirecDateRecord, minimumCharts int) ChunirecDatePlan {
	plan := ChunirecDatePlan{Changes: []ChunirecDateChange{}}
	for _, row := range source {
		if row.UpdatedAt.Unix() <= 0 {
			plan.UnknownDateCount++
		}
	}

	records := make(map[chunirecChartKey][]ChunirecDateStored)
	bySecond := make(map[time.Time]map[chunirecChartKey]struct{})
	bestScores := make(map[chunirecChartKey]int)
	for _, row := range snapshot.Records {
		key := chunirecChartKey{row.ChartID, row.Worldsend}
		// 日時不明の行もスコアは有効なため、最高スコアには含める。
		bestScores[key] = max(bestScores[key], row.Score)
		at := row.UpdatedAt.UTC().Truncate(time.Second)
		if at.Unix() <= 0 {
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
	var higherScores []chunirecChartKey
	for _, incoming := range source {
		chart, found := resolveChunirecDateChart(catalog, incoming)
		if !found {
			continue
		}
		key := chunirecChartKey{chart.ChartID, chart.Worldsend}
		matchCounts[key]++
		// 自己ベストは下がらないため、最新まで同期していれば、日時によらず chunirec のスコア以上になる。
		if best, ok := bestScores[key]; ok && incoming.Score > best {
			higherScores = append(higherScores, key)
		}
		if change, ok := planChunirecDateChange(chart, records[key], incoming, initial); ok {
			plan.Changes = append(plan.Changes, change)
		}
	}

	// 補正と同じく照合先が一意な譜面に限り、譜面の取り違えで誤って止めない。
	for _, key := range higherScores {
		if matchCounts[key] == 1 {
			plan.HigherScoreCount++
		}
	}
	plan.Changes = slices.DeleteFunc(plan.Changes, func(change ChunirecDateChange) bool {
		return matchCounts[chunirecChartKey{change.ChartID, change.Worldsend}] != 1
	})
	slices.SortFunc(plan.Changes, func(a, b ChunirecDateChange) int {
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

func sameChunirecDateScore(row ChunirecDateStored, remote ChunirecDateRecord) bool {
	// 実データの is_clear は通常 CLEAR に対応し、HARD などの値は false になる。
	return row.Score == remote.Score &&
		(row.ClearLamp == "CLEAR") == remote.Clear &&
		(row.ComboLamp == "FULL COMBO" || row.ComboLamp == "ALL JUSTICE") == remote.FullCombo &&
		(row.ComboLamp == "ALL JUSTICE") == remote.AllJustice &&
		(row.FullChain != "" && row.FullChain != "NONE") == remote.FullChain
}
