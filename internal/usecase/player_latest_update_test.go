package usecase

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/info"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
	"github.com/chunisupport/chunisupport-api/internal/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildPlayerLatestUpdate_skippedRecordsを除外して登録結果を圧縮する(t *testing.T) {
	// Given
	importedAt := time.Date(2026, 7, 16, 2, 3, 4, 0, time.UTC)
	sourceUpdatedAt := importedAt.Add(-time.Minute)
	result := &playerdataresult.Result{
		PlayerID:   12,
		AppVersion: "1.2.3",
		ImportedAt: importedAt,
		Profile: playerdataresult.Profile{
			PlayerID: 12,
			Name:     "TEST",
			Level:    99,
		},
		Summary: playerdataresult.Summary{Name: "TEST", Level: 99},
		MetricDiffs: playerdataresult.MetricDiffs{
			Rating:           playerdataresult.Float64Diff{Before: new(16.42), After: new(16.45), Delta: new(0.03)},
			OverpowerValue:   playerdataresult.Float64Diff{Before: new(96120.123), After: new(96123.91), Delta: new(3.787)},
			OverpowerPercent: playerdataresult.Float64Diff{Before: new(76.26789), After: new(76.27011), Delta: new(0.00222)},
		},
		Counts: playerdataresult.Counts{FullRecordsActuallyChanged: 2, FullRecordsSkipped: 1},
		Changes: []playerdataresult.RecordChange{{
			RecordType: "standard",
			ChangeType: "updated",
			Idx:        "100",
			Diff:       "MASTER",
			After:      playerdataresult.RecordState{Score: 1000000},
		}},
		SkippedRecords: []playerdataresult.SkippedRecord{{RecordType: "standard", Reason: "unknown", Details: "secret"}},
	}

	// When
	update, err := buildPlayerLatestUpdate(result, sourceUpdatedAt, "body-hash")

	// Then
	require.NoError(t, err)
	assert.Equal(t, playerLatestUpdateSchemaVersion, update.SchemaVersion())
	assert.Equal(t, sourceUpdatedAt, update.SourceUpdatedAt())
	assert.Equal(t, importedAt, update.ImportedAt())

	raw, err := utils.GunzipBytes(update.ResultGzip(), 1024*1024)
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))
	assert.Equal(t, float64(playerLatestUpdateSchemaVersion), payload["schema_version"])
	assert.Equal(t, "1.2.3", payload["app_ver"])
	assert.Contains(t, payload, "profile")
	assert.Contains(t, payload, "summary")
	assert.Contains(t, payload, "metric_diffs")
	metricDiffs, ok := payload["metric_diffs"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, map[string]any{"before": 76.26789, "after": 76.27011, "delta": 0.00222}, metricDiffs["overpower_percent"])
	assert.Contains(t, payload, "statistics")
	assert.Contains(t, payload, "counts")
	assert.Contains(t, payload, "changes")
	assert.NotContains(t, payload, "skipped_records")
	assert.NotContains(t, string(raw), "secret")
}

