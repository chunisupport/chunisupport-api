package usecase

import (
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	mastervo "github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanPlayerDataWrites(t *testing.T) {
	base := repository.PlayerRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, SlotID: 2, SlotOrder: new(1)}
	for _, tt := range []struct {
		name   string
		change func(*repository.PlayerRecordState)
		kind   string
	}{
		{"変更なし", func(s *repository.PlayerRecordState) {}, "none"},
		{"別ポインタの同順位", func(s *repository.PlayerRecordState) { s.SlotOrder = new(1) }, "none"},
		{"更新日時だけ", func(s *repository.PlayerRecordState) { s.UpdatedAt = time.Now() }, "none"},
		{"スコア", func(s *repository.PlayerRecordState) { s.Score++ }, "score"},
		{"クリアランプ", func(s *repository.PlayerRecordState) { s.ClearLampID++ }, "score"},
		{"コンボランプ", func(s *repository.PlayerRecordState) { s.ComboLampID++ }, "score"},
		{"フルチェイン", func(s *repository.PlayerRecordState) { s.FullChainID++ }, "score"},
		{"成績と枠", func(s *repository.PlayerRecordState) { s.Score++; s.SlotID = 3 }, "score"},
		{"枠", func(s *repository.PlayerRecordState) { s.SlotID = 3 }, "slot"},
		{"順位", func(s *repository.PlayerRecordState) { s.SlotOrder = new(2) }, "slot"},
		{"順位解除", func(s *repository.PlayerRecordState) { s.SlotOrder = nil }, "slot"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			after := base
			tt.change(&after)
			record := repository.PlayerRecordForUpsert{PlayerID: 77, ChartID: 101, State: after}
			plan := planPlayerDataWrites(77, 1, []repository.PlayerRecordForUpsert{record}, map[int]repository.PlayerRecordState{101: base}, []int{101}, nil, nil)
			assert.Empty(t, plan.FullRecordsToInsert)
			assert.Empty(t, plan.WorldsendRecordsToInsert)
			assert.Empty(t, plan.WorldsendRecordsToUpdate)
			if tt.kind == "score" {
				assert.Equal(t, []repository.PlayerRecordForUpsert{record}, plan.FullRecordsToUpdate)
			} else {
				assert.Empty(t, plan.FullRecordsToUpdate)
			}
			if tt.kind == "slot" {
				assert.Equal(t, []repository.PlayerRecordSlotUpdate{{PlayerID: 77, ChartID: 101, SlotID: after.SlotID, SlotOrder: after.SlotOrder}}, plan.FullRecordSlotsToUpdate)
			} else {
				assert.Empty(t, plan.FullRecordSlotsToUpdate)
			}
		})
	}
	t.Run("新規と入力外の枠解除", func(t *testing.T) {
		record := repository.PlayerRecordForUpsert{PlayerID: 77, ChartID: 101, State: base}
		plan := planPlayerDataWrites(77, 9, []repository.PlayerRecordForUpsert{record}, nil, []int{102}, nil, nil)
		assert.Equal(t, []repository.PlayerRecordForUpsert{record}, plan.FullRecordsToInsert)
		assert.Equal(t, []repository.PlayerRecordSlotUpdate{{PlayerID: 77, ChartID: 102, SlotID: 9}}, plan.FullRecordSlotsToUpdate)
	})
	t.Run("両方nilの順位と入力外枠なし", func(t *testing.T) {
		base.SlotOrder = nil
		plan := planPlayerDataWrites(77, 1, []repository.PlayerRecordForUpsert{{PlayerID: 77, ChartID: 101, State: base}}, map[int]repository.PlayerRecordState{101: base, 102: base}, nil, nil, nil)
		assert.Empty(t, plan.FullRecordsToUpdate)
		assert.Empty(t, plan.FullRecordSlotsToUpdate)
	})
	t.Run("空入力は全枠解除", func(t *testing.T) {
		plan := planPlayerDataWrites(77, 1, nil, nil, []int{101, 102}, nil, nil)
		require.Len(t, plan.FullRecordSlotsToUpdate, 2)
		for _, r := range plan.FullRecordSlotsToUpdate {
			assert.Equal(t, 1, r.SlotID)
			assert.Nil(t, r.SlotOrder)
		}
	})
}

