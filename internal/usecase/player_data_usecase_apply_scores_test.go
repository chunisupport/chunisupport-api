package usecase

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	mastervo "github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	api_internal "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyScores_通常譜面とWORLDSENDを保存し通常譜面だけをOVERPOWER集計する(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 4, 27, 12, 34, 56, 0, time.UTC)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats: &repository.OverpowerTargetStats{
			MaxOverpowerTotal: service.CalcSongMaxOP(15.0) + service.CalcSongMaxOP(14.0),
		},
	}
	uc := &playerDataUsecase{
		playerDataRepo: repo,
		playerRecRepo:  &stubPlayerRecordRepositoryForApplyScoresTest{},
		worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{
			records: []*entity.PlayerWorldsendRecord{{
				Score: 1009000, ClearLamp: &entity.ClearLampType{Name: "HARD"},
				ComboLamp: &entity.ComboLampType{Name: "FULL COMBO"}, FullChain: &entity.FullChainType{Name: "FULL CHAIN GOLD"},
			}},
		},
	}
	masters := newApplyScoresTestMasters()
	payload := PlayerDataScorePayload{
		Standard: []PlayerDataScoreEntry{
			{
				Idx:       "full-song",
				Diff:      "MAS",
				Score:     1010000,
				ClearLamp: new("absolute"),
				ComboLv:   new(3),
				FullChain: new(3),
				Slot:      new("best"),
				Order:     new(1),
			},
		},
		Worldsend: []PlayerDataScoreEntry{
			{
				Idx:       "world-song",
				Score:     1009000,
				ClearLamp: new("hard"),
				ComboLv:   new(2),
				FullChain: new(2),
			},
		},
	}

	// When
	counts, skipped, changes, statistics, overpower, err := uc.applyScores(context.Background(), nil, 99, payload, masters, updatedAt, service.PlayerRecordStatisticsSnapshot{})

	// Then
	require.NoError(t, err)
	assert.Equal(t, api_internal.PlayerDataCounts{
		FullRecordsUpserted:             1,
		WorldsendRecordsUpserted:        1,
		FullRecordsActuallyChanged:      1,
		WorldsendRecordsActuallyChanged: 1,
	}, counts)
	assert.Empty(t, skipped)
	assert.Len(t, changes, 2)
	assert.Equal(t, int64(1010000), statistics.Overall.TotalHighScore.After)
	assert.Equal(t, int64(1010000), statistics.Overall.TotalHighScore.Delta)
	assert.Equal(t, 1, statistics.Overall.RecordStatistics.AJ.After)
	assert.Equal(t, 1, statistics.Overall.RecordStatistics.FC.After)
	assert.Equal(t, 1, statistics.ByDifficulty["MASTER"].RecordStatistics.MAX.After)
	assert.Equal(t, int64(1009000), statistics.ByDifficulty["WE"].TotalHighScore.After)
	assert.Equal(t, 1, statistics.ByDifficulty["WE"].RecordStatistics.FC.After)
	assert.Len(t, statistics.ByDifficulty, 6)
	require.Equal(t, 1, repo.saveCalls)
	assert.Equal(t, repository.OverpowerTargetFilter{ExcludeWorldsend: true, ExcludeDeleted: true, PlayerID: new(99)}, repo.receivedFilter)

	require.Len(t, repo.savedInput.FullRecordsToInsert, 1)
	assert.Equal(t, repository.PlayerRecordForUpsert{
		PlayerID: 99,
		ChartID:  101,
		State: repository.PlayerRecordState{
			Score:       1010000,
			ClearLampID: 5,
			ComboLampID: 3,
			FullChainID: 2,
			SlotID:      2,
			SlotOrder:   new(1),
			UpdatedAt:   updatedAt,
		},
	}, repo.savedInput.FullRecordsToInsert[0])

	require.Len(t, repo.savedInput.WorldsendRecordsToInsert, 1)
	assert.Equal(t, repository.WorldsendRecordForUpsert{
		PlayerID: 99,
		ChartID:  201,
		State: repository.WorldsendRecordState{
			Score:       1009000,
			ClearLampID: 3,
			ComboLampID: 2,
			FullChainID: 3,
			UpdatedAt:   updatedAt,
		},
	}, repo.savedInput.WorldsendRecordsToInsert[0])

	require.NotNil(t, overpower.Value)
	require.NotNil(t, overpower.Percent)
	wantValue := service.CalcSingleOverpower(1010000, 15.0, 3)
	wantPercent := service.CalcOverpowerPercent(wantValue, repo.overpowerStats.MaxOverpowerTotal)
	assert.InDelta(t, wantValue, *overpower.Value, 0.0001)
	assert.InDelta(t, wantPercent, *overpower.Percent, 0.0001)
	assert.Equal(t, repo.overpowerStats.MaxOverpowerTotal, overpower.MaxOverpowerTotal)
}

func TestApplyScores_既存レコードを含めてOVERPOWERを再計算する(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 4, 27, 12, 34, 56, 0, time.UTC)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats: &repository.OverpowerTargetStats{
			MaxOverpowerTotal: service.CalcSongMaxOP(15.0) + service.CalcSongMaxOP(14.0),
		},
	}
	playerRecRepo := &stubPlayerRecordRepositoryForApplyScoresTest{
		records: []*entity.PlayerRecord{
			{
				ChartID:         102,
				Score:           1009000,
				ComboLampID:     3,
				Song:            &entity.Song{ID: 2},
				Chart:           &entity.Chart{ID: 102, SongID: 2, Const: chartconstant.ChartConstant(14.0)},
				ChartDifficulty: &entity.ChartDifficulty{ID: 4, Name: "MASTER"},
				ClearLamp:       &entity.ClearLampType{ID: 2, Name: "CLEAR"}, ComboLamp: &entity.ComboLampType{ID: 3, Name: "ALL JUSTICE"}, FullChain: &entity.FullChainType{ID: 1, Name: "NONE"},
				Slot: &entity.Slot{ID: 1, Name: "none"},
			},
		},
	}
	uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: playerRecRepo, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}}
	masters := newApplyScoresTestMasters()
	payload := PlayerDataScorePayload{
		Standard: []PlayerDataScoreEntry{{
			Idx: "full-song", Diff: "MAS", Score: 1010000, ComboLv: new(3),
		}},
	}

	// When
	_, _, _, _, overpower, err := uc.applyScores(context.Background(), nil, 99, payload, masters, updatedAt, service.PlayerRecordStatisticsSnapshot{})

	// Then
	require.NoError(t, err)
	require.NotNil(t, overpower)
	require.NotNil(t, overpower.Value)
	require.NotNil(t, overpower.Percent)
	wantValue := service.CalcSingleOverpower(1010000, 15.0, 3) + service.CalcSingleOverpower(1009000, 14.0, 3)
	wantPercent := service.CalcOverpowerPercent(wantValue, repo.overpowerStats.MaxOverpowerTotal)
	assert.InDelta(t, wantValue, *overpower.Value, 0.0001)
	assert.InDelta(t, wantPercent, *overpower.Percent, 0.0001)
}