func TestBuildPlayerLatestUpdate_ランプ別件数を保存する(t *testing.T) {
	// Given
	group := playerdataresult.StatisticsGroup{RecordStatistics: playerdataresult.RecordStatisticsDiff{
		FCHPlatinum: playerdataresult.IntDiff{Before: 1, After: 2, Delta: 1},
		FCHRainbow:  playerdataresult.IntDiff{Before: 0, After: 1, Delta: 1},
		Hard:        playerdataresult.IntDiff{Before: 5, After: 6, Delta: 1},
		Brave:       playerdataresult.IntDiff{Before: 4, After: 4, Delta: 0},
		Absolute:    playerdataresult.IntDiff{Before: 2, After: 3, Delta: 1},
		Catastrophy: playerdataresult.IntDiff{Before: 0, After: 0, Delta: 0},
	}}
	result := &playerdataresult.Result{
		PlayerID:   12,
		ImportedAt: time.Date(2026, 12, 10, 2, 3, 4, 0, time.UTC),
		Statistics: playerdataresult.Statistics{Overall: group, ByDifficulty: map[string]playerdataresult.StatisticsGroup{"MASTER": group}},
		Changes:    []playerdataresult.RecordChange{},
	}

	// When
	update, err := buildPlayerLatestUpdate(result, result.ImportedAt, "body-hash")

	// Then
	require.NoError(t, err)
	assert.Equal(t, 4, update.SchemaVersion())
	raw, err := utils.GunzipBytes(update.ResultGzip(), 1024*1024)
	require.NoError(t, err)
	var payload struct {
		Statistics struct {
			Overall struct {
				RecordStatistics map[string]map[string]int `json:"record_statistics"`
			} `json:"overall"`
			ByDifficulty map[string]struct {
				RecordStatistics map[string]map[string]int `json:"record_statistics"`
			} `json:"by_difficulty"`
		} `json:"statistics"`
	}
	require.NoError(t, json.Unmarshal(raw, &payload))
	expected := map[string]map[string]int{
		"fch_platinum": {"before": 1, "after": 2, "delta": 1},
		"fch_rainbow":  {"before": 0, "after": 1, "delta": 1},
		"hard":         {"before": 5, "after": 6, "delta": 1},
		"brave":        {"before": 4, "after": 4, "delta": 0},
		"absolute":     {"before": 2, "after": 3, "delta": 1},
		"catastrophy":  {"before": 0, "after": 0, "delta": 0},
	}
	for key, value := range expected {
		assert.Equal(t, value, payload.Statistics.Overall.RecordStatistics[key], key)
		assert.Equal(t, value, payload.Statistics.ByDifficulty["MASTER"].RecordStatistics[key], key)
	}
}

func TestBuildPlayerDataFloat64Diff_登録前後がある場合だけ差分を返す(t *testing.T) {
	tests := []struct {
		name   string
		before *float64
		after  *float64
		want   playerdataresult.Float64Diff
	}{
		{
			name:   "登録前後がある場合はdeltaを計算する",
			before: new(16.42),
			after:  new(16.45),
			want:   playerdataresult.Float64Diff{Before: new(16.42), After: new(16.45), Delta: new(0.03)},
		},
		{
			name:  "初回登録ではdeltaを返さない",
			after: new(16.45),
			want:  playerdataresult.Float64Diff{After: new(16.45)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got := buildPlayerDataFloat64Diff(tt.before, tt.after)

			// Then
			assert.Equal(t, tt.want.Before, got.Before)
			assert.Equal(t, tt.want.After, got.After)
			if tt.want.Delta == nil {
				assert.Nil(t, got.Delta)
			} else {
				require.NotNil(t, got.Delta)
				assert.InDelta(t, *tt.want.Delta, *got.Delta, 1e-9)
			}
		})
	}
}

func TestPlayerDataUsecase_GetLatestUpdate(t *testing.T) {
	// Given
	playerID := 12
	result := &playerdataresult.Result{
		PlayerID:   playerID,
		AppVersion: "1.2.3",
		ImportedAt: time.Date(2026, 7, 16, 2, 3, 4, 0, time.UTC),
		Changes:    []playerdataresult.RecordChange{},
	}
	update, err := buildPlayerLatestUpdate(result, result.ImportedAt.Add(-time.Minute), "body-hash")
	require.NoError(t, err)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}
	u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: repo}

	// When
	raw, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

	// Then
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))
	assert.Equal(t, float64(playerLatestUpdateSchemaVersion), payload["schema_version"])
	assert.Equal(t, "1.2.3", payload["app_ver"])
	assert.NotContains(t, payload, "skipped_records")
}

