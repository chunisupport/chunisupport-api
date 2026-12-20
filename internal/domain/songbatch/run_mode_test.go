package songbatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunRequestLockConflictIsError(t *testing.T) {
	t.Parallel()

	if NewRunRequest(false, false).LockConflictIsError() {
		t.Fatal("normal run should skip on lock conflict")
	}
	if NewRunRequest(false, true).LockConflictIsError() {
		t.Fatal("fill-missing-release-date should skip on lock conflict")
	}
	if !NewRunRequest(true, false).LockConflictIsError() {
		t.Fatal("major update should error on lock conflict")
	}
}

func TestTargetAndRequiredDatasourceTypes(t *testing.T) {
	t.Parallel()

	// 通常実行は全データソースを取得対象とし、公式・追加楽曲・Mainframeを必須とする。
	assert.ElementsMatch(t, []DataSourceType{
		DataSourceOfficial,
		DataSourceAdditionalSongs,
		DataSourceSt1027,
		DataSourceMainframe,
		DataSourceOtogeDb,
	}, RunModeNormal.TargetSources())
	assert.ElementsMatch(t, []DataSourceType{
		DataSourceOfficial,
		DataSourceAdditionalSongs,
		DataSourceMainframe,
	}, RunModeNormal.RequiredSources())

	// 大型更新は公式データと追加楽曲だけを取得対象かつ必須とする。
	assert.ElementsMatch(t, []DataSourceType{
		DataSourceOfficial,
		DataSourceAdditionalSongs,
	}, RunModeMajorUpdate.TargetSources())
	assert.ElementsMatch(t, []DataSourceType{
		DataSourceOfficial,
		DataSourceAdditionalSongs,
	}, RunModeMajorUpdate.RequiredSources())

	// 必須判定の配線リグレッションを捉えるため、通常と大型更新で変わるMainframeを確認する。
	assert.True(t, RunModeNormal.IsRequired(DataSourceMainframe))
	assert.False(t, RunModeMajorUpdate.IsRequired(DataSourceMainframe))
}

func TestParseRunMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		want    RunMode
		wantErr bool
	}{
		{name: "NORMALは通常実行になる", value: "NORMAL", want: RunModeNormal},
		{name: "MAJOR_UPDATEは大型更新になる", value: "MAJOR_UPDATE", want: RunModeMajorUpdate},
		{name: "小文字は受け付けない", value: "normal", wantErr: true},
		{name: "空文字は受け付けない", value: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseRunMode(tt.value)

			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidRunMode)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunMode_PlanSources(t *testing.T) {
	tests := []struct {
		name         string
		mode         RunMode
		disabled     []DataSourceType
		wantTargets  []DataSourceType
		wantRequired []DataSourceType
	}{
		{
			name:         "止めたデータソースがなければ実行モードの取得対象と必須をそのまま使う",
			mode:         RunModeNormal,
			wantTargets:  SupportedDataSources(),
			wantRequired: RunModeNormal.RequiredSources(),
		},
		{
			name:         "止めたmainframeは取得対象からも必須からも外す",
			mode:         RunModeNormal,
			disabled:     []DataSourceType{DataSourceMainframe},
			wantTargets:  []DataSourceType{DataSourceOfficial, DataSourceAdditionalSongs, DataSourceSt1027, DataSourceOtogeDb},
			wantRequired: []DataSourceType{DataSourceOfficial, DataSourceAdditionalSongs},
		},
		{
			name:         "大型更新は取得対象外のデータソースを止めても変わらない",
			mode:         RunModeMajorUpdate,
			disabled:     []DataSourceType{DataSourceMainframe, DataSourceOtogeDb},
			wantTargets:  []DataSourceType{DataSourceOfficial, DataSourceAdditionalSongs},
			wantRequired: []DataSourceType{DataSourceOfficial, DataSourceAdditionalSongs},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			plan := tt.mode.PlanSources(tt.disabled)

			// Then
			assert.Equal(t, tt.wantTargets, plan.Targets())
			assert.Equal(t, tt.wantRequired, plan.Required())
			for _, sourceType := range tt.wantRequired {
				assert.True(t, plan.IsRequired(sourceType))
			}
		})
	}
}