func TestApplyScores_未解禁曲を除外してOVERPOWERを再計算する(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 4, 27, 12, 34, 56, 0, time.UTC)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats: &repository.OverpowerTargetStats{
			MaxOverpowerTotal: service.CalcSongMaxOP(15.0) + service.CalcSongMaxOP(13.0),
		},
	}
	playerRecRepo := &stubPlayerRecordRepositoryForApplyScoresTest{
		records: []*entity.PlayerRecord{
			{
				Score:           1010000,
				ComboLampID:     3,
				Song:            &entity.Song{ID: 1},
				Chart:           &entity.Chart{Const: chartconstant.ChartConstant(15.0)},
				ChartDifficulty: &entity.ChartDifficulty{Name: "MASTER"},
				ClearLamp:       &entity.ClearLampType{Name: "CLEAR"}, ComboLamp: &entity.ComboLampType{Name: "ALL JUSTICE"}, FullChain: &entity.FullChainType{Name: "NONE"},
			},
			{
				Score:           1010000,
				ComboLampID:     3,
				Song:            &entity.Song{ID: 2},
				Chart:           &entity.Chart{Const: chartconstant.ChartConstant(14.0)},
				ChartDifficulty: &entity.ChartDifficulty{Name: "MASTER"},
				ClearLamp:       &entity.ClearLampType{Name: "CLEAR"}, ComboLamp: &entity.ComboLampType{Name: "ALL JUSTICE"}, FullChain: &entity.FullChainType{Name: "NONE"},
			},
			{
				Score:           1009000,
				ComboLampID:     3,
				Song:            &entity.Song{ID: 3},
				Chart:           &entity.Chart{Const: chartconstant.ChartConstant(13.0)},
				ChartDifficulty: &entity.ChartDifficulty{Name: "MASTER"},
				ClearLamp:       &entity.ClearLampType{Name: "CLEAR"}, ComboLamp: &entity.ComboLampType{Name: "ALL JUSTICE"}, FullChain: &entity.FullChainType{Name: "NONE"},
			},
			{
				Score:           1010000,
				ComboLampID:     3,
				Song:            &entity.Song{ID: 3},
				Chart:           &entity.Chart{Const: chartconstant.ChartConstant(15.0)},
				ChartDifficulty: &entity.ChartDifficulty{Name: "ULTIMA"},
				ClearLamp:       &entity.ClearLampType{Name: "CLEAR"}, ComboLamp: &entity.ComboLampType{Name: "ALL JUSTICE"}, FullChain: &entity.FullChainType{Name: "NONE"},
			},
		},
	}
	lockedRepo := &stubPlayerLockedSongRepositoryForApplyScoresTest{
		lockedSongs: []*entity.PlayerLockedSong{
			{PlayerID: 99, SongID: 2, IsUltima: false},
			{PlayerID: 99, SongID: 3, IsUltima: true},
		},
	}
	uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: playerRecRepo, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}, lockedRepo: lockedRepo}

	// When
	_, _, _, _, overpower, err := uc.applyScores(context.Background(), nil, 99, PlayerDataScorePayload{}, newApplyScoresTestMasters(), updatedAt, service.PlayerRecordStatisticsSnapshot{})

	// Then
	require.NoError(t, err)
	assert.Equal(t, 99, lockedRepo.receivedPlayerID)
	require.NotNil(t, overpower.Value)
	require.NotNil(t, overpower.Percent)
	wantValue := service.CalcSingleOverpower(1010000, 15.0, 3) + service.CalcSingleOverpower(1009000, 13.0, 3)
	wantPercent := service.CalcOverpowerPercent(wantValue, repo.overpowerStats.MaxOverpowerTotal)
	assert.InDelta(t, wantValue, *overpower.Value, 0.0001)
	assert.InDelta(t, wantPercent, *overpower.Percent, 0.0001)
}

func TestApplyScores_既存レコード取得失敗時はエラーを返す(t *testing.T) {
	// Given
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats: &repository.OverpowerTargetStats{MaxOverpowerTotal: service.CalcSongMaxOP(15.0)},
	}
	uc := &playerDataUsecase{
		playerDataRepo:   repo,
		playerRecRepo:    &stubPlayerRecordRepositoryForApplyScoresTest{err: context.DeadlineExceeded},
		worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{},
	}

	// When
	_, _, _, _, _, err := uc.applyScores(context.Background(), nil, 99, PlayerDataScorePayload{}, newApplyScoresTestMasters(), time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

	// Then
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestApplyScores_統計用の関連情報欠損時はエラーを返す(t *testing.T) {
	// Given
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats: &repository.OverpowerTargetStats{MaxOverpowerTotal: service.CalcSongMaxOP(15.0)},
	}
	uc := &playerDataUsecase{
		playerDataRepo: repo,
		playerRecRepo: &stubPlayerRecordRepositoryForApplyScoresTest{
			records: []*entity.PlayerRecord{{
				Score:       1009000,
				ComboLampID: 2,
				Song:        nil,
				Chart:       &entity.Chart{Const: chartconstant.ChartConstant(15.0)},
			}},
		},
		worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{},
	}

	// When
	_, _, _, _, _, err := uc.applyScores(context.Background(), nil, 99, PlayerDataScorePayload{}, newApplyScoresTestMasters(), time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

	// Then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing statistics relation")
}

func TestApplyScores_0点スコアを保存できる(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 4, 27, 12, 34, 56, 0, time.UTC)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats: &repository.OverpowerTargetStats{MaxOverpowerTotal: service.CalcSongMaxOP(15.0)},
	}
	uc := &playerDataUsecase{
		playerDataRepo:   repo,
		playerRecRepo:    &stubPlayerRecordRepositoryForApplyScoresTest{},
		worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{},
	}
	payload := PlayerDataScorePayload{
		Standard: []PlayerDataScoreEntry{
			{Idx: "full-song", Diff: "MAS", Score: 0},
		},
		Worldsend: []PlayerDataScoreEntry{
			{Idx: "world-song", Score: 0},
		},
	}

	// When
	counts, skipped, changes, statistics, _, err := uc.applyScores(
		context.Background(), nil, 99, payload, newApplyScoresTestMasters(), updatedAt, service.PlayerRecordStatisticsSnapshot{},
	)

	// Then
	require.NoError(t, err)
	assert.Equal(t, api_internal.PlayerDataCounts{
		FullRecordsUpserted:             1,
		WorldsendRecordsUpserted:        1,
		FullRecordsActuallyChanged:      1,
		WorldsendRecordsActuallyChanged: 1,
	}, counts)
	assert.Empty(t, skipped)
	assert.Len(t, changes, 2)
	assert.Equal(t, int64(0), statistics.Overall.TotalHighScore.After)
	require.Len(t, repo.savedInput.FullRecordsToInsert, 1)
	assert.Equal(t, 0, repo.savedInput.FullRecordsToInsert[0].State.Score)
	require.Len(t, repo.savedInput.WorldsendRecordsToInsert, 1)
	assert.Equal(t, 0, repo.savedInput.WorldsendRecordsToInsert[0].State.Score)
}

func TestApplyScores_不正レコードをスキップして理由を保持する(t *testing.T) {
	tests := []struct {
		name              string
		payload           PlayerDataScorePayload
		wantCounts        api_internal.PlayerDataCounts
		wantSkipped       []api_internal.SkippedRecord
		wantFullRecords   []repository.PlayerRecordForUpsert
		wantWorldsendRows []repository.WorldsendRecordForUpsert
	}{
		{
			name: "通常譜面で譜面解決失敗と範囲外スコアとスロット解決失敗を返す",
			payload: PlayerDataScorePayload{
				Standard: []PlayerDataScoreEntry{
					{Idx: "missing-song", Diff: "MAS", Score: 1000000},
					{Idx: "full-song", Diff: "MAS", Score: 1010001},
					{Idx: "full-song", Diff: "MAS", Score: 1009000, Slot: new("unknown")},
				},
			},
			wantCounts: api_internal.PlayerDataCounts{
				FullRecordsUpserted: 3,
				FullRecordsSkipped:  3,
			},
			wantSkipped: []api_internal.SkippedRecord{
				{RecordType: "standard", Reason: "failed to resolve chart", Details: "idx=missing-song, diff=MAS, error=resource not found: song(missing-song)"},
				{RecordType: "standard", Reason: "score out of range: 1010001", Details: "idx=full-song (Full Song), score=1010001"},
				{RecordType: "standard", Reason: "failed to resolve slot", Details: "idx=full-song (Full Song), slot=unknown, error=resource not found: slot(unknown)"},
			},
			wantFullRecords:   []repository.PlayerRecordForUpsert{},
			wantWorldsendRows: []repository.WorldsendRecordForUpsert{},
		},
		{
			name: "WORLDSENDで譜面解決失敗とランプ解決失敗を返す",
			payload: PlayerDataScorePayload{
				Worldsend: []PlayerDataScoreEntry{
					{Idx: "missing-world", Score: 1000000},
					{Idx: "world-song", Score: 1000000, ClearLamp: new("unknown")},
					{Idx: "world-song", Score: 1000000, ComboLv: new(9)},
					{Idx: "world-song", Score: 1000000, FullChain: new(9)},
				},
			},
			wantCounts: api_internal.PlayerDataCounts{
				WorldsendRecordsUpserted: 4,
				WorldsendRecordsSkipped:  4,
			},
			wantSkipped: []api_internal.SkippedRecord{
				{RecordType: "worldsend", Reason: "failed to resolve worldsend chart", Details: "idx=missing-world, error=resource not found: song(missing-world)"},
				{RecordType: "worldsend", Reason: "failed to resolve clear_lamp", Details: "idx=world-song (World Song), clear_lamp=unknown, error=resource not found: clear_lamp(UNKNOWN)"},
				{RecordType: "worldsend", Reason: "failed to resolve combo_lamp", Details: "idx=world-song (World Song), combo_lv=9, error=cmb_lv: unknown combo level: 9"},
				{RecordType: "worldsend", Reason: "failed to resolve full_chain", Details: "idx=world-song (World Song), full_chain=9, error=fch_lv: unknown full chain level: 9"},
			},
			wantFullRecords:   []repository.PlayerRecordForUpsert{},
			wantWorldsendRows: []repository.WorldsendRecordForUpsert{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubPlayerDataRepositoryForApplyScoresTest{
				overpowerStats: &repository.OverpowerTargetStats{MaxOverpowerTotal: service.CalcSongMaxOP(15.0)},
			}
			uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: &stubPlayerRecordRepositoryForApplyScoresTest{}, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}}

			// When
			counts, skipped, changes, _, overpower, err := uc.applyScores(context.Background(), nil, 77, tt.payload, newApplyScoresTestMasters(), time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

			// Then
			require.NoError(t, err)
			assert.Equal(t, tt.wantCounts, counts)
			assert.Equal(t, tt.wantSkipped, skipped)
			assert.ElementsMatch(t, tt.wantFullRecords, repo.savedInput.FullRecordsToInsert)
			assert.ElementsMatch(t, tt.wantWorldsendRows, repo.savedInput.WorldsendRecordsToInsert)
			assert.Empty(t, changes)
			require.NotNil(t, overpower.Value)
			require.NotNil(t, overpower.Percent)
			assert.Equal(t, 0.0, *overpower.Value)
			assert.Equal(t, 0.0, *overpower.Percent)
		})
	}
}