func TestPlayerDataUsecase_GetRecentUpdates_保存済み結果を配列で返す(t *testing.T) {
	// Given
	playerID := 12
	result := &playerdataresult.Result{
		PlayerID: playerID, AppVersion: "1.2.3", ImportedAt: time.Date(2026, 7, 16, 2, 3, 4, 0, time.UTC),
		Changes: []playerdataresult.RecordChange{},
	}
	update, err := buildPlayerLatestUpdate(result, result.ImportedAt.Add(-time.Minute), "body-hash")
	require.NoError(t, err)
	u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}}

	// When
	results, err := u.GetRecentUpdates(context.Background(), &entity.User{PlayerID: &playerID})

	// Then
	require.NoError(t, err)
	require.Len(t, results, 1)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(results[0], &payload))
	assert.Equal(t, "1.2.3", payload["app_ver"])
	assert.NotContains(t, payload, "skipped_records")
}

func TestPlayerDataUsecase_GetLatestUpdate_schema1の保存結果も返す(t *testing.T) {
	// Given
	playerID := 12
	result := &playerdataresult.Result{
		PlayerID:   playerID,
		AppVersion: "1.2.3",
		ImportedAt: time.Date(2026, 7, 16, 2, 3, 4, 0, time.UTC),
		Changes:    []playerdataresult.RecordChange{},
	}
	payload := playerLatestUpdatePayload(result)
	payload["schema_version"] = info.PlayerLatestUpdateMinSupportedSchemaVersion
	delete(payload, "metric_diffs")
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	compressed, err := utils.GzipBytes(raw)
	require.NoError(t, err)
	update, err := entity.NewPlayerLatestUpdate(
		playerID,
		info.PlayerLatestUpdateMinSupportedSchemaVersion,
		compressed,
		result.ImportedAt.Add(-time.Minute),
		result.ImportedAt,
		"body-hash",
	)
	require.NoError(t, err)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}
	u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: repo}

	// When
	got, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

	// Then
	require.NoError(t, err)
	var gotPayload map[string]any
	require.NoError(t, json.Unmarshal(got, &gotPayload))
	assert.Equal(t, float64(info.PlayerLatestUpdateMinSupportedSchemaVersion), gotPayload["schema_version"])
	assert.NotContains(t, gotPayload, "metric_diffs")
}

func TestPlayerDataUsecase_GetLatestUpdate_未連携と未保存を区別する(t *testing.T) {
	playerID := 12
	tests := []struct {
		name    string
		user    *entity.User
		repoErr error
		wantErr error
	}{
		{name: "プレイヤー未連携", user: &entity.User{}, wantErr: ErrPlayerNotLinked},
		{name: "最新結果未保存", user: &entity.User{PlayerID: &playerID}, repoErr: repository.ErrPlayerLatestUpdateNotFound, wantErr: ErrPlayerLatestUpdateNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdateErr: tt.repoErr}}

			// When
			_, err := u.GetLatestUpdate(context.Background(), tt.user)

			// Then
			assert.True(t, errors.Is(err, tt.wantErr))
		})
	}
}