func TestPlanPlayerDataWrites_Worldsend(t *testing.T) {
	base := repository.WorldsendRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1}
	for _, tt := range []struct {
		name   string
		exists bool
		change func(*repository.WorldsendRecordState)
		kind   string
	}{
		{"新規", false, func(s *repository.WorldsendRecordState) {}, "insert"},
		{"変更なし", true, func(s *repository.WorldsendRecordState) {}, "none"},
		{"スコア", true, func(s *repository.WorldsendRecordState) { s.Score++ }, "update"},
		{"クリアランプ", true, func(s *repository.WorldsendRecordState) { s.ClearLampID++ }, "update"},
		{"コンボランプ", true, func(s *repository.WorldsendRecordState) { s.ComboLampID++ }, "update"},
		{"フルチェイン", true, func(s *repository.WorldsendRecordState) { s.FullChainID++ }, "update"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			after := base
			tt.change(&after)
			before := map[int]repository.WorldsendRecordState{}
			if tt.exists {
				before[201] = base
			}
			r := repository.WorldsendRecordForUpsert{PlayerID: 77, ChartID: 201, State: after}
			plan := planPlayerDataWrites(77, 1, nil, nil, nil, []repository.WorldsendRecordForUpsert{r}, before)
			if tt.kind == "insert" {
				assert.Equal(t, []repository.WorldsendRecordForUpsert{r}, plan.WorldsendRecordsToInsert)
			} else {
				assert.Empty(t, plan.WorldsendRecordsToInsert)
			}
			if tt.kind == "update" {
				assert.Equal(t, []repository.WorldsendRecordForUpsert{r}, plan.WorldsendRecordsToUpdate)
			} else {
				assert.Empty(t, plan.WorldsendRecordsToUpdate)
			}
		})
	}
}

func newWritePlanApplyTestMasters() *playerDataMaster {
	return &playerDataMaster{
		PlayerDataMasters: &domainmasterdata.PlayerDataMasters{
			CommonMasters: domainmasterdata.CommonMasters{
				DifficultyNamesByID: map[int]string{
					entity.DifficultyIDExpert: "EXPERT",
					entity.DifficultyIDMaster: "MASTER",
					entity.DifficultyIDUltima: "ULTIMA",
				},
			},
			ClearLampNamesByID: map[int]string{1: "FAILED", 2: "CLEAR", 3: "HARD", 5: "ABSOLUTE"},
			ComboLampNamesByID: map[int]string{1: "NONE", 2: "FULL COMBO", 3: "ALL JUSTICE"},
			FullChainNamesByID: map[int]string{1: "NONE", 2: "FULL CHAIN GOLD", 3: "FULL CHAIN PLATINUM", 17: "FULL CHAIN RAINBOW"},
			SlotNamesByID:      map[int]string{1: "none", 2: "best", 3: "new", 4: "best_candidate"},
			Difficulties: map[string]mastervo.ChartDifficulty{
				"EXPERT": {ID: entity.DifficultyIDExpert, Name: "EXPERT", SortOrder: 3},
				"MASTER": {ID: entity.DifficultyIDMaster, Name: "MASTER", SortOrder: 4},
				"ULTIMA": {ID: entity.DifficultyIDUltima, Name: "ULTIMA", SortOrder: 5},
			},
		},
		songs: map[string]entity.PlayerDataSong{
			"song-1":       {ID: 1, DisplayID: "disp-1", OfficialIdx: "song-1", Title: "Song 1", Artist: "Artist 1"},
			"song-2":       {ID: 2, DisplayID: "disp-2", OfficialIdx: "song-2", Title: "Song 2", Artist: "Artist 2"},
			"deleted-song": {ID: 3, DisplayID: "disp-3", OfficialIdx: "deleted-song", Title: "Deleted Song", IsDeleted: true},
		},
		chartsByID: map[int]entity.PlayerDataChart{
			101: {ID: 101, SongID: 1, DifficultyID: entity.DifficultyIDMaster, Const: chartconstant.ChartConstant(15.0)},
			102: {ID: 102, SongID: 2, DifficultyID: entity.DifficultyIDUltima, Const: chartconstant.ChartConstant(14.5)},
			103: {ID: 103, SongID: 3, DifficultyID: entity.DifficultyIDMaster, Const: chartconstant.ChartConstant(13.5)},
		},
	}
}