func TestResolveFullChainID_fchLvの値に応じてフルチェインIDを解決する(t *testing.T) {
	tests := []struct {
		name        string
		fullChain   *int
		expectedID  int
		expectedErr string
	}{
		{
			name:       "fch_lvがnilの場合はnoneとして解決される",
			fullChain:  nil,
			expectedID: 1,
		},
		{
			name:       "fch_lvが1の場合はnoneとして解決される",
			fullChain:  new(1),
			expectedID: 1,
		},
		{
			name:       "fch_lvが2の場合はfull chain platinumとして解決される",
			fullChain:  new(2),
			expectedID: 3,
		},
		{
			name:       "fch_lvが3の場合はfull chain goldとして解決される",
			fullChain:  new(3),
			expectedID: 2,
		},
		{
			name:       "fch_lvが4の場合は虹のマスタIDに解決される",
			fullChain:  new(4),
			expectedID: 17,
		},
		{
			name:        "未知のfch_lvはバリデーションエラーになる",
			fullChain:   new(9),
			expectedErr: "fch_lv: unknown full chain level: 9",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			masters := newApplyScoresTestMasters()

			// When
			id, err := resolveFullChainID(tt.fullChain, masters)

			// Then
			if tt.expectedErr != "" {
				require.Error(t, err)
				assert.EqualError(t, err, tt.expectedErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectedID, id)
		})
	}
}

func TestValidatePlayerDataIdentity_同一取得日時の本文だけを許可する(t *testing.T) {
	// Given
	updatedAt := time.Date(2026, 8, 25, 1, 2, 3, 0, time.UTC)
	latestUpdate, err := entity.NewPlayerLatestUpdate(10, 1, []byte("gzip-payload"), updatedAt, updatedAt.Add(time.Minute), "same-hash")
	require.NoError(t, err)

	tests := []struct {
		name         string
		bodyHash     string
		latest       *entity.PlayerLatestUpdate
		latestErr    error
		wantConflict bool
	}{
		{name: "同一本文は冪等として許可する", bodyHash: "same-hash", latest: latestUpdate},
		{name: "異なる本文は競合として拒否する", bodyHash: "different-hash", latest: latestUpdate, wantConflict: true},
		{name: "初回登録は許可する", bodyHash: "new-hash", latestErr: repository.ErrPlayerLatestUpdateNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: tt.latest, latestUpdateErr: tt.latestErr}
			uc := &playerDataUsecase{playerDataRepo: repo}

			// When
			_, err := uc.validatePlayerDataIdentity(context.Background(), nil, 10, updatedAt, tt.bodyHash)

			// Then
			if tt.wantConflict {
				var conflictErr *PlayerDataConflictError
				assert.ErrorAs(t, err, &conflictErr)
				assert.ErrorIs(t, err, entity.ErrConflictingPlayerDataBody)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateFullRecordSlots_枠順と件数を検証する(t *testing.T) {
	bestOrder1 := 1
	bestOrder2 := 2
	bestOrder31 := 31
	newOrder1 := 1
	candidateOrder10 := 10
	noneOrder := 1
	masters := newApplyScoresTestMasters()
	masters.SlotNamesByID = map[int]string{1: "none", 2: "best", 3: "new", 4: "best_candidate", 5: "new_candidate"}

	tests := []struct {
		name    string
		records []repository.PlayerRecordForUpsert
		wantErr string
	}{
		{
			name: "有効な枠は許可する",
			records: []repository.PlayerRecordForUpsert{
				{ChartID: 101, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &bestOrder1}},
				{ChartID: 102, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &bestOrder2}},
				{ChartID: 103, State: repository.PlayerRecordState{SlotID: 1}},
				{ChartID: 104, State: repository.PlayerRecordState{SlotID: 3, SlotOrder: &newOrder1}},
				{ChartID: 105, State: repository.PlayerRecordState{SlotID: 4, SlotOrder: &candidateOrder10}},
				{ChartID: 106, State: repository.PlayerRecordState{SlotID: 5, SlotOrder: &candidateOrder10}},
			},
		},
		{
			name: "noneに順位があれば拒否する",
			records: []repository.PlayerRecordForUpsert{
				{ChartID: 101, State: repository.PlayerRecordState{SlotID: 1, SlotOrder: &noneOrder}},
			},
			wantErr: "slot_order must be null for none slot",
		},
		{
			name: "本枠の順位範囲外を拒否する",
			records: []repository.PlayerRecordForUpsert{
				{ChartID: 101, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &bestOrder31}},
			},
			wantErr: "slot_order is out of range",
		},
		{
			name: "ranked枠に順位がなければ拒否する",
			records: []repository.PlayerRecordForUpsert{
				{ChartID: 101, State: repository.PlayerRecordState{SlotID: 2}},
			},
			wantErr: "slot_order is out of range",
		},
		{
			name: "同じ枠の順位重複を拒否する",
			records: []repository.PlayerRecordForUpsert{
				{ChartID: 101, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &bestOrder1}},
				{ChartID: 102, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &bestOrder1}},
			},
			wantErr: "slot_order is duplicated",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			err := validateFullRecordSlots(tt.records, masters, nil)

			// Then
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, "scores.standard", validationErr.Field)
			assert.Contains(t, validationErr.Message, tt.wantErr)
		})
	}
}

func TestPlayerDataSlotLimit_枠ごとの上限を返す(t *testing.T) {
	tests := []struct {
		name     string
		slotName string
		want     int
		wantOK   bool
	}{
		{name: "best", slotName: "best", want: 30, wantOK: true},
		{name: "new", slotName: "new", want: 20, wantOK: true},
		{name: "best candidate", slotName: "best_candidate", want: 10, wantOK: true},
		{name: "new candidate", slotName: "new_candidate", want: 10, wantOK: true},
		{name: "none", slotName: "none", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got, ok := playerDataSlotLimit(tt.slotName)

			// Then
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValidateFullRecordSlots_枠ごとの上限ちょうどは受理する(t *testing.T) {
	tests := []struct {
		name string
		// Given: 検証対象の枠
		slotID int
		// Given: 枠の上限と同数の件数（仕様で定められた固定値）
		count int
	}{
		{name: "bestは30件まで受理する", slotID: 2, count: 30},
		{name: "newは20件まで受理する", slotID: 3, count: 20},
		{name: "best_candidateは10件まで受理する", slotID: 4, count: 10},
		{name: "new_candidateは10件まで受理する", slotID: 5, count: 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 順位1から上限まで連続した枠を用意し、連続性の規則では拒否されないようにする。
			records := make([]repository.PlayerRecordForUpsert, 0, tt.count)
			for i := 1; i <= tt.count; i++ {
				order := i
				records = append(records, repository.PlayerRecordForUpsert{ChartID: i, State: repository.PlayerRecordState{SlotID: tt.slotID, SlotOrder: &order}})
			}

			// When
			err := validateFullRecordSlots(records, newApplyScoresTestMasters(), nil)

			// Then: 上限ちょうどは件数制限と順位範囲のどちらにも掛からず受理される。
			assert.NoError(t, err)
		})
	}
}

func TestValidateFullRecordSlots_枠ごとの上限超過は件数制限で拒否する(t *testing.T) {
	tests := []struct {
		name string
		// Given: 検証対象の枠
		slotID int
		// Given: 上限より1件多い件数（仕様で定められた固定値）
		count int
		// Then: 件数制限の規則で拒否されたことが分かる固定メッセージ
		wantMessage string
	}{
		{name: "newは21件で拒否する", slotID: 3, count: 21, wantMessage: "new slot exceeds its limit: max 20"},
		{name: "best_candidateは11件で拒否する", slotID: 4, count: 11, wantMessage: "best_candidate slot exceeds its limit: max 10"},
		{name: "new_candidateは11件で拒否する", slotID: 5, count: 11, wantMessage: "new_candidate slot exceeds its limit: max 10"},
	}
	// bestの31件はTestValidateFullRecordSlots_best枠が上限を超えたら拒否するで検証済みのため、重複させない。

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: 順位1から上限+1まで連続させ、連続性や順位範囲ではなく件数制限で拒否される入力にする。
			records := make([]repository.PlayerRecordForUpsert, 0, tt.count)
			for i := 1; i <= tt.count; i++ {
				order := i
				records = append(records, repository.PlayerRecordForUpsert{ChartID: i, State: repository.PlayerRecordState{SlotID: tt.slotID, SlotOrder: &order}})
			}

			// When
			err := validateFullRecordSlots(records, newApplyScoresTestMasters(), nil)

			// Then
			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, "scores.standard", validationErr.Field)
			assert.Contains(t, validationErr.Message, tt.wantMessage)
		})
	}
}

