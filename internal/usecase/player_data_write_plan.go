package usecase

import (
	"fmt"
	"maps"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
)

// planPlayerDataWrites は保存前と最終状態を比較し、変化のある行だけを永続化対象にします。
// 入力外の枠付き行は成績を保持して枠だけ解除し、一律解除による不要な書き戻しを避けます。
func planPlayerDataWrites(playerID, noneSlotID int, full []repository.PlayerRecordForUpsert, fullBefore map[int]repository.PlayerRecordState, rankedChartIDs []int, worldsend []repository.WorldsendRecordForUpsert, worldsendBefore map[int]repository.WorldsendRecordState) repository.PlayerDataSaveInput {
	plan := repository.PlayerDataSaveInput{}
	included := make(map[int]struct{}, len(full))
	for _, record := range full {
		included[record.ChartID] = struct{}{}
		before, exists := fullBefore[record.ChartID]
		switch {
		case !exists:
			plan.FullRecordsToInsert = append(plan.FullRecordsToInsert, record)
		case playerRecordMeaningfullyChanged(before, record.State):
			plan.FullRecordsToUpdate = append(plan.FullRecordsToUpdate, record)
		case before.SlotID != record.State.SlotID || !sameSlotOrder(before.SlotOrder, record.State.SlotOrder):
			plan.FullRecordSlotsToUpdate = append(plan.FullRecordSlotsToUpdate, repository.PlayerRecordSlotUpdate{PlayerID: record.PlayerID, ChartID: record.ChartID, SlotID: record.State.SlotID, SlotOrder: record.State.SlotOrder})
		}
	}
	for _, chartID := range rankedChartIDs {
		if _, exists := included[chartID]; !exists {
			plan.FullRecordSlotsToUpdate = append(plan.FullRecordSlotsToUpdate, repository.PlayerRecordSlotUpdate{PlayerID: playerID, ChartID: chartID, SlotID: noneSlotID})
		}
	}
	for _, record := range worldsend {
		before, exists := worldsendBefore[record.ChartID]
		if !exists {
			plan.WorldsendRecordsToInsert = append(plan.WorldsendRecordsToInsert, record)
		} else if worldsendRecordMeaningfullyChanged(before, record.State) {
			plan.WorldsendRecordsToUpdate = append(plan.WorldsendRecordsToUpdate, record)
		}
	}
	return plan
}