func TestApplyWritePlanToPlayerRecords(t *testing.T) {
	beforeTime := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	afterTime := beforeTime.Add(time.Hour)

	t.Run("新規追加・更新・枠変更・枠解除・削除済み楽曲除外をメモリ上で反映する", func(t *testing.T) {
		// Given: 既存レコードは 101(更新対象) と 201(枠解除対象) の2件
		before101 := &entity.PlayerRecord{
			PlayerID:        77,
			ChartID:         101,
			Score:           score.Score(1000000),
			ClearLampID:     2,
			ComboLampID:     1,
			FullChainID:     1,
			SlotID:          4,
			SlotOrder:       new(1),
			UpdatedAt:       beforeTime,
			Chart:           &entity.Chart{ID: 101, SongID: 1, DifficultyID: entity.DifficultyIDMaster, Const: chartconstant.ChartConstant(15.0)},
			Song:            &entity.Song{ID: 1, DisplayID: "disp-1", OfficialIdx: "song-1", Title: "Song 1"},
			ClearLamp:       &mastervo.ClearLampType{ID: 2, Name: "CLEAR"},
			ComboLamp:       &mastervo.ComboLampType{ID: 1, Name: "NONE"},
			FullChain:       &mastervo.FullChainType{ID: 1, Name: "NONE"},
			Slot:            &mastervo.Slot{ID: 4, Name: "best_candidate"},
			ChartDifficulty: &mastervo.ChartDifficulty{ID: entity.DifficultyIDMaster, Name: "MASTER"},
		}
		before201 := &entity.PlayerRecord{
			PlayerID:        77,
			ChartID:         201,
			Score:           score.Score(1007500),
			ClearLampID:     3,
			ComboLampID:     2,
			FullChainID:     1,
			SlotID:          2,
			SlotOrder:       new(3),
			UpdatedAt:       beforeTime,
			Chart:           &entity.Chart{ID: 201, SongID: 20, DifficultyID: entity.DifficultyIDExpert, Const: chartconstant.ChartConstant(13.8)},
			Song:            &entity.Song{ID: 20, DisplayID: "disp-20", OfficialIdx: "song-20", Title: "Song 20"},
			ClearLamp:       &mastervo.ClearLampType{ID: 3, Name: "HARD"},
			ComboLamp:       &mastervo.ComboLampType{ID: 2, Name: "FULL COMBO"},
			FullChain:       &mastervo.FullChainType{ID: 1, Name: "NONE"},
			Slot:            &mastervo.Slot{ID: 2, Name: "best"},
			ChartDifficulty: &mastervo.ChartDifficulty{ID: entity.DifficultyIDExpert, Name: "EXPERT"},
		}
		beforeRecords := []*entity.PlayerRecord{before101, before201}
		plan := repository.PlayerDataSaveInput{
			FullRecordsToInsert: []repository.PlayerRecordForUpsert{
				{
					PlayerID: 77,
					ChartID:  102,
					State: repository.PlayerRecordState{
						Score: 1009500, ClearLampID: 5, ComboLampID: 3, FullChainID: 17, SlotID: 3, SlotOrder: new(1), UpdatedAt: afterTime,
					},
				},
				{
					// 削除済み楽曲はDBに保存されても FindByPlayerID 相当の結果には含めない
					PlayerID: 77,
					ChartID:  103,
					State: repository.PlayerRecordState{
						Score: 1010000, ClearLampID: 5, ComboLampID: 3, FullChainID: 2, SlotID: 2, SlotOrder: new(2), UpdatedAt: afterTime,
					},
				},
			},
			FullRecordsToUpdate: []repository.PlayerRecordForUpsert{
				{
					PlayerID: 77,
					ChartID:  101,
					State: repository.PlayerRecordState{
						Score: 1009000, ClearLampID: 5, ComboLampID: 3, FullChainID: 2, SlotID: 2, SlotOrder: new(1), UpdatedAt: afterTime,
					},
				},
			},
			FullRecordSlotsToUpdate: []repository.PlayerRecordSlotUpdate{
				{PlayerID: 77, ChartID: 201, SlotID: 1, SlotOrder: nil},
				// 削除済み楽曲など beforeRecords に存在しない枠解除は無視する
				{PlayerID: 77, ChartID: 999, SlotID: 1, SlotOrder: nil},
			},
		}

		// When
		afterRecords, err := applyWritePlanToPlayerRecords(beforeRecords, plan, newWritePlanApplyTestMasters())

		// Then
		require.NoError(t, err)
		require.Len(t, afterRecords, 3)

		byChartID := make(map[int]*entity.PlayerRecord, len(afterRecords))
		for _, rec := range afterRecords {
			byChartID[rec.ChartID] = rec
		}

		// 101: スコア・ランプ・枠が更新されている
		rec101 := byChartID[101]
		require.NotNil(t, rec101)
		assert.Equal(t, score.Score(1009000), rec101.Score)
		assert.Equal(t, "ABSOLUTE", rec101.ClearLamp.Name)
		assert.Equal(t, "ALL JUSTICE", rec101.ComboLamp.Name)
		assert.Equal(t, "FULL CHAIN GOLD", rec101.FullChain.Name)
		assert.Equal(t, "best", rec101.Slot.Name)
		assert.Equal(t, new(1), rec101.SlotOrder)
		assert.Equal(t, afterTime, rec101.UpdatedAt)
		// 呼び出し元の before101 は破壊されていない
		assert.Equal(t, score.Score(1000000), before101.Score)
		assert.Equal(t, "best_candidate", before101.Slot.Name)

		// 102: 新規追加されマスタ関連が復元されている
		rec102 := byChartID[102]
		require.NotNil(t, rec102)
		assert.Equal(t, score.Score(1009500), rec102.Score)
		assert.Equal(t, 2, rec102.Song.ID)
		assert.Equal(t, chartconstant.ChartConstant(14.5), rec102.Chart.Const)
		assert.Equal(t, "ULTIMA", rec102.ChartDifficulty.Name)
		assert.Equal(t, "ABSOLUTE", rec102.ClearLamp.Name)
		assert.Equal(t, "ALL JUSTICE", rec102.ComboLamp.Name)
		assert.Equal(t, "FULL CHAIN RAINBOW", rec102.FullChain.Name)
		assert.Equal(t, "new", rec102.Slot.Name)
		assert.Equal(t, new(1), rec102.SlotOrder)

		// 201: 枠だけ解除され UpdatedAt と成績は維持されている
		rec201 := byChartID[201]
		require.NotNil(t, rec201)
		assert.Equal(t, score.Score(1007500), rec201.Score)
		assert.Equal(t, 1, rec201.SlotID)
		assert.Nil(t, rec201.SlotOrder)
		assert.Equal(t, "none", rec201.Slot.Name)
		assert.Equal(t, beforeTime, rec201.UpdatedAt)
		// 呼び出し元の before201 は破壊されていない
		assert.Equal(t, 2, before201.SlotID)
		assert.Equal(t, "best", before201.Slot.Name)

		// 103: 削除済み楽曲は除外されている
		assert.NotContains(t, byChartID, 103)
	})

	t.Run("マスタ情報欠損時はエラーを返す", func(t *testing.T) {
		tests := []struct {
			name    string
			plan    repository.PlayerDataSaveInput
			masters func() *playerDataMaster
		}{
			{
				name: "譜面マスタ欠損",
				plan: repository.PlayerDataSaveInput{
					FullRecordsToInsert: []repository.PlayerRecordForUpsert{{PlayerID: 77, ChartID: 999, State: repository.PlayerRecordState{Score: 1000000, ClearLampID: 2, ComboLampID: 1, FullChainID: 1, SlotID: 1}}},
				},
				masters: newWritePlanApplyTestMasters,
			},
			{
				name: "枠マスタ欠損",
				plan: repository.PlayerDataSaveInput{
					FullRecordSlotsToUpdate: []repository.PlayerRecordSlotUpdate{{PlayerID: 77, ChartID: 101, SlotID: 999}},
				},
				masters: newWritePlanApplyTestMasters,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				before := []*entity.PlayerRecord{{ChartID: 101, SlotID: 2, Slot: &mastervo.Slot{ID: 2, Name: "best"}}}
				_, err := applyWritePlanToPlayerRecords(before, tt.plan, tt.masters())
				assert.Error(t, err)
			})
		}
	})
}