func TestValidateFullRecordSlots_順位0は範囲外で拒否する(t *testing.T) {
	// Given: 下限側の代表としてbest枠で順位0を用意する。件数は上限以内のため件数制限には掛からない。
	order := 0
	records := []repository.PlayerRecordForUpsert{
		{ChartID: 101, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &order}},
	}

	// When
	err := validateFullRecordSlots(records, newApplyScoresTestMasters(), nil)

	// Then: 順位範囲の規則で拒否され、件数制限のメッセージではない。
	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, "scores.standard", validationErr.Field)
	assert.Contains(t, validationErr.Message, "best slot_order is out of range: must be between 1 and 30")
	assert.NotContains(t, validationErr.Message, "exceeds its limit")
}

func TestValidateFullRecordSlots_best枠が上限を超えたら拒否する(t *testing.T) {
	// Given
	masters := newApplyScoresTestMasters()
	masters.SlotNamesByID = map[int]string{2: "best"}
	records := make([]repository.PlayerRecordForUpsert, 0, 31)
	for i := 1; i <= 31; i++ {
		order := i
		records = append(records, repository.PlayerRecordForUpsert{ChartID: 100 + i, State: repository.PlayerRecordState{SlotID: 2, SlotOrder: &order}})
	}

	// When
	err := validateFullRecordSlots(records, masters, nil)

	// Then
	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Contains(t, validationErr.Message, "slot exceeds its limit")
}

func TestApplyScores_空入力では既存枠だけを解除する(t *testing.T) {
	// Given
	repo := &stubPlayerDataRepositoryForApplyScoresTest{overpowerStats: &repository.OverpowerTargetStats{}, rankedChartIDs: []int{101}}
	uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: &stubPlayerRecordRepositoryForApplyScoresTest{}, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}}

	// When
	_, _, _, _, _, err := uc.applyScores(context.Background(), nil, 77, PlayerDataScorePayload{}, newApplyScoresTestMasters(), time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

	// Then
	require.NoError(t, err)
	assert.Equal(t, 1, repo.findRankedRecordsCalls)
	assert.Equal(t, 77, repo.findRankedRecordsPlayerID)
	assert.Equal(t, []string{"find", "save"}, repo.writeCallOrder)
	assert.Equal(t, []repository.PlayerRecordSlotUpdate{{PlayerID: 77, ChartID: 101, SlotID: 1}}, repo.savedInput.FullRecordSlotsToUpdate)
	assert.Empty(t, repo.savedInput.FullRecordsToInsert)
	assert.Empty(t, repo.savedInput.FullRecordsToUpdate)
}

func TestApplyScores_枠検証失敗時は枠取得も保存もしない(t *testing.T) {
	// Given
	masters := newApplyScoresTestMasters()
	masters.Slots["new"] = mastervo.Slot{ID: 3, Name: "new"}
	masters.SlotNamesByID = map[int]string{1: "none", 2: "best", 3: "new"}
	masters.songs["second-song"] = entity.PlayerDataSong{ID: 2, OfficialIdx: "second-song", Title: "Second Song"}
	masters.chartsByKey["2:4"] = entity.PlayerDataChart{ID: 102, SongID: 2, DifficultyID: 4, Const: chartconstant.ChartConstant(14.0)}
	masters.chartsByID[102] = masters.chartsByKey["2:4"]
	order := 1
	repo := &stubPlayerDataRepositoryForApplyScoresTest{overpowerStats: &repository.OverpowerTargetStats{}}
	uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: &stubPlayerRecordRepositoryForApplyScoresTest{}, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}}
	payload := PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
		{Idx: "full-song", Diff: "MAS", Score: 1_000_000, Slot: new("best"), Order: &order},
		{Idx: "second-song", Diff: "MAS", Score: 1_000_000, Slot: new("best"), Order: &order},
	}}

	// When
	_, _, _, _, _, err := uc.applyScores(context.Background(), nil, 77, payload, masters, time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

	// Then
	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Zero(t, repo.findRankedRecordsCalls)
	assert.Zero(t, repo.saveCalls)
}

func TestApplyScores_枠取得失敗時は保存しない(t *testing.T) {
	// Given
	repo := &stubPlayerDataRepositoryForApplyScoresTest{
		overpowerStats:       &repository.OverpowerTargetStats{},
		findRankedRecordsErr: context.DeadlineExceeded,
	}
	uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: &stubPlayerRecordRepositoryForApplyScoresTest{}, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}}

	// When
	_, _, _, _, _, err := uc.applyScores(context.Background(), nil, 77, PlayerDataScorePayload{}, newApplyScoresTestMasters(), time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

	// Then
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, 1, repo.findRankedRecordsCalls)
	assert.Zero(t, repo.saveCalls)
}