func sameSlotOrder(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

type recordMasterLookup struct {
	songsByID       map[int]entity.PlayerDataSong
	clearLampNames  map[int]string
	comboLampNames  map[int]string
	fullChainNames  map[int]string
	slotNames       map[int]string
	difficultyNames map[int]string
}

// newRecordMasterLookup は PlayerRecord の関連エンティティ復元に必要なID→名称マップを構築します。
// 本番キャッシュ由来の *NamesByID を優先しつつ、単体テスト等で未設定の項目は個別マップから補完します。
func newRecordMasterLookup(masters *playerDataMaster) recordMasterLookup {
	lookup := recordMasterLookup{
		songsByID:       make(map[int]entity.PlayerDataSong, len(masters.songs)),
		clearLampNames:  make(map[int]string, max(len(masters.ClearLamps), len(masters.ClearLampNamesByID))),
		comboLampNames:  make(map[int]string, max(len(masters.ComboLamps), len(masters.ComboLampNamesByID))),
		fullChainNames:  make(map[int]string, max(len(masters.FullChains), len(masters.FullChainNamesByID))),
		slotNames:       make(map[int]string, max(len(masters.Slots), len(masters.SlotNamesByID))),
		difficultyNames: make(map[int]string, max(len(masters.Difficulties), len(masters.DifficultyNamesByID))),
	}
	for _, song := range masters.songs {
		lookup.songsByID[song.ID] = song
	}
	for _, item := range masters.ClearLamps {
		lookup.clearLampNames[item.ID] = item.Name
	}
	maps.Copy(lookup.clearLampNames, masters.ClearLampNamesByID)
	for _, item := range masters.ComboLamps {
		lookup.comboLampNames[item.ID] = item.Name
	}
	maps.Copy(lookup.comboLampNames, masters.ComboLampNamesByID)
	for _, item := range masters.FullChains {
		lookup.fullChainNames[item.ID] = item.Name
	}
	maps.Copy(lookup.fullChainNames, masters.FullChainNamesByID)
	for _, item := range masters.Slots {
		lookup.slotNames[item.ID] = item.Name
	}
	maps.Copy(lookup.slotNames, masters.SlotNamesByID)
	for _, item := range masters.Difficulties {
		lookup.difficultyNames[item.ID] = item.Name
	}
	maps.Copy(lookup.difficultyNames, masters.DifficultyNamesByID)
	return lookup
}

// applyWritePlanToPlayerRecords は保存前の通常譜面レコードへ writePlan の差分を適用し、
// 保存後の通常譜面レコード一覧（削除済み楽曲を除く）をメモリ上で構築します。
// 呼び出し元の beforeRecords およびその要素は変更しません。
func applyWritePlanToPlayerRecords(
	beforeRecords []*entity.PlayerRecord,
	writePlan repository.PlayerDataSaveInput,
	masters *playerDataMaster,
) ([]*entity.PlayerRecord, error) {
	if len(writePlan.FullRecordsToInsert) == 0 && len(writePlan.FullRecordsToUpdate) == 0 && len(writePlan.FullRecordSlotsToUpdate) == 0 {
		return beforeRecords, nil
	}
	if masters == nil || masters.PlayerDataMasters == nil {
		return nil, fmt.Errorf("player data masters is nil")
	}

	lookup := newRecordMasterLookup(masters)
	afterRecords := make([]*entity.PlayerRecord, len(beforeRecords), len(beforeRecords)+len(writePlan.FullRecordsToInsert))
	indexByChartID := make(map[int]int, len(beforeRecords)+len(writePlan.FullRecordsToInsert))
	for i, rec := range beforeRecords {
		afterRecords[i] = rec
		if rec != nil && rec.ChartID != 0 {
			indexByChartID[rec.ChartID] = i
		}
	}

	applyUpsert := func(upsert repository.PlayerRecordForUpsert) error {
		record, excluded, err := buildPlayerRecordFromUpsert(upsert, masters, lookup)
		if err != nil {
			return err
		}
		// FindByPlayerID と同じく削除済み楽曲のレコードは集計対象に含めません。
		if excluded {
			return nil
		}
		if idx, exists := indexByChartID[upsert.ChartID]; exists {
			afterRecords[idx] = record
			return nil
		}
		indexByChartID[upsert.ChartID] = len(afterRecords)
		afterRecords = append(afterRecords, record)
		return nil
	}

	for _, upsert := range writePlan.FullRecordsToInsert {
		if err := applyUpsert(upsert); err != nil {
			return nil, err
		}
	}
	for _, upsert := range writePlan.FullRecordsToUpdate {
		if err := applyUpsert(upsert); err != nil {
			return nil, err
		}
	}

	for _, slotUpdate := range writePlan.FullRecordSlotsToUpdate {
		idx, exists := indexByChartID[slotUpdate.ChartID]
		if !exists {
			// 削除済み楽曲など FindByPlayerID の対象外レコードは枠解除後も対象外のままです。
			continue
		}
		slotName, ok := lookup.slotNames[slotUpdate.SlotID]
		if !ok {
			return nil, fmt.Errorf("slot master not found: slot_id=%d", slotUpdate.SlotID)
		}
		existing := afterRecords[idx]
		if existing == nil {
			continue
		}
		copied := *existing
		copied.SlotID = slotUpdate.SlotID
		copied.SlotOrder = cloneIntPtr(slotUpdate.SlotOrder)
		copied.Slot = &master.Slot{ID: slotUpdate.SlotID, Name: slotName}
		afterRecords[idx] = &copied
	}

	return afterRecords, nil
}

func buildPlayerRecordFromUpsert(
	upsert repository.PlayerRecordForUpsert,
	masters *playerDataMaster,
	lookup recordMasterLookup,
) (*entity.PlayerRecord, bool, error) {
	chart, ok := masters.chartsByID[upsert.ChartID]
	if !ok {
		return nil, false, fmt.Errorf("chart master not found: chart_id=%d", upsert.ChartID)
	}
	song, ok := lookup.songsByID[chart.SongID]
	if !ok {
		return nil, false, fmt.Errorf("song master not found: song_id=%d", chart.SongID)
	}
	if song.IsDeleted {
		return nil, true, nil
	}
	clearLampName, ok := lookup.clearLampNames[upsert.State.ClearLampID]
	if !ok {
		return nil, false, fmt.Errorf("clear_lamp master not found: clear_lamp_id=%d", upsert.State.ClearLampID)
	}
	comboLampName, ok := lookup.comboLampNames[upsert.State.ComboLampID]
	if !ok {
		return nil, false, fmt.Errorf("combo_lamp master not found: combo_lamp_id=%d", upsert.State.ComboLampID)
	}
	fullChainName, ok := lookup.fullChainNames[upsert.State.FullChainID]
	if !ok {
		return nil, false, fmt.Errorf("full_chain master not found: full_chain_id=%d", upsert.State.FullChainID)
	}
	slotName, ok := lookup.slotNames[upsert.State.SlotID]
	if !ok {
		return nil, false, fmt.Errorf("slot master not found: slot_id=%d", upsert.State.SlotID)
	}
	difficultyName, ok := lookup.difficultyNames[chart.DifficultyID]
	if !ok {
		return nil, false, fmt.Errorf("difficulty master not found: difficulty_id=%d", chart.DifficultyID)
	}
	if upsert.State.Score < minScoreValue || upsert.State.Score > maxScoreValue {
		return nil, false, fmt.Errorf("score out of range: %d", upsert.State.Score)
	}
	parsedScore, err := score.NewScore(uint32(upsert.State.Score)) // #nosec G115
	if err != nil {
		return nil, false, fmt.Errorf("invalid score: %w", err)
	}

	return &entity.PlayerRecord{
		PlayerID:    upsert.PlayerID,
		ChartID:     upsert.ChartID,
		Score:       parsedScore,
		ClearLampID: upsert.State.ClearLampID,
		ComboLampID: upsert.State.ComboLampID,
		FullChainID: upsert.State.FullChainID,
		SlotID:      upsert.State.SlotID,
		SlotOrder:   cloneIntPtr(upsert.State.SlotOrder),
		UpdatedAt:   upsert.State.UpdatedAt,
		Chart: &entity.Chart{
			ID:             chart.ID,
			SongID:         chart.SongID,
			DifficultyID:   chart.DifficultyID,
			Const:          chart.Const,
			IsConstUnknown: chart.IsConstUnknown,
			Notes:          chart.Notes,
		},
		Song: &entity.Song{
			ID:          song.ID,
			DisplayID:   song.DisplayID,
			Title:       song.Title,
			Artist:      song.Artist,
			GenreID:     song.GenreID,
			BPM:         song.BPM,
			ReleasedAt:  song.ReleasedAt,
			OfficialIdx: song.OfficialIdx,
			Jacket:      song.Jacket,
			Charts:      []*entity.Chart{},
			IsDeleted:   song.IsDeleted,
		},
		ClearLamp:       &master.ClearLampType{ID: upsert.State.ClearLampID, Name: clearLampName},
		ComboLamp:       &master.ComboLampType{ID: upsert.State.ComboLampID, Name: comboLampName},
		FullChain:       &master.FullChainType{ID: upsert.State.FullChainID, Name: fullChainName},
		Slot:            &master.Slot{ID: upsert.State.SlotID, Name: slotName},
		ChartDifficulty: &master.ChartDifficulty{ID: chart.DifficultyID, Name: difficultyName},
	}, false, nil
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	return new(*v)
}