func TestPlayerDataUsecase_GetLatestUpdate_不正な保存内容は内部エラーにする(t *testing.T) {
	playerID := 12
	validResult := &playerdataresult.Result{
		PlayerID:   playerID,
		AppVersion: "1.0.0",
		ImportedAt: time.Now().UTC(),
		Changes:    []playerdataresult.RecordChange{},
	}
	validUpdate, err := buildPlayerLatestUpdate(validResult, time.Now().UTC(), "hash")
	require.NoError(t, err)
	missingMetricPayload := playerLatestUpdatePayload(validResult)
	delete(missingMetricPayload, "metric_diffs")
	missingMetricRaw, err := json.Marshal(missingMetricPayload)
	require.NoError(t, err)
	missingMetricGzip, err := utils.GzipBytes(missingMetricRaw)
	require.NoError(t, err)
	missingMetricUpdate, err := entity.NewPlayerLatestUpdate(
		playerID,
		playerLatestUpdateSchemaVersion,
		missingMetricGzip,
		time.Now().UTC(),
		time.Now().UTC(),
		"missing-metric-hash",
	)
	require.NoError(t, err)
	missingFieldGzip, err := utils.GzipBytes([]byte(`{"schema_version":1}`))
	require.NoError(t, err)
	mismatchResult := *validResult
	mismatchResult.PlayerID = playerID + 1
	mismatchUpdate, err := buildPlayerLatestUpdate(&mismatchResult, time.Now().UTC(), "other-hash")
	require.NoError(t, err)
	mismatchPlayerUpdate, err := entity.NewPlayerLatestUpdate(playerID, playerLatestUpdateSchemaVersion, mismatchUpdate.ResultGzip(), mismatchUpdate.SourceUpdatedAt(), mismatchUpdate.ImportedAt(), mismatchUpdate.BodyHash())
	require.NoError(t, err)
	schemaMismatchUpdate, err := entity.NewPlayerLatestUpdate(playerID, playerLatestUpdateSchemaVersion+1, validUpdate.ResultGzip(), validUpdate.SourceUpdatedAt(), validUpdate.ImportedAt(), validUpdate.BodyHash())
	require.NoError(t, err)
	missingFieldUpdate, err := entity.NewPlayerLatestUpdate(playerID, playerLatestUpdateSchemaVersion, missingFieldGzip, time.Now().UTC(), time.Now().UTC(), "missing-hash")
	require.NoError(t, err)
	brokenGzipUpdate, err := entity.NewPlayerLatestUpdate(playerID, playerLatestUpdateSchemaVersion, []byte("broken-gzip"), time.Now().UTC(), time.Now().UTC(), "broken-hash")
	require.NoError(t, err)

	tests := []struct {
		name   string
		update *entity.PlayerLatestUpdate
	}{
		{name: "gzipが壊れている", update: brokenGzipUpdate},
		{name: "必須フィールドがない", update: missingFieldUpdate},
		{name: "schema 3でメトリクス差分がない", update: missingMetricUpdate},
		{name: "DBとJSONのスキーマが一致しない", update: schemaMismatchUpdate},
		{name: "DBとJSONのプレイヤーIDが一致しない", update: mismatchPlayerUpdate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: tt.update}}

			// When
			_, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

			// Then
			assert.True(t, errors.Is(err, ErrInternalError))
		})
	}
}

func TestBuildPlayerDataOverpowerPercentDiff_更新前OP値を同一分母で割合へ変換する(t *testing.T) {
	tests := []struct {
		name              string
		beforeValue       *float64
		afterPercent      *float64
		maxOverpowerTotal float64
		wantBefore        *float64
		wantDelta         *float64
	}{
		{
			name:              "増加時は小数点以下5桁のポイント差を返す",
			beforeValue:       new(float64(2)),
			afterPercent:      new(66.679),
			maxOverpowerTotal: 3,
			wantBefore:        new(66.66666),
			wantDelta:         new(0.01234),
		},
		{
			name:              "減少時は負のポイント差を返す",
			beforeValue:       new(float64(2)),
			afterPercent:      new(66.65432),
			maxOverpowerTotal: 3,
			wantBefore:        new(66.66666),
			wantDelta:         new(-0.01234),
		},
		{
			name:              "初回登録ではbeforeとdeltaを返さない",
			afterPercent:      new(66.679),
			maxOverpowerTotal: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got := buildPlayerDataOverpowerPercentDiff(tt.beforeValue, tt.afterPercent, tt.maxOverpowerTotal)

			// Then
			assert.Equal(t, tt.wantBefore, got.Before)
			assert.Equal(t, tt.afterPercent, got.After)
			if tt.wantDelta == nil {
				assert.Nil(t, got.Delta)
				return
			}
			require.NotNil(t, got.Delta)
			assert.InDelta(t, *tt.wantDelta, *got.Delta, 1e-9)
		})
	}
}