type stubPlayerDataRepositoryForApplyScoresTest struct {
	savedInput                     repository.PlayerDataSaveInput
	receivedFilter                 repository.OverpowerTargetFilter
	overpowerStats                 *repository.OverpowerTargetStats
	saveCalls                      int
	saveErr                        error
	overpowerErr                   error
	fullBefore                     map[int]repository.PlayerRecordState
	worldsendBefore                map[int]repository.WorldsendRecordState
	latestUpdate                   *entity.PlayerLatestUpdate
	latestUpdateErr                error
	latestUpdateExec               repository.Executor
	findLatestUpdateForUpdateCalls int
	latestUpdateSaveCalls          int
	findRankedRecordsCalls         int
	findRankedRecordsPlayerID      int
	findRankedRecordsErr           error
	rankedChartIDs                 []int
	writeCallOrder                 []string
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindPlayerRecordStatesByChartIDs(_ context.Context, _ repository.Executor, _ int, chartIDs []int) (map[int]repository.PlayerRecordState, error) {
	states := map[int]repository.PlayerRecordState{}
	for _, chartID := range chartIDs {
		state, ok := s.fullBefore[chartID]
		if ok {
			states[chartID] = state
		}
	}
	return states, nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindWorldsendRecordStatesByChartIDs(_ context.Context, _ repository.Executor, _ int, worldsendChartIDs []int) (map[int]repository.WorldsendRecordState, error) {
	states := map[int]repository.WorldsendRecordState{}
	for _, chartID := range worldsendChartIDs {
		state, ok := s.worldsendBefore[chartID]
		if ok {
			states[chartID] = state
		}
	}
	return states, nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindPlayLogChartCandidates(context.Context, repository.Executor, []string) ([]entity.PlayLogChartCandidate, error) {
	return nil, nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) ReplacePlayLogs(context.Context, repository.Executor, int, []entity.PlayerPlayLog) error {
	return nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) LoadMasterData(_ context.Context, _ repository.Executor, _ []string) (*repository.PlayerDataMaster, error) {
	return nil, nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) SavePlayerData(_ context.Context, _ repository.Executor, input repository.PlayerDataSaveInput) error {
	s.saveCalls++
	s.writeCallOrder = append(s.writeCallOrder, "save")
	s.savedInput = input
	return s.saveErr
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindRankedPlayerRecordChartIDs(_ context.Context, _ repository.Executor, playerID int) ([]int, error) {
	s.findRankedRecordsCalls++
	s.findRankedRecordsPlayerID = playerID
	s.writeCallOrder = append(s.writeCallOrder, "find")
	return s.rankedChartIDs, s.findRankedRecordsErr
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) GetOverpowerTargetStats(_ context.Context, filter repository.OverpowerTargetFilter) (*repository.OverpowerTargetStats, error) {
	s.receivedFilter = filter
	if s.overpowerStats == nil {
		return &repository.OverpowerTargetStats{}, s.overpowerErr
	}
	return s.overpowerStats, s.overpowerErr
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) GetOverpowerTargetStatsWithExecutor(ctx context.Context, exec repository.Executor, filter repository.OverpowerTargetFilter) (*repository.OverpowerTargetStats, error) {
	return s.GetOverpowerTargetStats(ctx, filter)
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) SaveLatestUpdate(_ context.Context, _ repository.Executor, _ *entity.PlayerLatestUpdate) error {
	s.latestUpdateSaveCalls++
	return nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindLatestUpdateByPlayerID(_ context.Context, _ int) (*entity.PlayerLatestUpdate, error) {
	return s.latestUpdate, s.latestUpdateErr
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindRecentUpdatesByPlayerID(_ context.Context, _ int) ([]*entity.PlayerLatestUpdate, error) {
	if s.latestUpdate == nil {
		return nil, nil
	}
	return []*entity.PlayerLatestUpdate{s.latestUpdate}, nil
}

func (s *stubPlayerDataRepositoryForApplyScoresTest) FindLatestUpdateByPlayerIDForUpdate(_ context.Context, exec repository.Executor, _ int) (*entity.PlayerLatestUpdate, error) {
	s.findLatestUpdateForUpdateCalls++
	s.latestUpdateExec = exec
	return s.latestUpdate, s.latestUpdateErr
}

type stubPlayerLockedSongRepositoryForApplyScoresTest struct {
	lockedSongs      []*entity.PlayerLockedSong
	receivedPlayerID int
	err              error
}

func (s *stubPlayerLockedSongRepositoryForApplyScoresTest) ListByPlayerID(_ context.Context, _ repository.Executor, playerID int) ([]*entity.PlayerLockedSong, error) {
	s.receivedPlayerID = playerID
	return s.lockedSongs, s.err
}

func (s *stubPlayerLockedSongRepositoryForApplyScoresTest) Create(_ context.Context, _ repository.Executor, _ *entity.PlayerLockedSong) error {
	return nil
}

func (s *stubPlayerLockedSongRepositoryForApplyScoresTest) Delete(_ context.Context, _ repository.Executor, _ int, _ int, _ bool) error {
	return nil
}

func (s *stubPlayerLockedSongRepositoryForApplyScoresTest) BulkCreate(_ context.Context, _ repository.Executor, _ []*entity.PlayerLockedSong) error {
	return nil
}

func (s *stubPlayerLockedSongRepositoryForApplyScoresTest) BulkDelete(_ context.Context, _ repository.Executor, _ int, _ []int, _ []bool) error {
	return nil
}

func (s *stubPlayerLockedSongRepositoryForApplyScoresTest) DeleteBySongID(_ context.Context, _ repository.Executor, _ int) error {
	return nil
}

func newApplyScoresTestMasters() *playerDataMaster {
	return &playerDataMaster{
		PlayerDataMasters: &domainmasterdata.PlayerDataMasters{
			CommonMasters: domainmasterdata.CommonMasters{
				DifficultyNamesByID: map[int]string{4: "MASTER"},
			},
			ClearLamps: map[string]mastervo.ClearLampType{
				"failed":      {ID: 1, Name: "FAILED"},
				"clear":       {ID: 2, Name: "CLEAR"},
				"hard":        {ID: 3, Name: "HARD"},
				"brave":       {ID: 4, Name: "BRAVE"},
				"absolute":    {ID: 5, Name: "ABSOLUTE"},
				"catastrophy": {ID: 6, Name: "CATASTROPHY"},
			},
			ClearLampNamesByID: map[int]string{
				1: "FAILED", 2: "CLEAR", 3: "HARD", 4: "BRAVE", 5: "ABSOLUTE", 6: "CATASTROPHY",
			},
			ComboLamps: map[string]mastervo.ComboLampType{
				"none":        {ID: 1, Name: "none"},
				"full combo":  {ID: 2, Name: "full combo"},
				"all justice": {ID: 3, Name: "all justice"},
			},
			ComboLampNamesByID: map[int]string{
				1: "NONE", 2: "FULL COMBO", 3: "ALL JUSTICE",
			},
			FullChains: map[string]mastervo.FullChainType{
				"none":                {ID: 1, Name: "none"},
				"full chain gold":     {ID: 2, Name: "full chain gold"},
				"full chain platinum": {ID: 3, Name: "full chain platinum"},
				"full chain rainbow":  {ID: 17, Name: "FULL CHAIN RAINBOW"},
			},
			FullChainNamesByID: map[int]string{
				1: "NONE", 2: "FULL CHAIN GOLD", 3: "FULL CHAIN PLATINUM", 17: "FULL CHAIN RAINBOW",
			},
			Slots: map[string]mastervo.Slot{
				"none":           {ID: 1, Name: "none"},
				"best":           {ID: 2, Name: "best"},
				"new":            {ID: 3, Name: "new"},
				"best_candidate": {ID: 4, Name: "best_candidate"},
				"new_candidate":  {ID: 5, Name: "new_candidate"},
			},
			SlotNamesByID: map[int]string{1: "none", 2: "best", 3: "new", 4: "best_candidate", 5: "new_candidate"},
			Difficulties: map[string]mastervo.ChartDifficulty{
				"MASTER": {ID: 4, Name: "MASTER", SortOrder: 4},
			},
		},
		songs: map[string]entity.PlayerDataSong{
			"full-song":  {ID: 1, OfficialIdx: "full-song", Title: "Full Song"},
			"world-song": {ID: 2, OfficialIdx: "world-song", Title: "World Song"},
		},
		chartsByKey: map[string]entity.PlayerDataChart{
			"1:4": {ID: 101, SongID: 1, DifficultyID: 4, Const: chartconstant.ChartConstant(15.0)},
		},
		chartsByID: map[int]entity.PlayerDataChart{
			101: {ID: 101, SongID: 1, DifficultyID: 4, Const: chartconstant.ChartConstant(15.0)},
		},
		worldsendBySongID: map[int]entity.PlayerDataWorldsendChart{
			2: {ID: 201, SongID: 2},
		},
	}
}

type stubPlayerRecordRepositoryForApplyScoresTest struct {
	records []*entity.PlayerRecord
	err     error
}

type stubWorldsendRecordRepositoryForApplyScoresTest struct {
	records []*entity.PlayerWorldsendRecord
	err     error
}

func (s *stubWorldsendRecordRepositoryForApplyScoresTest) FindByPlayerID(_ context.Context, _ repository.Executor, _ int) ([]*entity.PlayerWorldsendRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.records, nil
}

func (s *stubWorldsendRecordRepositoryForApplyScoresTest) FindByPlayerIDAndSongDisplayID(ctx context.Context, exec repository.Executor, playerID int, _ string) ([]*entity.PlayerWorldsendRecord, error) {
	return s.FindByPlayerID(ctx, exec, playerID)
}

func (s *stubPlayerRecordRepositoryForApplyScoresTest) FindByPlayerID(_ context.Context, _ repository.Executor, _ int) ([]*entity.PlayerRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.records, nil
}

func (s *stubPlayerRecordRepositoryForApplyScoresTest) FindByPlayerIDAndSongDisplayID(ctx context.Context, exec repository.Executor, playerID int, displayID string) ([]*entity.PlayerRecord, error) {
	return s.FindByPlayerID(ctx, exec, playerID)
}

func (s *stubPlayerRecordRepositoryForApplyScoresTest) FindByPlayerIDForRating(_ context.Context, _ repository.Executor, _ int) ([]*entity.PlayerRecord, error) {
	return nil, nil
}

func (s *stubPlayerRecordRepositoryForApplyScoresTest) FindOPTargetCandidatesByPlayerID(_ context.Context, _ repository.Executor, _ int) ([]repository.PlayerRecordOPTargetCandidate, error) {
	return nil, nil
}

func (s *stubPlayerRecordRepositoryForApplyScoresTest) GetLastScoreUpdate(_ context.Context, _ repository.Executor, _ int) (*time.Time, error) {
	return nil, nil
}

func TestApplyScores_保存前状態との差分を返す(t *testing.T) {
	tests := []struct {
		name        string
		fullBefore  map[int]repository.PlayerRecordState
		worldBefore map[int]repository.WorldsendRecordState
		payload     PlayerDataScorePayload
		wantCounts  api_internal.PlayerDataCounts
		wantChanges []api_internal.PlayerDataRecordChange
	}{
		{
			name: "未登録の通常譜面とWORLDSENDはnewになる",
			payload: PlayerDataScorePayload{
				Standard:  []PlayerDataScoreEntry{{Idx: "full-song", Diff: "MAS", Score: 1000000}},
				Worldsend: []PlayerDataScoreEntry{{Idx: "world-song", Score: 990000}},
			},
			wantCounts: api_internal.PlayerDataCounts{FullRecordsUpserted: 1, WorldsendRecordsUpserted: 1, FullRecordsActuallyChanged: 1, WorldsendRecordsActuallyChanged: 1},
			wantChanges: []api_internal.PlayerDataRecordChange{
				{
					RecordType: "standard", ChangeType: "new", Idx: "full-song", Diff: "MASTER",
					After: api_internal.PlayerDataRecordState{Score: 1000000, ClearLamp: new("FAILED")},
				},
				{
					RecordType: "worldsend", ChangeType: "new", Idx: "world-song", Diff: "WE",
					After: api_internal.PlayerDataRecordState{Score: 990000, ClearLamp: new("FAILED")},
				},
			},
		},
		{
			name:       "scoreとランプが同じでslotだけ違う場合は差分なし",
			fullBefore: map[int]repository.PlayerRecordState{101: {Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, SlotID: 1}},
			payload:    PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{{Idx: "full-song", Diff: "MAS", Score: 1000000, Slot: new("best"), Order: new(1)}}},
			wantCounts: api_internal.PlayerDataCounts{FullRecordsUpserted: 1},
		},
		{
			name:       "同一キー重複は最後の1件だけを保存して差分対象にする",
			fullBefore: map[int]repository.PlayerRecordState{101: {Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1}},
			payload: PlayerDataScorePayload{Standard: []PlayerDataScoreEntry{
				{Idx: "full-song", Diff: "MAS", Score: 1000000},
				{Idx: "full-song", Diff: "MAS", Score: 1005000, ComboLv: new(2)},
			}},
			wantCounts: api_internal.PlayerDataCounts{FullRecordsUpserted: 2, FullRecordsActuallyChanged: 1},
			wantChanges: []api_internal.PlayerDataRecordChange{{
				RecordType: "standard", ChangeType: "updated", Idx: "full-song", Diff: "MASTER",
				Before: &api_internal.PlayerDataRecordState{Score: 1000000, ClearLamp: new("FAILED")},
				After: api_internal.PlayerDataRecordState{
					Score: 1005000, ClearLamp: new("FAILED"), ComboLamp: new("full combo"),
				},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubPlayerDataRepositoryForApplyScoresTest{
				overpowerStats:  &repository.OverpowerTargetStats{},
				fullBefore:      tt.fullBefore,
				worldsendBefore: tt.worldBefore,
			}
			uc := &playerDataUsecase{playerDataRepo: repo, playerRecRepo: &stubPlayerRecordRepositoryForApplyScoresTest{}, worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{}}

			// When
			counts, skipped, changes, _, _, err := uc.applyScores(context.Background(), nil, 77, tt.payload, newApplyScoresTestMasters(), time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC), service.PlayerRecordStatisticsSnapshot{})

			// Then
			require.NoError(t, err)
			assert.Empty(t, skipped)
			assert.Equal(t, tt.wantCounts, counts)
			if tt.wantChanges == nil {
				assert.Empty(t, changes)
			} else {
				assert.Equal(t, tt.wantChanges, changes)
			}
			uniqueChartIDs := map[int]struct{}{}
			for _, r := range append(repo.savedInput.FullRecordsToInsert, repo.savedInput.FullRecordsToUpdate...) {
				uniqueChartIDs[r.ChartID] = struct{}{}
			}
			assert.Len(t, uniqueChartIDs, len(repo.savedInput.FullRecordsToInsert)+len(repo.savedInput.FullRecordsToUpdate))
		})
	}
}

func TestFullRecordDisplayKeys_難易度マスタ欠損時は難易度IDをDiffにする(t *testing.T) {
	// Given
	masters := &playerDataMaster{
		chartsByID: map[int]entity.PlayerDataChart{
			101: {ID: 101, SongID: 1, DifficultyID: 99},
		},
	}
	lookup := recordDisplayLookup{
		songsByID:        map[int]string{1: "idx-1"},
		difficultiesByID: map[int]string{},
	}

	// When
	idx, diff := fullRecordDisplayKeys(context.Background(), 101, masters, lookup)

	// Then
	assert.Equal(t, "idx-1", idx)
	assert.Equal(t, "99", diff)
}

func TestPlayerDataRecordState_ランプ未設定をnilで保持する(t *testing.T) {
	// Given
	dto := playerRecordStateDTO(context.Background(), repository.PlayerRecordState{
		Score:       1000000,
		ClearLampID: 1,
		ComboLampID: 1,
		FullChainID: 1,
	}, newLampNameLookup(newApplyScoresTestMasters()))

	// When
	encoded, err := json.Marshal(dto)

	// Then
	require.NoError(t, err)
	assert.JSONEq(t, `{"Score":1000000,"ClearLamp":"FAILED","ComboLamp":null,"FullChain":null,"IsClear":null}`, string(encoded))
}

func TestPlayerDataRecordChange_newではBeforeがnilになる(t *testing.T) {
	// Given
	change := api_internal.PlayerDataRecordChange{
		RecordType: "standard",
		ChangeType: "new",
		Idx:        "full-song",
		Diff:       "MASTER",
		After: api_internal.PlayerDataRecordState{
			Score:     1000000,
			ClearLamp: new("FAILED"),
		},
	}

	// When
	encoded, err := json.Marshal(change)

	// Then
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"Before":null`)
	assert.Contains(t, string(encoded), `"ComboLamp":null`)
}

func TestBuildPlayerDataStatisticsDiff_登録前後の差分を集計する(t *testing.T) {
	// Given
	before := service.PlayerRecordStatisticsSnapshot{
		Overall: service.PlayerRecordStatistics{TotalHighScore: 2000000, Achievements: service.RecordAchievementStatistics{FC: 2, SS: 2, SPlus: 3, S: 4}},
		ByDifficulty: map[string]service.PlayerRecordStatistics{
			"MASTER": {TotalHighScore: 2000000, Achievements: service.RecordAchievementStatistics{FC: 2, SS: 2}},
			"WE":     {TotalHighScore: 990000, Achievements: service.RecordAchievementStatistics{FC: 1, SPlus: 1, S: 1}},
		},
	}
	after := service.PlayerRecordStatisticsSnapshot{
		Overall: service.PlayerRecordStatistics{TotalHighScore: 1010000, Achievements: service.RecordAchievementStatistics{AJ: 1, FC: 1, MAX: 1, SS: 1, SPlus: 2, S: 3}},
		ByDifficulty: map[string]service.PlayerRecordStatistics{
			"MASTER": {TotalHighScore: 1010000, Achievements: service.RecordAchievementStatistics{AJ: 1, FC: 1, MAX: 1, SS: 1}},
			"WE":     {TotalHighScore: 1009000, Achievements: service.RecordAchievementStatistics{FC: 1, SSSPlus: 1, SPlus: 1, S: 1}},
		},
	}

	// When
	statistics := buildPlayerDataStatisticsDiff(before, after)

	// Then
	assert.Equal(t, api_internal.PlayerDataInt64Diff{Before: 2000000, After: 1010000, Delta: -990000}, statistics.Overall.TotalHighScore)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 2, After: 1, Delta: -1}, statistics.Overall.RecordStatistics.FC)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 3, After: 2, Delta: -1}, statistics.Overall.RecordStatistics.SPlus)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 4, After: 3, Delta: -1}, statistics.Overall.RecordStatistics.S)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 0, After: 1, Delta: 1}, statistics.ByDifficulty["MASTER"].RecordStatistics.AJ)
	assert.Equal(t, api_internal.PlayerDataInt64Diff{Before: 990000, After: 1009000, Delta: 19000}, statistics.ByDifficulty["WE"].TotalHighScore)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 0, After: 1, Delta: 1}, statistics.ByDifficulty["WE"].RecordStatistics.SSSPlus)
	assert.Len(t, statistics.ByDifficulty, 6)
}

func TestBuildPlayerDataStatisticsDiff_ランプ別件数の差分を集計する(t *testing.T) {
	// Given
	before := service.PlayerRecordStatisticsSnapshot{
		Overall: service.PlayerRecordStatistics{Achievements: service.RecordAchievementStatistics{
			LampAchievements: service.LampAchievements{FCHPlatinum: 1, Hard: 3, Brave: 2, Absolute: 1},
		}},
	}
	after := service.PlayerRecordStatisticsSnapshot{
		Overall: service.PlayerRecordStatistics{Achievements: service.RecordAchievementStatistics{
			LampAchievements: service.LampAchievements{FCHPlatinum: 2, FCHRainbow: 1, Hard: 3, Brave: 3, Absolute: 1, Catastrophy: 1},
		}},
	}

	// When
	statistics := buildPlayerDataStatisticsDiff(before, after)

	// Then
	got := statistics.Overall.RecordStatistics
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 1, After: 2, Delta: 1}, got.FCHPlatinum)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 0, After: 1, Delta: 1}, got.FCHRainbow)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 3, After: 3, Delta: 0}, got.Hard)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 2, After: 3, Delta: 1}, got.Brave)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 1, After: 1, Delta: 0}, got.Absolute)
	assert.Equal(t, api_internal.PlayerDataIntDiff{Before: 0, After: 1, Delta: 1}, got.Catastrophy)
}

func TestPlayerDataResult_changesとskippedRecordsは空スライスで返す(t *testing.T) {
	// Given
	result := api_internal.PlayerDataResult{
		PlayerID:       42,
		AppVersion:     "0.0.1a",
		ImportedAt:     time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC),
		Changes:        []api_internal.PlayerDataRecordChange{},
		SkippedRecords: []api_internal.SkippedRecord{},
	}

	// When
	encoded, err := json.Marshal(result)

	// Then
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"Changes":[]`)
	assert.Contains(t, string(encoded), `"SkippedRecords":[]`)
}

func TestPlayerDataStatistics_固定5難易度とWORLDSENDと全差分フィールドを保持する(t *testing.T) {
	// Given
	statistics := buildPlayerDataStatisticsDiff(
		service.PlayerRecordStatisticsSnapshot{},
		service.PlayerRecordStatisticsSnapshot{},
	)

	// When
	encoded, err := json.Marshal(statistics)

	// Then
	require.NoError(t, err)
	for _, difficulty := range service.PlayerRecordStatisticsGroupNames() {
		assert.Contains(t, string(encoded), `"`+difficulty+`"`)
	}
	assert.Contains(t, string(encoded), `"TotalHighScore":{"Before":0,"After":0,"Delta":0}`)
	assert.Contains(t, string(encoded), `"RecordStatistics":{"AJ":`)
	assert.Contains(t, string(encoded), `"SPlus":{"Before":0,"After":0,"Delta":0}`)
	assert.Contains(t, string(encoded), `"S":{"Before":0,"After":0,"Delta":0}`)
	assert.NotContains(t, string(encoded), `"LampCounts"`)
}

func TestPlayerRecordStateDTO_マスタ欠損時はランプ名をnullで返す(t *testing.T) {
	// Given
	lookup := newLampNameLookup(newApplyScoresTestMasters())

	// When
	dto := playerRecordStateDTO(context.Background(), repository.PlayerRecordState{
		Score:       1000000,
		ClearLampID: 99,
		ComboLampID: 1,
		FullChainID: 1,
	}, lookup)

	// Then
	assert.Equal(t, 1000000, dto.Score)
	assert.Nil(t, dto.ClearLamp)
	assert.Nil(t, dto.ComboLamp)
	assert.Nil(t, dto.FullChain)
}

func TestWorldsendRecordDisplayKeys_楽曲マスタ欠損時は楽曲IDをIdxにする(t *testing.T) {
	// Given
	lookup := recordDisplayLookup{
		songsByID: map[int]string{},
		worldsendByChartID: map[int]entity.PlayerDataWorldsendChart{
			201: {ID: 201, SongID: 2},
		},
	}

	// When
	idx, diff := worldsendRecordDisplayKeys(201, lookup)

	// Then
	assert.Equal(t, "2", idx)
	assert.Equal(t, "WE", diff)
}

func TestPlayerRecordMeaningfullyChanged_DB更新条件と同じ対象だけを比較する(t *testing.T) {
	base := repository.PlayerRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, SlotID: 1, SlotOrder: new(1), UpdatedAt: time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC)}
	tests := []struct {
		name  string
		after repository.PlayerRecordState
		want  bool
	}{
		{name: "score差分あり", after: repository.PlayerRecordState{Score: 1000001, ClearLampID: 1, ComboLampID: 1, FullChainID: 1}, want: true},
		{name: "clear lamp差分あり", after: repository.PlayerRecordState{Score: 1000000, ClearLampID: 2, ComboLampID: 1, FullChainID: 1}, want: true},
		{name: "combo lamp差分あり", after: repository.PlayerRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 2, FullChainID: 1}, want: true},
		{name: "full chain差分あり", after: repository.PlayerRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 2}, want: true},
		{name: "slot差分のみ", after: repository.PlayerRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, SlotID: 2}, want: false},
		{name: "updated_at差分のみ", after: repository.PlayerRecordState{Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, UpdatedAt: base.UpdatedAt.Add(time.Hour)}, want: false},
		{name: "全値同一", after: base, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, playerRecordMeaningfullyChanged(base, tt.after))
		})
	}
}

