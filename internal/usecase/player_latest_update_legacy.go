package usecase

import (
	"encoding/json"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/service"
)

// legacyLampStatisticsOverallGroup は changes の集計で通常譜面全体を表すキーです。
const legacyLampStatisticsOverallGroup = "overall"

// addLegacyLampState は保存済み changes の1状態のランプ名から、累積件数に count を掛けて加えます。
// none 相当のランプは null で保存されているため、どのランプにも該当しない空文字として扱います。
// 状態を解釈できない場合は false を返します。
func addLegacyLampState(lamps *service.LampAchievements, rawState json.RawMessage, count int) bool {
	var state map[string]json.RawMessage
	if err := json.Unmarshal(rawState, &state); err != nil {
		return false
	}
	var clearLamp, fullChain *string
	for key, target := range map[string]**string{"clear_lamp": &clearLamp, "full_chain": &fullChain} {
		if value, ok := state[key]; ok {
			if err := json.Unmarshal(value, target); err != nil {
				return false
			}
		}
	}
	var clearLampName, fullChainName string
	if clearLamp != nil {
		clearLampName = *clearLamp
	}
	if fullChain != nil {
		fullChainName = *fullChain
	}
	lamps.Add(clearLampName, fullChainName, count)
	return true
}

// legacyLampDeltas は保存済み changes から、統計グループごとのランプ別件数の増減を求めます。
// 通常譜面は全体と難易度別へ、WORLD'S END は diff が WE なので WE だけへ集計します。
// changes は先頭100件しか保存しないため、通常譜面または WORLD'S END の変更が切り詰められている場合と、
// changes を解釈できない場合は false を返します。
func legacyLampDeltas(envelope map[string]json.RawMessage) (map[string]*service.LampAchievements, bool) {
	var changes []map[string]json.RawMessage
	var counts map[string]int
	if json.Unmarshal(envelope["changes"], &changes) != nil || json.Unmarshal(envelope["counts"], &counts) != nil {
		return nil, false
	}

	deltas := make(map[string]*service.LampAchievements)
	var standardCount, worldsendCount int
	for _, change := range changes {
		var recordType, diff string
		if json.Unmarshal(change["record_type"], &recordType) != nil {
			return nil, false
		}
		var groups []string
		switch recordType {
		case "standard":
			standardCount++
			groups = []string{legacyLampStatisticsOverallGroup}
		case "worldsend":
			worldsendCount++
		default:
			continue
		}
		if json.Unmarshal(change["diff"], &diff) != nil {
			return nil, false
		}
		before := change["before"]
		hasBefore := len(before) > 0 && string(before) != "null"
		for _, group := range append(groups, diff) {
			if deltas[group] == nil {
				deltas[group] = &service.LampAchievements{}
			}
			if !addLegacyLampState(deltas[group], change["after"], 1) ||
				(hasBefore && !addLegacyLampState(deltas[group], before, -1)) {
				return nil, false
			}
		}
	}
	if standardCount != counts["standard_records_actually_changed"] || worldsendCount != counts["worldsend_records_actually_changed"] {
		return nil, false
	}
	return deltas, true
}

// addLegacyLampStatistics は schema version 3 以前の保存結果に、changes から求めたランプ別件数の増減を補います。
// v3 以前はランプ別件数を保存していないため、登録前後の件数は復元できず null とし、増減だけを返します。
// 補完は補助的な情報なので、changes から増減を求められない結果は補わずにそのまま返します。
func addLegacyLampStatistics(envelope map[string]json.RawMessage) error {
	deltas, ok := legacyLampDeltas(envelope)
	if !ok {
		return nil
	}

	var statistics map[string]json.RawMessage
	if err := json.Unmarshal(envelope["statistics"], &statistics); err != nil {
		return fmt.Errorf("%w: player latest update field is invalid: statistics: %w", ErrInternalError, err)
	}
	overall, err := withLegacyLampDeltas(statistics["overall"], deltas[legacyLampStatisticsOverallGroup])
	if err != nil {
		return err
	}
	statistics["overall"] = overall
	var byDifficulty map[string]json.RawMessage
	if err := json.Unmarshal(statistics["by_difficulty"], &byDifficulty); err != nil {
		return fmt.Errorf("%w: player latest update field is invalid: statistics.by_difficulty: %w", ErrInternalError, err)
	}
	for difficulty, group := range byDifficulty {
		if byDifficulty[difficulty], err = withLegacyLampDeltas(group, deltas[difficulty]); err != nil {
			return err
		}
	}
	if statistics["by_difficulty"], err = json.Marshal(byDifficulty); err != nil {
		return fmt.Errorf("%w: failed to encode statistics.by_difficulty: %w", ErrInternalError, err)
	}
	if envelope["statistics"], err = json.Marshal(statistics); err != nil {
		return fmt.Errorf("%w: failed to encode statistics: %w", ErrInternalError, err)
	}
	return nil
}

// withLegacyLampDeltas は1統計グループの record_statistics へ、ランプ別件数を before・after が null の増減として加えます。
// delta が nil のグループは変化した譜面がないため、増減0として加えます。
func withLegacyLampDeltas(rawGroup json.RawMessage, delta *service.LampAchievements) (json.RawMessage, error) {
	var group map[string]json.RawMessage
	if err := json.Unmarshal(rawGroup, &group); err != nil {
		return nil, fmt.Errorf("%w: player latest update field is invalid: statistics group: %w", ErrInternalError, err)
	}
	if group == nil {
		return nil, fmt.Errorf("%w: player latest update field is missing: statistics group", ErrInternalError)
	}
	// 保存済みの項目は数値の表記を変えないよう、JSON のまま持ちます。
	var recordStatistics map[string]json.RawMessage
	if err := json.Unmarshal(group["record_statistics"], &recordStatistics); err != nil {
		return nil, fmt.Errorf("%w: player latest update field is invalid: record_statistics: %w", ErrInternalError, err)
	}
	if recordStatistics == nil {
		recordStatistics = make(map[string]json.RawMessage)
	}
	if delta == nil {
		delta = &service.LampAchievements{}
	}
	for key, value := range map[string]int{
		"fch_platinum": delta.FCHPlatinum,
		"fch_rainbow":  delta.FCHRainbow,
		"hard":         delta.Hard,
		"brave":        delta.Brave,
		"absolute":     delta.Absolute,
		"catastrophy":  delta.Catastrophy,
	} {
		encoded, err := json.Marshal(map[string]*int{"before": nil, "after": nil, "delta": &value})
		if err != nil {
			return nil, fmt.Errorf("%w: failed to encode %s: %w", ErrInternalError, key, err)
		}
		recordStatistics[key] = encoded
	}
	encodedRecordStatistics, err := json.Marshal(recordStatistics)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to encode record_statistics: %w", ErrInternalError, err)
	}
	group["record_statistics"] = encodedRecordStatistics
	return json.Marshal(group)
}