func TestPlayerDataUsecase_GetLatestUpdate_schema2の保存結果も返す(t *testing.T) {
	// Given
	playerID := 12
	result := &playerdataresult.Result{
		PlayerID:   playerID,
		AppVersion: "1.2.3",
		ImportedAt: time.Date(2026, 7, 16, 2, 3, 4, 0, time.UTC),
		Changes:    []playerdataresult.RecordChange{},
	}
	payload := playerLatestUpdatePayload(result)
	payload["schema_version"] = info.PlayerLatestUpdateMetricDiffSchemaVersion
	metricDiffs, ok := payload["metric_diffs"].(map[string]any)
	require.True(t, ok)
	delete(metricDiffs, "overpower_percent")
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	compressed, err := utils.GzipBytes(raw)
	require.NoError(t, err)
	update, err := entity.NewPlayerLatestUpdate(
		playerID,
		info.PlayerLatestUpdateMetricDiffSchemaVersion,
		compressed,
		result.ImportedAt.Add(-time.Minute),
		result.ImportedAt,
		"body-hash",
	)
	require.NoError(t, err)
	repo := &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}
	u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: repo}

	// When
	got, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

	// Then
	require.NoError(t, err)
	var gotPayload map[string]any
	require.NoError(t, json.Unmarshal(got, &gotPayload))
	assert.Equal(t, float64(info.PlayerLatestUpdateMetricDiffSchemaVersion), gotPayload["schema_version"])
	gotMetricDiffs, ok := gotPayload["metric_diffs"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, gotMetricDiffs, "overpower_percent")
}

func TestPlayerDataUsecase_GetLatestUpdate_schema3のOP割合差分形式を検証する(t *testing.T) {
	playerID := 12
	validResult := &playerdataresult.Result{
		PlayerID:   playerID,
		AppVersion: "1.0.0",
		ImportedAt: time.Now().UTC(),
		Changes:    []playerdataresult.RecordChange{},
	}
	tests := []struct {
		name        string
		value       any
		deleteField bool
	}{
		{name: "overpower_percentがない", deleteField: true},
		{name: "overpower_percentがnull", value: nil},
		{name: "overpower_percentがobjectではない", value: "invalid"},
		{name: "overpower_percentの必須項目がない", value: map[string]any{"before": nil}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			payload := playerLatestUpdatePayload(validResult)
			metricDiffs, ok := payload["metric_diffs"].(map[string]any)
			require.True(t, ok)
			if tt.deleteField {
				delete(metricDiffs, "overpower_percent")
			} else {
				metricDiffs["overpower_percent"] = tt.value
			}
			raw, err := json.Marshal(payload)
			require.NoError(t, err)
			compressed, err := utils.GzipBytes(raw)
			require.NoError(t, err)
			update, err := entity.NewPlayerLatestUpdate(
				playerID,
				playerLatestUpdateSchemaVersion,
				compressed,
				time.Now().UTC(),
				time.Now().UTC(),
				"body-hash",
			)
			require.NoError(t, err)
			u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}}

			// When
			_, err = u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

			// Then
			assert.True(t, errors.Is(err, ErrInternalError))
		})
	}
}

func TestPlayerDataUsecase_GetLatestUpdate_gzip破損時は原因エラーを保持する(t *testing.T) {
	// Given
	playerID := 12
	brokenGzipUpdate, err := entity.NewPlayerLatestUpdate(playerID, playerLatestUpdateSchemaVersion, []byte("broken-gzip"), time.Now().UTC(), time.Now().UTC(), "broken-hash")
	require.NoError(t, err)
	u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: brokenGzipUpdate}}

	// When
	_, err = u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

	// Then
	assert.ErrorIs(t, err, ErrInternalError)
	assert.ErrorIs(t, err, gzip.ErrHeader)
}

// stubProfileMasterProvider は保存済み結果のマスタIDを名称へ解決するためのマスタを返します。
type stubProfileMasterProvider struct{}