func TestSortAndLimitRecordChanges_idx数値順で並べ最大100件に制限する(t *testing.T) {
	// Given
	changes := make([]api_internal.PlayerDataRecordChange, 0, 103)
	for i := 102; i >= 1; i-- {
		changes = append(changes, api_internal.PlayerDataRecordChange{
			RecordType: "standard",
			ChangeType: "updated",
			Idx:        strconv.Itoa(i),
			Diff:       "MASTER",
		})
	}
	changes = append(changes,
		api_internal.PlayerDataRecordChange{RecordType: "worldsend", ChangeType: "new", Idx: "2", Diff: "WE"},
		api_internal.PlayerDataRecordChange{RecordType: "standard", ChangeType: "new", Idx: "not-number", Diff: "MASTER"},
	)

	// When
	limited := sortAndLimitRecordChanges(changes)

	// Then
	require.Len(t, limited, 100)
	assert.Equal(t, "1", limited[0].Idx)
	assert.Equal(t, "2", limited[1].Idx)
	assert.Equal(t, "MASTER", limited[1].Diff)
	assert.Equal(t, "2", limited[2].Idx)
	assert.Equal(t, "WE", limited[2].Diff)
	assert.Equal(t, "99", limited[99].Idx)
}

func TestSortAndLimitRecordChanges_同一楽曲内は難易度順で並べる(t *testing.T) {
	tests := []struct {
		name      string
		input     []string
		wantDiffs []string
	}{
		{
			name:      "通常難易度は辞書順ではなくBASICからULTIMAの順で並ぶ",
			input:     []string{"ULTIMA", "EXPERT", "ADVANCED", "MASTER", "BASIC"},
			wantDiffs: []string{"BASIC", "ADVANCED", "EXPERT", "MASTER", "ULTIMA"},
		},
		{
			name:      "定義外の難易度は既知の難易度の後ろに文字列昇順で並ぶ",
			input:     []string{"9", "ADVANCED", "2", "BASIC", "WE"},
			wantDiffs: []string{"BASIC", "ADVANCED", "WE", "2", "9"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			changes := make([]api_internal.PlayerDataRecordChange, 0, len(tt.input))
			for _, diff := range tt.input {
				changes = append(changes, api_internal.PlayerDataRecordChange{
					RecordType: "standard",
					ChangeType: "updated",
					Idx:        "10",
					Diff:       diff,
				})
			}

			// When
			sorted := sortAndLimitRecordChanges(changes)

			// Then
			gotDiffs := make([]string, 0, len(sorted))
			for _, change := range sorted {
				gotDiffs = append(gotDiffs, change.Diff)
			}
			assert.Equal(t, tt.wantDiffs, gotDiffs)
		})
	}
}

