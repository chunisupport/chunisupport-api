package usecase_test

import (
	"context"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/ratingband"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// masterDataMasterProviderMock は MasterDataMasterProvider のモックです。
type masterDataMasterProviderMock struct {
	masters *masterdata.MasterDataMasters
}

func (m *masterDataMasterProviderMock) MasterDataMasters() *masterdata.MasterDataMasters {
	return m.masters
}

func (m *masterDataMasterProviderMock) MasterDataMastersWithoutVersions() *masterdata.MasterDataMasters {
	return m.masters
}

// versionReloadForbiddenProvider はバージョンの再読込を伴う取得を検出するプロバイダです。
type versionReloadForbiddenProvider struct {
	t       *testing.T
	masters *masterdata.MasterDataMasters
}

func (p *versionReloadForbiddenProvider) MasterDataMasters() *masterdata.MasterDataMasters {
	p.t.Helper()
	assert.Fail(p.t, "バージョンを使わない処理がバージョンの再読込を起動しました")
	return p.masters
}

func (p *versionReloadForbiddenProvider) MasterDataMastersWithoutVersions() *masterdata.MasterDataMasters {
	return p.masters
}

// chartStatsMasterProviderMock は ChartStatsMasterProvider のモックです。
type chartStatsMasterProviderMock struct {
	bands []*ratingband.RatingBand
}

func (m *chartStatsMasterProviderMock) RatingBands() []*ratingband.RatingBand {
	return m.bands
}

func TestMasterDataUsecase_GetMasterData(t *testing.T) {
	// normal枝とnil枝のRatingBands転送を検証するための帯一覧です。
	normalBands := []*ratingband.RatingBand{
		{ID: 1, Label: "～14.9", MaxExclusive: new(15.0), SortOrder: 1},
		{ID: 2, Label: "15.0", MinInclusive: new(15.0), MaxExclusive: new(15.1), SortOrder: 2},
	}
	nilMastersBands := []*ratingband.RatingBand{
		{ID: 1, Label: "RAINBOW", SortOrder: 0},
	}
	tests := []struct {
		name string
		// Given
		masters     *masterdata.MasterDataMasters
		ratingBands []*ratingband.RatingBand
		// Then
		wantDifficultyIDs  []int
		wantGenreIDs       []int
		wantAccountTypeIDs []int
		wantVersionIDs     []int
		wantAchievementIDs []int
		// wantRatingBands はプロバイダの返値の素通し結果です。全行で厳密に比較します。
		wantRatingBands []*ratingband.RatingBand
		// wantOutput が非nilの場合、nil分岐の戻り契約として期待Output全体と厳密比較します。
		wantOutput *usecase.MasterDataOutput
	}{
		{
			name: "難易度はSortOrder昇順に並ぶ",
			masters: &masterdata.MasterDataMasters{
				Difficulties: map[string]master.ChartDifficulty{
					"MASTER":   {ID: 4, Name: "MASTER", SortOrder: 3},
					"BASIC":    {ID: 1, Name: "BASIC", SortOrder: 0},
					"ULTIMA":   {ID: 5, Name: "ULTIMA", SortOrder: 4},
					"EXPERT":   {ID: 3, Name: "EXPERT", SortOrder: 2},
					"ADVANCED": {ID: 2, Name: "ADVANCED", SortOrder: 1},
				},
				Genres:           map[string]master.Genre{},
				AccountTypes:     map[string]master.AccountType{},
				Versions:         map[int]masterdata.Version{},
				AchievementTypes: map[string]masterdata.Item{},
			},
			ratingBands:       normalBands,
			wantDifficultyIDs: []int{1, 2, 3, 4, 5},
			// normal枝の素通し代表検証のため他行には持たせません。
			wantRatingBands: normalBands,
		},
		{
			name: "ジャンルはSortOrder昇順に並ぶ",
			masters: &masterdata.MasterDataMasters{
				Genres: map[string]master.Genre{
					"POPS&ANIME": {ID: 2, Name: "POPS&ANIME", SortOrder: 0},
					"VARIETY":    {ID: 3, Name: "VARIETY", SortOrder: 2},
					"ORIGINAL":   {ID: 1, Name: "ORIGINAL", SortOrder: 1},
				},
				Difficulties:     map[string]master.ChartDifficulty{},
				AccountTypes:     map[string]master.AccountType{},
				Versions:         map[int]masterdata.Version{},
				AchievementTypes: map[string]masterdata.Item{},
			},
			ratingBands:  nil,
			wantGenreIDs: []int{2, 1, 3},
		},
		{
			name: "アカウントタイプはID昇順に並ぶ",
			masters: &masterdata.MasterDataMasters{
				AccountTypes: map[string]master.AccountType{
					"ADMIN":  {ID: 3, Name: "ADMIN"},
					"USER":   {ID: 1, Name: "USER"},
					"EDITOR": {ID: 2, Name: "EDITOR"},
				},
				Genres:           map[string]master.Genre{},
				Difficulties:     map[string]master.ChartDifficulty{},
				Versions:         map[int]masterdata.Version{},
				AchievementTypes: map[string]masterdata.Item{},
			},
			ratingBands:        nil,
			wantAccountTypeIDs: []int{1, 2, 3},
		},
		{
			name: "バージョンはリリース日昇順に並ぶ",
			masters: &masterdata.MasterDataMasters{
				Versions: map[int]masterdata.Version{
					// IDの順とリリース日の順を食い違わせる（後から過去の日付で追加される場合の再現）。
					1: {ID: 1, Name: "PLUS", ReleasedAt: time.Date(2015, 9, 24, 0, 0, 0, 0, time.UTC)},
					3: {ID: 3, Name: "CHUNITHM", ReleasedAt: time.Date(2015, 7, 16, 0, 0, 0, 0, time.UTC)},
					2: {ID: 2, Name: "NEW!!!", ReleasedAt: time.Date(2016, 2, 4, 0, 0, 0, 0, time.UTC)},
				},
				Genres:           map[string]master.Genre{},
				Difficulties:     map[string]master.ChartDifficulty{},
				AccountTypes:     map[string]master.AccountType{},
				AchievementTypes: map[string]masterdata.Item{},
			},
			ratingBands:    nil,
			wantVersionIDs: []int{3, 1, 2},
		},
		{
			name: "実績タイプはID昇順に並ぶ",
			masters: &masterdata.MasterDataMasters{
				AchievementTypes: map[string]masterdata.Item{
					"SSS+": {ID: 3, Name: "SSS+"},
					"C":    {ID: 1, Name: "C"},
					"S":    {ID: 2, Name: "S"},
				},
				Genres:       map[string]master.Genre{},
				Difficulties: map[string]master.ChartDifficulty{},
				AccountTypes: map[string]master.AccountType{},
				Versions:     map[int]masterdata.Version{},
			},
			ratingBands:        nil,
			wantAchievementIDs: []int{1, 2, 3},
		},
		{
			name:        "mastersがnilの場合は空スライスとRatingBandsのみ返す",
			masters:     nil,
			ratingBands: nilMastersBands,
			// 比較スキップの穴を埋めるため空スライスを指定します。
			wantDifficultyIDs:  []int{},
			wantGenreIDs:       []int{},
			wantAccountTypeIDs: []int{},
			wantVersionIDs:     []int{},
			wantAchievementIDs: []int{},
			wantRatingBands:    nilMastersBands,
			wantOutput: &usecase.MasterDataOutput{
				NameFolders:      []masterdata.NameFolder{},
				Genres:           []masterdata.Genre{},
				Difficulties:     []masterdata.Item{},
				AccountTypes:     []masterdata.Item{},
				Versions:         []masterdata.Version{},
				RatingBands:      nilMastersBands,
				AchievementTypes: []masterdata.Item{},
				ClassEmblems:     []masterdata.Item{},
				ClassEmblemBases: []masterdata.Item{},
				ClearLamps:       []masterdata.Item{},
				ComboLamps:       []masterdata.Item{},
				FullChains:       []masterdata.Item{},
				Slots:            []masterdata.Item{},
				HonorTypes:       []masterdata.Item{},
				Possessions:      []masterdata.Item{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := usecase.NewMasterDataUsecase(
				&masterDataMasterProviderMock{masters: tt.masters},
				&chartStatsMasterProviderMock{bands: tt.ratingBands},
			)

			// When
			out := uc.GetMasterData(context.Background())

			// Then
			require.NotNil(t, out)

			if tt.wantDifficultyIDs != nil {
				actualIDs := make([]int, len(out.Difficulties))
				for i, d := range out.Difficulties {
					actualIDs[i] = d.ID
				}
				assert.Equal(t, tt.wantDifficultyIDs, actualIDs, "難易度の順序が一致しない")
			}
			if tt.wantGenreIDs != nil {
				actualIDs := make([]int, len(out.Genres))
				for i, g := range out.Genres {
					actualIDs[i] = g.ID
				}
				assert.Equal(t, tt.wantGenreIDs, actualIDs, "ジャンルの順序が一致しない")
			}
			if tt.wantAccountTypeIDs != nil {
				actualIDs := make([]int, len(out.AccountTypes))
				for i, a := range out.AccountTypes {
					actualIDs[i] = a.ID
				}
				assert.Equal(t, tt.wantAccountTypeIDs, actualIDs, "アカウントタイプの順序が一致しない")
			}
			if tt.wantVersionIDs != nil {
				actualIDs := make([]int, len(out.Versions))
				for i, v := range out.Versions {
					actualIDs[i] = int(v.ID)
				}
				assert.Equal(t, tt.wantVersionIDs, actualIDs, "バージョンの順序が一致しない")
			}
			if tt.wantAchievementIDs != nil {
				actualIDs := make([]int, len(out.AchievementTypes))
				for i, a := range out.AchievementTypes {
					actualIDs[i] = a.ID
				}
				assert.Equal(t, tt.wantAchievementIDs, actualIDs, "実績タイプの順序が一致しない")
			}
			// RatingBands は両枝とも素通しのため、全行で厳密に比較します。
			assert.Equal(t, tt.wantRatingBands, out.RatingBands, "レーティング帯の転送が一致しない")
			if tt.wantOutput != nil {
				// nil分岐の戻り契約を期待Output全体と厳密比較します。
				assert.Equal(t, tt.wantOutput, out)
			}
		})
	}
}

func TestMasterDataUsecase_GetMasterData_VersionContent(t *testing.T) {
	// Given: バージョンの内容がそのまま返ること
	releasedAt := time.Date(2015, 7, 16, 0, 0, 0, 0, time.UTC)
	uc := usecase.NewMasterDataUsecase(
		&masterDataMasterProviderMock{
			masters: &masterdata.MasterDataMasters{
				Versions: map[int]masterdata.Version{
					1: {ID: 1, Name: "CHUNITHM", ShortName: "ORI", ReleasedAt: releasedAt},
				},
				Genres: map[string]master.Genre{
					"POPS & ANIME": {ID: 1, Name: "POPS & ANIME", ShortName: "P&A", SortOrder: 0},
				},
				Difficulties:     map[string]master.ChartDifficulty{},
				AccountTypes:     map[string]master.AccountType{},
				AchievementTypes: map[string]masterdata.Item{},
			},
		},
		&chartStatsMasterProviderMock{},
	)

	// When
	out := uc.GetMasterData(context.Background())

	// Then
	require.Len(t, out.Versions, 1)
	assert.Equal(t, uint8(1), out.Versions[0].ID)
	assert.Equal(t, "CHUNITHM", out.Versions[0].Name)
	assert.Equal(t, "ORI", out.Versions[0].ShortName)
	assert.Equal(t, releasedAt, out.Versions[0].ReleasedAt)
	assert.Equal(t, []masterdata.Genre{{ID: 1, Name: "POPS & ANIME", ShortName: "P&A"}}, out.Genres)
}

func TestMasterDataUsecase_GetVersions(t *testing.T) {
	tests := []struct {
		name string
		// Given
		masters *masterdata.MasterDataMasters
		// Then
		wantVersionIDs []int
	}{
		{
			name: "リリース日昇順で返る",
			masters: &masterdata.MasterDataMasters{
				Versions: map[int]masterdata.Version{
					// IDの順とリリース日の順を食い違わせる（後から過去の日付で追加される場合の再現）。
					1: {ID: 1, Name: "PLUS", ReleasedAt: time.Date(2015, 9, 24, 0, 0, 0, 0, time.UTC)},
					3: {ID: 3, Name: "CHUNITHM", ReleasedAt: time.Date(2015, 7, 16, 0, 0, 0, 0, time.UTC)},
					2: {ID: 2, Name: "NEW", ReleasedAt: time.Date(2016, 2, 4, 0, 0, 0, 0, time.UTC)},
				},
			},
			wantVersionIDs: []int{3, 1, 2},
		},
		{
			name:           "mastersがnilなら空スライスを返す",
			masters:        nil,
			wantVersionIDs: []int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := usecase.NewMasterDataUsecase(
				&masterDataMasterProviderMock{masters: tt.masters},
				&chartStatsMasterProviderMock{},
			)

			// When
			got := uc.GetVersions(context.Background())

			// Then
			actualIDs := make([]int, len(got))
			for i, version := range got {
				actualIDs[i] = int(version.ID)
			}
			assert.Equal(t, tt.wantVersionIDs, actualIDs)
		})
	}
}

func TestMasterDataUsecase_GetGenres(t *testing.T) {
	tests := []struct {
		name string
		// Given
		masters *masterdata.MasterDataMasters
		// Then
		want []masterdata.Genre
	}{
		{
			name: "SortOrder昇順で超ショート名を含めて返る",
			masters: &masterdata.MasterDataMasters{
				Genres: map[string]master.Genre{
					"ORIGINAL":     {ID: 7, Name: "ORIGINAL", ShortName: "ORI", SortOrder: 6},
					"POPS & ANIME": {ID: 1, Name: "POPS & ANIME", ShortName: "P&A", SortOrder: 0},
					"niconico":     {ID: 2, Name: "niconico", ShortName: "nico", SortOrder: 1},
				},
			},
			want: []masterdata.Genre{
				{ID: 1, Name: "POPS & ANIME", ShortName: "P&A"},
				{ID: 2, Name: "niconico", ShortName: "nico"},
				{ID: 7, Name: "ORIGINAL", ShortName: "ORI"},
			},
		},
		{
			name:    "mastersがnilなら空スライスを返す",
			masters: nil,
			want:    []masterdata.Genre{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := usecase.NewMasterDataUsecase(
				&masterDataMasterProviderMock{masters: tt.masters},
				&chartStatsMasterProviderMock{},
			)

			// When
			got := uc.GetGenres(context.Background())

			// Then
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMasterDataUsecase_GetHonorTypes(t *testing.T) {
	tests := []struct {
		name string
		// Given
		masters *masterdata.MasterDataMasters
		// Then
		wantNames []string
	}{
		{
			name: "ID昇順で返る",
			masters: &masterdata.MasterDataMasters{
				HonorTypes: map[string]master.HonorType{
					"gold":   {ID: 2, Name: "gold"},
					"normal": {ID: 1, Name: "normal"},
				},
			},
			wantNames: []string{"normal", "gold"},
		},
		{
			name:      "mastersがnilなら空スライスを返す",
			masters:   nil,
			wantNames: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := usecase.NewMasterDataUsecase(
				&masterDataMasterProviderMock{masters: tt.masters},
				&chartStatsMasterProviderMock{},
			)

			// When
			got := uc.GetHonorTypes(context.Background())

			// Then
			actualNames := make([]string, len(got))
			for i, item := range got {
				actualNames[i] = item.Name
			}
			assert.Equal(t, tt.wantNames, actualNames)
		})
	}
}

func TestMasterDataUsecase_GetMasterData_PossessionsAreSortedByID(t *testing.T) {
	uc := usecase.NewMasterDataUsecase(
		&masterDataMasterProviderMock{masters: &masterdata.MasterDataMasters{
			Possessions: map[string]master.Possession{
				"rainbow": {ID: 5, Name: "rainbow"},
				"normal":  {ID: 1, Name: "normal"},
				"gold":    {ID: 3, Name: "gold"},
			}},
		},
		&chartStatsMasterProviderMock{},
	)

	out := uc.GetMasterData(context.Background())

	require.Len(t, out.Possessions, 3)
	assert.Equal(t, []int{1, 3, 5}, []int{out.Possessions[0].ID, out.Possessions[1].ID, out.Possessions[2].ID})
}

func TestMasterDataUsecase_GetPermissions(t *testing.T) {
	tests := []struct {
		name    string
		masters *masterdata.MasterDataMasters
		want    []string
	}{
		{name: "マスタの権限名をID順に返す", masters: &masterdata.MasterDataMasters{AccountTypes: map[string]master.AccountType{
			"EXTDEV": {ID: 4, Name: "EXTDEV"}, "ADMIN": {ID: 3, Name: "ADMIN"}, "PLAYER": {ID: 1, Name: "PLAYER"}, "EDITOR": {ID: 2, Name: "EDITOR"},
		}}, want: []string{"PLAYER", "EDITOR", "ADMIN", "EXTDEV"}},
		{name: "マスタがない場合は空配列", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := usecase.NewMasterDataUsecase(&masterDataMasterProviderMock{masters: tt.masters}, nil)
			assert.Equal(t, tt.want, uc.GetPermissions(context.Background()))
		})
	}
}

// バージョンDBの障害中も、メモリ上のマスタだけで応答できる処理が復旧を待たないことを検証します。
func TestMasterDataUsecase_バージョンを使わない取得は再読込を起動しない(t *testing.T) {
	// Given
	uc := usecase.NewMasterDataUsecase(&versionReloadForbiddenProvider{t: t, masters: &masterdata.MasterDataMasters{
		Genres:       map[string]master.Genre{"ORIGINAL": {ID: 1, Name: "ORIGINAL", ShortName: "ORI"}},
		HonorTypes:   map[string]master.HonorType{"gold": {ID: 2, Name: "gold"}},
		NameFolders:  map[string]masterdata.NameFolder{"KA": {ID: 3, Code: "KA", Name: "か行"}},
		AccountTypes: map[string]master.AccountType{"PLAYER": {ID: 4, Name: "PLAYER"}},
	}}, &chartStatsMasterProviderMock{})
	ctx := context.Background()

	// When & Then
	assert.Equal(t, []masterdata.Genre{{ID: 1, Name: "ORIGINAL", ShortName: "ORI"}}, uc.GetGenres(ctx))
	assert.Equal(t, []masterdata.Item{{ID: 2, Name: "gold"}}, uc.GetHonorTypes(ctx))
	assert.Equal(t, []masterdata.NameFolder{{ID: 3, Code: "KA", Name: "か行"}}, uc.GetNameFolders(ctx))
	assert.Equal(t, []string{"PLAYER"}, uc.GetPermissions(ctx))
}