func (stubProfileMasterProvider) PlayerDataMasters() *masterdata.PlayerDataMasters {
	return &masterdata.PlayerDataMasters{
		ClassEmblems:     map[string]master.ClassEmblem{"MEDAL_V": {ID: 5, Name: "MEDAL_V"}},
		ClassEmblemBases: map[string]master.ClassEmblemBase{"BASE_IV": {ID: 4, Name: "BASE_IV"}},
		Possessions: map[string]master.Possession{
			"normal": {ID: 1, Name: "normal"},
			"gold":   {ID: 3, Name: "gold"},
		},
	}
}

func TestPlayerDataUsecase_GetLatestUpdate_保存済み結果のDB内部IDを公開しない(t *testing.T) {
	playerID := 12
	classEmblemID := 5
	classEmblemBaseID := 4
	tests := []struct {
		name string
		// Given: 保存済みプロフィールの加工
		editProfile func(profile map[string]any)
		// Then: 公開されるプロフィールのマスタ名
		wantClassEmblem     any
		wantClassEmblemBase any
		wantPossession      string
	}{
		{
			name:                "マスタIDを名称へ変換する",
			editProfile:         func(map[string]any) {},
			wantClassEmblem:     "MEDAL_V",
			wantClassEmblemBase: "BASE_IV",
			wantPossession:      "gold",
		},
		{
			name: "possession_idを持たない旧形式はnormalとして返す",
			editProfile: func(profile map[string]any) {
				profile["class_emblem_id"] = nil
				profile["class_emblem_base_id"] = nil
				delete(profile, "possession_id")
			},
			wantClassEmblem:     nil,
			wantClassEmblemBase: nil,
			wantPossession:      "normal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			result := &playerdataresult.Result{
				PlayerID: playerID, AppVersion: "1.2.3", ImportedAt: time.Date(2026, 7, 16, 2, 3, 4, 0, time.UTC),
				Profile: playerdataresult.Profile{
					PlayerID: playerID, Name: "TEST", ClassEmblemID: &classEmblemID, ClassEmblemBaseID: &classEmblemBaseID, PossessionID: 3,
				},
				Changes: []playerdataresult.RecordChange{},
			}
			payload := playerLatestUpdatePayload(result)
			profile, ok := payload["profile"].(map[string]any)
			require.True(t, ok)
			tt.editProfile(profile)
			raw, err := json.Marshal(payload)
			require.NoError(t, err)
			compressed, err := utils.GzipBytes(raw)
			require.NoError(t, err)
			update, err := entity.NewPlayerLatestUpdate(playerID, playerLatestUpdateSchemaVersion, compressed, result.ImportedAt, result.ImportedAt, "body-hash")
			require.NoError(t, err)
			u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}}

			// When
			got, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

			// Then
			require.NoError(t, err)
			var gotPayload map[string]any
			require.NoError(t, json.Unmarshal(got, &gotPayload))
			assert.NotContains(t, gotPayload, "player_id")
			gotProfile, ok := gotPayload["profile"].(map[string]any)
			require.True(t, ok)
			for _, key := range []string{"player_id", "class_emblem_id", "class_emblem_base_id", "possession_id"} {
				assert.NotContains(t, gotProfile, key)
			}
			assert.Equal(t, "TEST", gotProfile["name"])
			assert.Equal(t, tt.wantClassEmblem, gotProfile["class_emblem"])
			assert.Equal(t, tt.wantClassEmblemBase, gotProfile["class_emblem_base"])
			assert.Equal(t, tt.wantPossession, gotProfile["possession"])
		})
	}
}