// stubScoreHistoryRepositoryForApplyScoresTest は履歴の保存と上限整理の呼び出しを記録します。
// BulkInsertへ渡る行の中身とPruneへ渡る譜面IDを確かめるための差し替えです。
type stubScoreHistoryRepositoryForApplyScoresTest struct {
	standardRows           []repository.PlayerRecordHistory
	worldsendRows          []repository.PlayerWorldsendRecordHistory
	pruneStandardPlayer    int
	pruneStandardChartIDs  []int
	pruneWorldsendPlayer   int
	pruneWorldsendChartIDs []int
	courseRows             []repository.PlayerCourseRecordHistory
	pruneCoursePlayer      int
	pruneCourseIDs         []int
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) BulkInsertStandard(_ context.Context, _ repository.Executor, rows []repository.PlayerRecordHistory) error {
	s.standardRows = append([]repository.PlayerRecordHistory{}, rows...)
	return nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) BulkInsertWorldsend(_ context.Context, _ repository.Executor, rows []repository.PlayerWorldsendRecordHistory) error {
	s.worldsendRows = append([]repository.PlayerWorldsendRecordHistory{}, rows...)
	return nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) PruneStandardOverLimit(_ context.Context, _ repository.Executor, playerID int, chartIDs []int) error {
	s.pruneStandardPlayer = playerID
	s.pruneStandardChartIDs = append([]int{}, chartIDs...)
	return nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) PruneWorldsendOverLimit(_ context.Context, _ repository.Executor, playerID int, chartIDs []int) error {
	s.pruneWorldsendPlayer = playerID
	s.pruneWorldsendChartIDs = append([]int{}, chartIDs...)
	return nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) BulkInsertCourse(_ context.Context, _ repository.Executor, rows []repository.PlayerCourseRecordHistory) error {
	s.courseRows = append([]repository.PlayerCourseRecordHistory{}, rows...)
	return nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) PruneCourseOverLimit(_ context.Context, _ repository.Executor, playerID int, courseIDs []int) error {
	s.pruneCoursePlayer = playerID
	s.pruneCourseIDs = append([]int{}, courseIDs...)
	return nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) FindCourseTimeline(_ context.Context, _, _ int) ([]entity.CourseScoreHistoryEntry, error) {
	return nil, nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) FindStandardTimeline(_ context.Context, _, _ int) ([]entity.ScoreHistoryEntry, error) {
	return nil, nil
}