func TestPlayerDataUsecase_GetLatestUpdate_schema3以前はchangesからランプ別件数の増減を補う(t *testing.T) {
	playerID := 12
	changes := []playerdataresult.RecordChange{
		{
			RecordType: "standard", ChangeType: "new", Idx: "1", Diff: "MASTER",
			After: playerdataresult.RecordState{ClearLamp: new("CATASTROPHY"), FullChain: new("FULL CHAIN RAINBOW")},
		},
		{
			RecordType: "standard", ChangeType: "updated", Idx: "2", Diff: "EXPERT",
			Before: &playerdataresult.RecordState{ClearLamp: new("HARD"), FullChain: new("FULL CHAIN GOLD")},
			After:  playerdataresult.RecordState{ClearLamp: new("BRAVE"), FullChain: new("FULL CHAIN PLATINUM")},
		},
		{
			RecordType: "worldsend", ChangeType: "updated", Idx: "3", Diff: "WE",
			Before: &playerdataresult.RecordState{},
			After:  playerdataresult.RecordState{ClearLamp: new("ABSOLUTE")},
		},
		{RecordType: "course", ChangeType: "new", Idx: "4", CourseClass: "INFINITE", After: playerdataresult.RecordState{}},
	}
	tests := []struct {
		name string
		// Given: 保存済み結果の実際の変更件数
		counts playerdataresult.Counts
		// Then: 統計グループごとのランプ別の増減。nil の場合は項目を補わない
		wantDeltas map[string]map[string]int
	}{
		{
			name:   "changesが揃っている場合は増減だけを補う",
			counts: playerdataresult.Counts{FullRecordsActuallyChanged: 2, WorldsendRecordsActuallyChanged: 1, CourseRecordsActuallyChanged: 1},
			wantDeltas: map[string]map[string]int{
				"overall":  {"fch_platinum": 2, "fch_rainbow": 1, "hard": 1, "brave": 2, "absolute": 1, "catastrophy": 1},
				"MASTER":   {"fch_platinum": 1, "fch_rainbow": 1, "hard": 1, "brave": 1, "absolute": 1, "catastrophy": 1},
				"EXPERT":   {"fch_platinum": 1, "fch_rainbow": 0, "hard": 0, "brave": 1, "absolute": 0, "catastrophy": 0},
				"WE":       {"fch_platinum": 0, "fch_rainbow": 0, "hard": 1, "brave": 1, "absolute": 1, "catastrophy": 0},
				"ADVANCED": {"fch_platinum": 0, "fch_rainbow": 0, "hard": 0, "brave": 0, "absolute": 0, "catastrophy": 0},
			},
		},
		{
			name:   "通常譜面のchangesが切り詰められている場合は補わない",
			counts: playerdataresult.Counts{FullRecordsActuallyChanged: 101, WorldsendRecordsActuallyChanged: 1},
		},
		{
			name:   "WORLD'S ENDのchangesが切り詰められている場合は補わない",
			counts: playerdataresult.Counts{FullRecordsActuallyChanged: 2, WorldsendRecordsActuallyChanged: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			result := &playerdataresult.Result{
				PlayerID: playerID, AppVersion: "1.2.3", ImportedAt: time.Date(2026, 12, 10, 2, 3, 4, 0, time.UTC),
				Counts: tt.counts, Changes: changes,
			}
			payload := playerLatestUpdatePayload(result)
			payload["schema_version"] = info.PlayerLatestUpdateOPPercentSchemaVersion
			v3Group := map[string]any{
				"total_high_score":  map[string]int{"before": 0, "after": 0, "delta": 0},
				"record_statistics": map[string]any{"fch": map[string]int{"before": 3, "after": 4, "delta": 1}},
			}
			byDifficulty := map[string]any{}
			for _, difficulty := range []string{"BASIC", "ADVANCED", "EXPERT", "MASTER", "ULTIMA", "WE"} {
				byDifficulty[difficulty] = v3Group
			}
			payload["statistics"] = map[string]any{"overall": v3Group, "by_difficulty": byDifficulty}
			raw, err := json.Marshal(payload)
			require.NoError(t, err)
			compressed, err := utils.GzipBytes(raw)
			require.NoError(t, err)
			update, err := entity.NewPlayerLatestUpdate(playerID, info.PlayerLatestUpdateOPPercentSchemaVersion, compressed, result.ImportedAt, result.ImportedAt, "body-hash")
			require.NoError(t, err)
			u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}}

			// When
			got, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

			// Then
			require.NoError(t, err)
			type statisticsGroup struct {
				RecordStatistics map[string]map[string]*int `json:"record_statistics"`
			}
			var gotPayload struct {
				Statistics struct {
					Overall      statisticsGroup            `json:"overall"`
					ByDifficulty map[string]statisticsGroup `json:"by_difficulty"`
				} `json:"statistics"`
			}
			require.NoError(t, json.Unmarshal(got, &gotPayload))
			groups := map[string]map[string]map[string]*int{"overall": gotPayload.Statistics.Overall.RecordStatistics}
			for difficulty, group := range gotPayload.Statistics.ByDifficulty {
				groups[difficulty] = group.RecordStatistics
			}
			for name, recordStatistics := range groups {
				// 保存済みの既存項目は変えない
				assert.Equal(t, 4, *recordStatistics["fch"]["after"], name)
				for _, key := range []string{"fch_platinum", "fch_rainbow", "hard", "brave", "absolute", "catastrophy"} {
					if tt.wantDeltas == nil {
						assert.NotContains(t, recordStatistics, key, name)
						continue
					}
					want, ok := tt.wantDeltas[name]
					if !ok {
						continue
					}
					require.Contains(t, recordStatistics, key, name)
					assert.Nil(t, recordStatistics[key]["before"], name+"."+key)
					assert.Nil(t, recordStatistics[key]["after"], name+"."+key)
					require.NotNil(t, recordStatistics[key]["delta"], name+"."+key)
					assert.Equal(t, want[key], *recordStatistics[key]["delta"], name+"."+key)
				}
			}
		})
	}
}