func (s *stubScoreHistoryRepositoryForApplyScoresTest) FindWorldsendTimeline(_ context.Context, _, _ int) ([]entity.ScoreHistoryEntry, error) {
	return nil, nil
}

// newApplyScoresHistoryTestMasters は履歴の有無を確かめるための譜面を足したマスタを返します。
// 新規・更新・変化なし・対象外難易度を同じマスタで扱えるよう、MASTERとBASICの譜面を用意します。
func newApplyScoresHistoryTestMasters() *playerDataMaster {
	masters := newApplyScoresTestMasters()
	masters.Difficulties["BASIC"] = mastervo.ChartDifficulty{ID: 1, Name: "BASIC", SortOrder: 1}
	masters.DifficultyNamesByID = map[int]string{1: "BASIC", 4: "MASTER"}
	masters.songs["basic-song"] = entity.PlayerDataSong{ID: 3, OfficialIdx: "basic-song", Title: "Basic Song"}
	masters.songs["new-song"] = entity.PlayerDataSong{ID: 4, OfficialIdx: "new-song", Title: "New Song"}
	masters.songs["world-new"] = entity.PlayerDataSong{ID: 5, OfficialIdx: "world-new", Title: "World New"}
	masters.chartsByKey["3:1"] = entity.PlayerDataChart{ID: 102, SongID: 3, DifficultyID: 1, Const: chartconstant.ChartConstant(9.0)}
	masters.chartsByKey["4:4"] = entity.PlayerDataChart{ID: 103, SongID: 4, DifficultyID: 4, Const: chartconstant.ChartConstant(14.0)}
	masters.chartsByID[102] = masters.chartsByKey["3:1"]
	masters.chartsByID[103] = masters.chartsByKey["4:4"]
	masters.worldsendBySongID[5] = entity.PlayerDataWorldsendChart{ID: 202, SongID: 5}
	return masters
}

func TestApplyScores_履歴保存の対象だけ更新前の値で残し上限整理へ渡す(t *testing.T) {
	// 更新前の固定時刻と更新後の固定時刻を使い、履歴行が更新前の状態を持つことを確かめます。
	beforeTime := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		// Given: 保存前の記録と今回送る1件
		fullBefore  map[int]repository.PlayerRecordState
		worldBefore map[int]repository.WorldsendRecordState
		standard    []PlayerDataScoreEntry
		worldsend   []PlayerDataScoreEntry
		// Then: 履歴に残る行（更新前の値）と上限整理へ渡る譜面ID（仕様で定められた固定値）
		wantStandard       []repository.PlayerRecordHistory
		wantWorldsend      []repository.PlayerWorldsendRecordHistory
		wantPruneStandard  []int
		wantPruneWorldsend []int
	}{
		{
			name: "更新されたMASTERは更新前のスコアで履歴を保存する",
			fullBefore: map[int]repository.PlayerRecordState{
				101: {Score: 1000000, ClearLampID: 2, ComboLampID: 1, FullChainID: 1, SlotID: 1, UpdatedAt: beforeTime},
			},
			standard: []PlayerDataScoreEntry{{Idx: "full-song", Diff: "MAS", Score: 1005000, ClearLamp: new("clear")}},
			wantStandard: []repository.PlayerRecordHistory{
				{PlayerID: 77, ChartID: 101, State: repository.PlayerRecordState{Score: 1000000, ClearLampID: 2, ComboLampID: 1, FullChainID: 1, SlotID: 1, UpdatedAt: beforeTime}},
			},
			wantPruneStandard: []int{101},
		},
		{
			name:     "新規のMASTERは履歴を作らない",
			standard: []PlayerDataScoreEntry{{Idx: "new-song", Diff: "MAS", Score: 1000000}},
		},
		{
			name: "変化の無いMASTERは履歴を作らない",
			fullBefore: map[int]repository.PlayerRecordState{
				101: {Score: 1000000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, SlotID: 1, UpdatedAt: beforeTime},
			},
			standard: []PlayerDataScoreEntry{{Idx: "full-song", Diff: "MAS", Score: 1000000}},
		},
		{
			name: "更新されてもBASICは履歴を作らない",
			fullBefore: map[int]repository.PlayerRecordState{
				102: {Score: 900000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, SlotID: 1, UpdatedAt: beforeTime},
			},
			standard: []PlayerDataScoreEntry{{Idx: "basic-song", Diff: "BAS", Score: 950000}},
		},
		{
			name: "更新されたWORLDSENDは更新前のスコアで履歴を保存する",
			worldBefore: map[int]repository.WorldsendRecordState{
				201: {Score: 990000, ClearLampID: 2, ComboLampID: 1, FullChainID: 1, UpdatedAt: beforeTime},
			},
			worldsend: []PlayerDataScoreEntry{{Idx: "world-song", Score: 995000, ClearLamp: new("clear")}},
			wantWorldsend: []repository.PlayerWorldsendRecordHistory{
				{PlayerID: 77, WorldsendChartID: 201, State: repository.WorldsendRecordState{Score: 990000, ClearLampID: 2, ComboLampID: 1, FullChainID: 1, UpdatedAt: beforeTime}},
			},
			wantPruneWorldsend: []int{201},
		},
		{
			name:      "新規のWORLDSENDは履歴を作らない",
			worldsend: []PlayerDataScoreEntry{{Idx: "world-new", Score: 990000}},
		},
		{
			name: "変化の無いWORLDSENDは履歴を作らない",
			worldBefore: map[int]repository.WorldsendRecordState{
				201: {Score: 990000, ClearLampID: 1, ComboLampID: 1, FullChainID: 1, UpdatedAt: beforeTime},
			},
			worldsend: []PlayerDataScoreEntry{{Idx: "world-song", Score: 990000}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			repo := &stubPlayerDataRepositoryForApplyScoresTest{
				overpowerStats:  &repository.OverpowerTargetStats{},
				fullBefore:      tt.fullBefore,
				worldsendBefore: tt.worldBefore,
			}
			historyRepo := &stubScoreHistoryRepositoryForApplyScoresTest{}
			uc := &playerDataUsecase{
				playerDataRepo:   repo,
				playerRecRepo:    &stubPlayerRecordRepositoryForApplyScoresTest{},
				worldsendRecRepo: &stubWorldsendRecordRepositoryForApplyScoresTest{},
				scoreHistoryRepo: historyRepo,
			}
			payload := PlayerDataScorePayload{Standard: tt.standard, Worldsend: tt.worldsend}

			// When
			_, _, _, _, _, err := uc.applyScores(context.Background(), nil, 77, payload, newApplyScoresHistoryTestMasters(), updatedAt, service.PlayerRecordStatisticsSnapshot{})

			// Then
			require.NoError(t, err)
			// 期待値が空の行では、保存にも上限整理にも何も渡らないこと（nilと空を区別しない）を確かめる。
			assert.ElementsMatch(t, tt.wantStandard, historyRepo.standardRows)
			assert.ElementsMatch(t, tt.wantWorldsend, historyRepo.worldsendRows)
			assert.Equal(t, 77, historyRepo.pruneStandardPlayer)
			assert.Equal(t, 77, historyRepo.pruneWorldsendPlayer)
			assert.ElementsMatch(t, tt.wantPruneStandard, historyRepo.pruneStandardChartIDs)
			assert.ElementsMatch(t, tt.wantPruneWorldsend, historyRepo.pruneWorldsendChartIDs)
		})
	}
}