func TestPlayerDataUsecase_GetLatestUpdate_schema3以前でchangesを解釈できない場合はランプ別件数を補わずに返す(t *testing.T) {
	// Given: 難易度を解決できず diff が保存されなかった通常譜面の変更を含む v3 の保存結果
	playerID := 12
	result := &playerdataresult.Result{
		PlayerID: playerID, AppVersion: "1.2.3", ImportedAt: time.Date(2026, 12, 10, 2, 3, 4, 0, time.UTC),
		Counts: playerdataresult.Counts{FullRecordsActuallyChanged: 1},
		Changes: []playerdataresult.RecordChange{{
			RecordType: "standard", ChangeType: "new", Idx: "1",
			After: playerdataresult.RecordState{ClearLamp: new("HARD")},
		}},
	}
	payload := playerLatestUpdatePayload(result)
	payload["schema_version"] = info.PlayerLatestUpdateOPPercentSchemaVersion
	v3Group := map[string]any{
		"total_high_score":  map[string]int{"before": 0, "after": 0, "delta": 0},
		"record_statistics": map[string]any{"fch": map[string]int{"before": 0, "after": 0, "delta": 0}},
	}
	payload["statistics"] = map[string]any{"overall": v3Group, "by_difficulty": map[string]any{"MASTER": v3Group}}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	compressed, err := utils.GzipBytes(raw)
	require.NoError(t, err)
	update, err := entity.NewPlayerLatestUpdate(playerID, info.PlayerLatestUpdateOPPercentSchemaVersion, compressed, result.ImportedAt, result.ImportedAt, "body-hash")
	require.NoError(t, err)
	u := &playerDataUsecase{masterCache: stubProfileMasterProvider{}, playerDataRepo: &stubPlayerDataRepositoryForApplyScoresTest{latestUpdate: update}}

	// When
	got, err := u.GetLatestUpdate(context.Background(), &entity.User{PlayerID: &playerID})

	// Then: 補完は補助情報なので、取得自体は失敗させない
	require.NoError(t, err)
	var gotPayload struct {
		Statistics struct {
			Overall struct {
				RecordStatistics map[string]json.RawMessage `json:"record_statistics"`
			} `json:"overall"`
		} `json:"statistics"`
	}
	require.NoError(t, json.Unmarshal(got, &gotPayload))
	assert.Contains(t, gotPayload.Statistics.Overall.RecordStatistics, "fch")
	assert.NotContains(t, gotPayload.Statistics.Overall.RecordStatistics, "hard")
}
