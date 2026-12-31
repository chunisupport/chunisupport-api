package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	mastervo "github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/score"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePlayerDataTimes_UTCへ正規化する(t *testing.T) {
	lastPlayedAt, updatedAt, err := parsePlayerDataTimes("2024/01/01 00:00", "2024-01-01T00:00:00+09:00")

	require.NoError(t, err)
	require.NotNil(t, lastPlayedAt)
	assert.Equal(t, time.UTC, lastPlayedAt.Location())
	assert.Equal(t, time.Date(2023, 12, 31, 15, 0, 0, 0, time.UTC), *lastPlayedAt)
	assert.Equal(t, time.UTC, updatedAt.Location())
	assert.Equal(t, time.Date(2023, 12, 31, 15, 0, 0, 0, time.UTC), updatedAt)
}

func TestParsePlayerDataTimes_更新日時の秒未満を切り捨てる(t *testing.T) {
	// When
	_, updatedAt, err := parsePlayerDataTimes("", "2024-01-01T10:00:00.700Z")

	// Then
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC), updatedAt)
}

func TestValidatePlayerDataUpdatedAt_許容幅を超える未来の日時だけを拒否する(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		updatedAt time.Time
		wantErr   bool
	}{
		{name: "過去の日時は受け付ける", updatedAt: now.AddDate(-1, 0, 0)},
		{name: "許容幅ちょうどの未来は受け付ける", updatedAt: now.Add(info.PlayerDataMaxClockSkew)},
		{name: "許容幅を1秒超える未来は拒否する", updatedAt: now.Add(info.PlayerDataMaxClockSkew + time.Second), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			err := validatePlayerDataUpdatedAt(tt.updatedAt, now)

			// Then
			if !tt.wantErr {
				assert.NoError(t, err)
				return
			}
			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, "updated_at", validationErr.Field)
		})
	}
}

func TestParsePlayerDataTimes_不正な日時はフィールド付き検証エラーになる(t *testing.T) {
	tests := []struct {
		name       string
		lastPlayed string
		updatedAt  string
		field      string
	}{
		{
			name:       "最終プレイ日時が不正",
			lastPlayed: "invalid",
			updatedAt:  "2024-01-01T00:00:00Z",
			field:      "last_played",
		},
		{
			name:       "更新日時が不正",
			lastPlayed: "2024/01/01 00:00",
			updatedAt:  "invalid",
			field:      "updated_at",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := parsePlayerDataTimes(tt.lastPlayed, tt.updatedAt)

			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, tt.field, validationErr.Field)
			var parseErr *time.ParseError
			assert.ErrorAs(t, err, &parseErr)
		})
	}
}

func TestPlayerDataUsecase_Register_不正な名前はフィールド付き検証エラーになる(t *testing.T) {
	uc := &playerDataUsecase{}

	_, err := uc.Register(context.Background(), &entity.User{ID: 123}, &PlayerDataPayload{Name: "PLAYER"}, "hash")

	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, "name", validationErr.Field)
	assert.Error(t, errors.Unwrap(validationErr))
}

func TestPlayerDataUsecase_Register_payloadがnilなら検証エラーを返す(t *testing.T) {
	// Given
	uc := &playerDataUsecase{}

	// When
	_, err := uc.Register(context.Background(), &entity.User{ID: 123}, nil, "hash")

	// Then
	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, "payload", validationErr.Field)
}

func TestWithPlayerDataRegistrationContext_識別情報を付加して原因を保持する(t *testing.T) {
	sentinel := errors.New("database failure")

	err := withPlayerDataRegistrationContext(123, 456, sentinel)

	require.ErrorIs(t, err, sentinel)
	assert.Equal(t, "player data registration failed (user_id=123, player_id=456): database failure", err.Error())
}

// TestValidatePlayerDataPayload_AppVersion は、app_verに関係なく登録できることをテストします。
func TestValidatePlayerDataPayload_AppVersionを検証しない(t *testing.T) {
	tests := []struct {
		name       string
		appVersion string
	}{
		{
			name:       "空文字列でも正常",
			appVersion: "",
		},
		{
			name:       "任意の文字列でも正常",
			appVersion: "invalid_version_string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rating := 0.0
			payload := &PlayerDataPayload{
				AppVersion: tt.appVersion,
				Name:       "テストプレイヤー",
				Level:      1,
				Rating:     &rating,
				LastPlayed: "2024/01/01 00:00",
				Overpower: PlayerDataOverpowerPayload{
					Value:      &rating,
					Percentage: new(0.0),
				},
				ClassEmblem: PlayerDataClassPayload{
					MedalClass: "none",
					BaseClass:  "none",
				},
				Team: PlayerDataTeamPayload{
					Name:  "none",
					Color: "",
				},
				Honors: map[string]PlayerDataHonorPayload{},
				Scores: PlayerDataScorePayload{
					Standard:  []PlayerDataScoreEntry{},
					Worldsend: []PlayerDataScoreEntry{},
				},
				UpdatedAt: "2024-01-01T00:00:00Z",
			}

			err := validatePlayerDataPayload(payload)
			assert.NoError(t, err)
		})
	}
}

func TestValidatePlayerDataPayload_公式指標はすべて必須(t *testing.T) {
	rating := 17.25
	overpower := 12345.67
	overpowerPercent := 98.76
	tests := []struct {
		name    string
		payload *PlayerDataPayload
		field   string
	}{
		{
			name: "公式RATINGがない場合はエラー",
			payload: &PlayerDataPayload{
				Overpower: PlayerDataOverpowerPayload{Value: &overpower, Percentage: &overpowerPercent},
			},
			field: "rating",
		},
		{
			name: "公式OPパーセントがない場合はエラー",
			payload: &PlayerDataPayload{
				Rating:    &rating,
				Overpower: PlayerDataOverpowerPayload{Value: &overpower},
			},
			field: "overpower.percentage",
		},
		{
			name: "公式OPがない場合はエラー",
			payload: &PlayerDataPayload{
				Rating: &rating,
			},
			field: "overpower.value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePlayerDataPayload(tt.payload)

			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, tt.field, validationErr.Field)
		})
	}
}

func TestValidatePlayerDataPayload_公式OPパーセントの範囲外と小数第3位を拒否する(t *testing.T) {
	rating := 17.25
	overpower := 12345.67
	tests := []struct {
		name       string
		percentage float64
	}{
		{name: "100パーセント超過", percentage: 100.01},
		{name: "小数第3位", percentage: 98.761},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePlayerDataPayload(&PlayerDataPayload{
				Rating:    &rating,
				Overpower: PlayerDataOverpowerPayload{Value: &overpower, Percentage: &tt.percentage},
			})

			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, "overpower.percentage", validationErr.Field)
		})
	}
}

func TestValidatePlayerDataPayload_通常譜面の本枠欠落を拒否する(t *testing.T) {
	rating := 17.25
	overpower := 12345.67
	overpowerPercent := 98.76
	tests := []struct {
		name     string
		slots    []string
		standard bool
		wantErr  bool
	}{
		{name: "ベスト枠のみあれば登録できる", slots: []string{"best", ""}, standard: true},
		{name: "新曲枠のみあれば登録できる", slots: []string{"", " NEW "}, standard: true},
		{name: "通常譜面がなければ検証しない"},
		{name: "枠が未設定の通常譜面だけならエラー", slots: []string{"", ""}, standard: true, wantErr: true},
		{name: "候補枠しかなければエラー", slots: []string{"best_candidate", "new_candidate"}, standard: true, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			standard := make([]PlayerDataScoreEntry, 0, len(tt.slots))
			for i, slot := range tt.slots {
				entry := PlayerDataScoreEntry{Diff: "MAS", Idx: strconv.Itoa(i + 1), Score: 1_000_000}
				if slot != "" {
					entry.Slot = &slot
					order := 1
					entry.Order = &order
				}
				standard = append(standard, entry)
			}

			// When
			err := validatePlayerDataPayload(&PlayerDataPayload{
				Rating:    &rating,
				Overpower: PlayerDataOverpowerPayload{Value: &overpower, Percentage: &overpowerPercent},
				Scores:    PlayerDataScorePayload{Standard: standard},
			})

			// Then
			if !tt.wantErr {
				assert.NoError(t, err)
				return
			}
			var validationErr *PlayerDataValidationError
			require.ErrorAs(t, err, &validationErr)
			assert.Equal(t, "scores.standard", validationErr.Field)
		})
	}
}

func TestValidatePlayerDataPayload_公式指標の範囲外を拒否する(t *testing.T) {
	rating := -0.01
	overpower := 0.0
	err := validatePlayerDataPayload(&PlayerDataPayload{
		Rating: &rating, Overpower: PlayerDataOverpowerPayload{Value: &overpower},
	})

	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, "rating", validationErr.Field)
}

func TestValidatePlayerDataPayload_公式指標の小数第3位を拒否する(t *testing.T) {
	rating := 17.251
	overpower := 12345.67
	err := validatePlayerDataPayload(&PlayerDataPayload{
		Rating: &rating, Overpower: PlayerDataOverpowerPayload{Value: &overpower},
	})

	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, "rating", validationErr.Field)
}

func TestNormalizeOfficialMetric_許容誤差内の値を小数2桁へ正規化する(t *testing.T) {
	assert.Equal(t, 17.25, normalizeOfficialMetric(17.2500000005))
}

// TestValidatePlayerDataPayload_NilPayload は、payloadがnilの場合のテストです
func TestValidatePlayerDataPayload_NilPayload(t *testing.T) {
	err := validatePlayerDataPayload(nil)
	require.Error(t, err, "validatePlayerDataPayload(nil) should return error")

	var validationErr *PlayerDataValidationError
	require.ErrorAs(t, err, &validationErr, "validatePlayerDataPayload(nil) should return PlayerDataValidationError")
}

func TestValidateScoreEntry_FullChainはAJまたはFCが必要(t *testing.T) {
	tests := []struct {
		name      string
		entry     PlayerDataScoreEntry
		wantError bool
	}{
		{
			name: "FULL CHAIN GOLDでFCの場合は正常",
			entry: PlayerDataScoreEntry{
				Idx:       "full-song",
				Score:     1009000,
				ComboLv:   new(2),
				FullChain: new(3),
			},
			wantError: false,
		},
		{
			name: "FULL CHAIN PLATINUMでAJの場合は正常",
			entry: PlayerDataScoreEntry{
				Idx:       "full-song",
				Score:     1009000,
				ComboLv:   new(3),
				FullChain: new(2),
			},
			wantError: false,
		},
		{
			name: "FULL CHAINでコンボランプなしの場合は矛盾",
			entry: PlayerDataScoreEntry{
				Idx:       "full-song",
				Score:     1009000,
				FullChain: new(3),
			},
			wantError: true,
		},
		{
			name: "FULL CHAINでNONEの場合は矛盾",
			entry: PlayerDataScoreEntry{
				Idx:       "full-song",
				Score:     1009000,
				ComboLv:   new(1),
				FullChain: new(2),
			},
			wantError: true,
		},
		{
			name: "FULL CHAINなしでコンボランプなしの場合は正常",
			entry: PlayerDataScoreEntry{
				Idx:       "full-song",
				Score:     1009000,
				FullChain: new(1),
			},
			wantError: false,
		},
		{
			name: "未知のFULL CHAIN値はランプ解決側で扱うため正常",
			entry: PlayerDataScoreEntry{
				Idx:       "full-song",
				Score:     1009000,
				FullChain: new(9),
			},
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateScoreEntry(&tt.entry, "standard", 0)

			if tt.wantError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateScoreEntry_虹FULLCHAINはAJが必要(t *testing.T) {
	for _, tt := range []struct {
		name      string
		combo     *int
		wantError bool
	}{
		{name: "AJなら受理する", combo: new(3)},
		{name: "FCなら拒否する", combo: new(2), wantError: true},
		{name: "コンボランプ省略を拒否する", wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			entry := PlayerDataScoreEntry{Idx: "full-song", Score: 1009000, ComboLv: tt.combo, FullChain: new(4)}
			err := validateScoreEntry(&entry, "standard", 0)
			if tt.wantError {
				assert.ErrorContains(t, err, "without AJ")
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestResolveClassEmblemIDs(t *testing.T) {
	tests := []struct {
		name        string
		payload     PlayerDataClassPayload
		wantClassID *int
		wantBaseID  *int
	}{
		{
			name: "0埋め2桁の06をinfとして解決できる",
			payload: PlayerDataClassPayload{
				MedalClass: "06",
				BaseClass:  "06",
			},
			wantClassID: new(6),
			wantBaseID:  new(6),
		},
		{
			name: "infの直接指定も従来通り解決できる",
			payload: PlayerDataClassPayload{
				MedalClass: "INF",
				BaseClass:  "inf",
			},
			wantClassID: new(6),
			wantBaseID:  new(6),
		},
		{
			name: "未定義値はnil扱いになる",
			payload: PlayerDataClassPayload{
				MedalClass: "99",
				BaseClass:  "none",
			},
			wantClassID: nil,
			wantBaseID:  nil,
		},
	}

	masters := &playerDataMaster{
		PlayerDataMasters: &domainmasterdata.PlayerDataMasters{
			ClassEmblems: map[string]mastervo.ClassEmblem{
				"1":   {ID: 1, Name: "1"},
				"inf": {ID: 6, Name: "inf"},
			},
			ClassEmblemBases: map[string]mastervo.ClassEmblemBase{
				"1":   {ID: 1, Name: "1"},
				"inf": {ID: 6, Name: "inf"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotClassID, gotBaseID, err := resolveClassEmblemIDs(tt.payload, masters)

			require.NoError(t, err)
			assert.Equal(t, tt.wantClassID, gotClassID)
			assert.Equal(t, tt.wantBaseID, gotBaseID)
		})
	}
}

func TestResolvePossessionID(t *testing.T) {
	masters := &playerDataMaster{
		PlayerDataMasters: &domainmasterdata.PlayerDataMasters{
			Possessions: map[string]mastervo.Possession{
				"normal":  {ID: 1, Name: "normal"},
				"rainbow": {ID: 5, Name: "rainbow"},
			},
		},
	}

	tests := []struct {
		name string
		raw  string
		want int
	}{
		{name: "値を大文字と空白を正規化して解決する", raw: " Rainbow ", want: 5},
		{name: "未指定はnormalになる", raw: "", want: 1},
		{name: "未知の値はnormalになる", raw: "platinum", want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, resolvePossessionID(tt.raw, masters))
		})
	}
}

func TestApplyHonors_SP称号は画像ファイル名と画像URLで登録する(t *testing.T) {
	img1 := "https://example.com/sp-%E3%83%86%E3%82%B9%E3%83%88.png?version=1#fragment"
	img2 := "https://example.com/sp-2.png"
	honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
	uc := &playerDataUsecase{honorRepo: honorRepo}
	masters := newApplyHonorsTestMasters()

	skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
		"1": {Title: "ペイロード上の称号名", Class: "sp", Img: &img1},
		"2": {Class: "sp", Img: &img2},
	}, masters)

	require.NoError(t, err)
	assert.Empty(t, skipped)
	assert.Equal(t, 1, honorRepo.deleteCount)
	require.Len(t, honorRepo.ensureCalls, 2)
	assert.ElementsMatch(t, []string{img1, img2}, honorRepo.ensureImageURLs())
	assert.ElementsMatch(t, []string{"sp-%E3%83%86%E3%82%B9%E3%83%88.png", "sp-2.png"}, honorRepo.ensureTitles())
	assert.Len(t, honorRepo.assignments, 2)
	require.Len(t, registered, 2)
	registeredIDs := []int{registered[0].ID, registered[1].ID}
	registeredFilenames := []string{registered[0].ImageFilename, registered[1].ImageFilename}
	registeredImageURLs := []string{registered[0].ImageURL, registered[1].ImageURL}
	assert.ElementsMatch(t, []int{1, 2}, registeredIDs)
	assert.ElementsMatch(t, []string{"sp-%E3%83%86%E3%82%B9%E3%83%88.png", "sp-2.png"}, registeredFilenames)
	assert.ElementsMatch(t, []string{img1, img2}, registeredImageURLs)
}

func TestApplyHonors_登録済みSP称号は通知対象にしない(t *testing.T) {
	imageURL := "https://example.com/sp.png"
	honorRepo := &stubHonorRepositoryForApplyHonorsTest{existing: true}
	uc := &playerDataUsecase{honorRepo: honorRepo}

	skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
		"1": {Class: "sp", Img: &imageURL},
	}, newApplyHonorsTestMasters())

	require.NoError(t, err)
	assert.Empty(t, skipped)
	assert.Empty(t, registered)
}

func TestApplyHonors_DBエラーはスキップせずトランザクションを失敗させる(t *testing.T) {
	dbErr := errors.New("Deadlock found when trying to get lock")
	tests := []struct {
		name      string
		honorRepo *stubHonorRepositoryForApplyHonorsTest
	}{
		{name: "称号の作成に失敗した場合", honorRepo: &stubHonorRepositoryForApplyHonorsTest{ensureErr: dbErr}},
		{name: "称号の割り当てに失敗した場合", honorRepo: &stubHonorRepositoryForApplyHonorsTest{assignErr: dbErr}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			uc := &playerDataUsecase{honorRepo: tt.honorRepo}

			// When
			_, _, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
				"1": {Title: "通常称号", Class: "normal"},
			}, newApplyHonorsTestMasters())

			// Then
			assert.ErrorIs(t, err, dbErr)
		})
	}
}

func TestApplyHonors_DBが受け付けない入力はDBへ送らずスキップする(t *testing.T) {
	longURL := "https://example.com/" + strings.Repeat("a", info.HonorImageURLMaxLength) + ".png"
	tests := []struct {
		name            string
		honors          map[string]PlayerDataHonorPayload
		wantSkipped     int
		wantEnsureCalls int
		wantAssignments int
	}{
		{
			name:            "称号名が上限文字数を超える場合",
			honors:          map[string]PlayerDataHonorPayload{"1": {Title: strings.Repeat("あ", info.HonorNameMaxLength+1), Class: "normal"}},
			wantSkipped:     1,
			wantEnsureCalls: 0,
			wantAssignments: 0,
		},
		{
			name:            "SP称号の画像URLが上限文字数を超える場合",
			honors:          map[string]PlayerDataHonorPayload{"1": {Class: "sp", Img: &longURL}},
			wantSkipped:     1,
			wantEnsureCalls: 0,
			wantAssignments: 0,
		},
		{
			name: "同じスロットが表記違いで重複する場合",
			honors: map[string]PlayerDataHonorPayload{
				"1":  {Title: "称号A", Class: "normal"},
				"01": {Title: "称号B", Class: "normal"},
			},
			wantSkipped:     1,
			wantEnsureCalls: 1,
			wantAssignments: 1,
		},
		{
			name: "ランダム称号で維持するスロットと表記違いで重複する場合",
			honors: map[string]PlayerDataHonorPayload{
				"1":  {Title: info.RandomFavoriteHonorTitle, Class: "normal"},
				"01": {Title: "称号X", Class: "normal"},
			},
			wantSkipped:     1,
			wantEnsureCalls: 0,
			wantAssignments: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
			uc := &playerDataUsecase{honorRepo: honorRepo}

			// When
			skipped, _, err := uc.applyHonors(context.Background(), nil, 100, tt.honors, newApplyHonorsTestMasters())

			// Then
			require.NoError(t, err)
			assert.Len(t, skipped, tt.wantSkipped)
			assert.Len(t, honorRepo.ensureCalls, tt.wantEnsureCalls)
			assert.Len(t, honorRepo.assignments, tt.wantAssignments)
		})
	}
}

func TestApplyHonors_表記違いで重複するスロットはキーの昇順で先の入力を採用する(t *testing.T) {
	for range 20 {
		// Given
		honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
		uc := &playerDataUsecase{honorRepo: honorRepo}

		// When
		_, _, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
			"1":  {Title: "称号A", Class: "normal"},
			"01": {Title: "称号B", Class: "normal"},
		}, newApplyHonorsTestMasters())

		// Then
		require.NoError(t, err)
		require.Len(t, honorRepo.ensureCalls, 1)
		assert.Equal(t, "称号B", honorRepo.ensureCalls[0].title)
	}
}

func TestLogRegisteredSPHonors_通常ログ形式でWarnを出力する(t *testing.T) {
	var buffer bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(original) })

	logRegisteredSPHonors(context.Background(), []registeredSPHonor{{
		ID:            10,
		ImageFilename: "sp.png",
		ImageURL:      "https://example.com/sp.png",
	}})

	logLine := buffer.String()
	assert.Contains(t, logLine, "level=WARN")
	assert.Contains(t, logLine, `msg="unknown SP honor registered"`)
	assert.Contains(t, logLine, "event="+info.UnknownSPHonorRegisteredEvent)
	assert.Contains(t, logLine, "honor_id=10")
	assert.Contains(t, logLine, "image_filename=sp.png")
	assert.True(t, strings.Contains(logLine, "image_url=https://example.com/sp.png"))
}

func TestApplyHonors_SP称号で画像URLがない場合はスキップする(t *testing.T) {
	honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
	uc := &playerDataUsecase{honorRepo: honorRepo}
	masters := newApplyHonorsTestMasters()

	skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
		"1": {Class: "sp"},
	}, masters)

	require.NoError(t, err)
	require.Len(t, skipped, 1)
	assert.Equal(t, "sp honor image_url is required", skipped[0].Reason)
	assert.Empty(t, honorRepo.ensureCalls)
	assert.Empty(t, honorRepo.assignments)
	assert.Empty(t, registered)
}

func TestApplyHonors_通常称号は入力画像URLを保存せずNULLで登録する(t *testing.T) {
	imageURL := "https://example.com/honor_bg_123.png"
	honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
	uc := &playerDataUsecase{honorRepo: honorRepo}
	masters := newApplyHonorsTestMasters()

	skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
		"1": {Title: "通常称号", Class: "normal", Img: &imageURL},
	}, masters)

	require.NoError(t, err)
	assert.Empty(t, skipped)
	require.Len(t, honorRepo.ensureCalls, 1)
	assert.Equal(t, "通常称号", honorRepo.ensureCalls[0].title)
	assert.Nil(t, honorRepo.ensureCalls[0].imageURL)
	assert.Empty(t, registered)
}

func TestApplyHonors_お気に入りからランダムのスロットは更新しない(t *testing.T) {
	honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
	uc := &playerDataUsecase{honorRepo: honorRepo}
	masters := newApplyHonorsTestMasters()

	skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, map[string]PlayerDataHonorPayload{
		"1": {Title: "お気に入りからランダム", Class: "normal"},
		"2": {Title: "更新する称号", Class: "normal"},
	}, masters)

	require.NoError(t, err)
	assert.Empty(t, skipped)
	assert.Equal(t, []int{1}, honorRepo.preservedSlots)
	require.Len(t, honorRepo.ensureCalls, 1)
	assert.Equal(t, "更新する称号", honorRepo.ensureCalls[0].title)
	require.Len(t, honorRepo.assignments, 1)
	assert.Equal(t, 2, honorRepo.assignments[0].Slot)
	assert.Empty(t, registered)
}

func TestApplyHonors_枠番号と称号クラスが不正な場合は読み飛ばす(t *testing.T) {
	tests := []struct {
		name string
		// Given: 1件だけ渡す称号ペイロード
		honors map[string]PlayerDataHonorPayload
		// Then: 期待する結果
		wantSkippedReason string
		wantEnsureCount   int
		wantAssignCount   int
		wantAssignSlot    int
	}{
		{
			name:              "枠番号1は有効な最小値として登録する",
			honors:            map[string]PlayerDataHonorPayload{"1": {Title: "境界最小", Class: "normal"}},
			wantSkippedReason: "",
			wantEnsureCount:   1,
			wantAssignCount:   1,
			wantAssignSlot:    1,
		},
		{
			name:              "枠番号3は有効な最大値として登録する",
			honors:            map[string]PlayerDataHonorPayload{"3": {Title: "境界最大", Class: "normal"}},
			wantSkippedReason: "",
			wantEnsureCount:   1,
			wantAssignCount:   1,
			wantAssignSlot:    3,
		},
		{
			name:              "枠番号0は範囲外で読み飛ばす",
			honors:            map[string]PlayerDataHonorPayload{"0": {Title: "範囲外", Class: "normal"}},
			wantSkippedReason: "slot out of range: 0",
			wantEnsureCount:   0,
			wantAssignCount:   0,
		},
		{
			name:              "枠番号4は範囲外で読み飛ばす",
			honors:            map[string]PlayerDataHonorPayload{"4": {Title: "範囲外", Class: "normal"}},
			wantSkippedReason: "slot out of range: 4",
			wantEnsureCount:   0,
			wantAssignCount:   0,
		},
		{
			name:              "数値でない枠番号は読み飛ばす",
			honors:            map[string]PlayerDataHonorPayload{"abc": {Title: "数値でない枠", Class: "normal"}},
			wantSkippedReason: "invalid slot abc",
			wantEnsureCount:   0,
			wantAssignCount:   0,
		},
		{
			name:              "未知の称号クラスは読み飛ばす",
			honors:            map[string]PlayerDataHonorPayload{"2": {Title: "未知クラス", Class: "unknown"}},
			wantSkippedReason: "honor_type not found: unknown",
			wantEnsureCount:   0,
			wantAssignCount:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
			uc := &playerDataUsecase{honorRepo: honorRepo}
			masters := newApplyHonorsTestMasters()

			// When
			skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, tt.honors, masters)

			// Then
			require.NoError(t, err)
			// 称号が1件でも渡された場合は既存称号の削除が走るため、読み飛ばし時も削除は1回行われる。
			assert.Equal(t, 1, honorRepo.deleteCount)
			assert.Empty(t, registered)
			assert.Len(t, honorRepo.ensureCalls, tt.wantEnsureCount)
			assert.Len(t, honorRepo.assignments, tt.wantAssignCount)
			if tt.wantSkippedReason == "" {
				assert.Empty(t, skipped)
				require.Len(t, honorRepo.assignments, 1)
				assert.Equal(t, tt.wantAssignSlot, honorRepo.assignments[0].Slot)
				return
			}
			require.Len(t, skipped, 1)
			assert.Equal(t, "honor", skipped[0].RecordType)
			assert.Equal(t, tt.wantSkippedReason, skipped[0].Reason)
		})
	}
}

func TestApplyHonors_称号なしでは既存の称号を削除しない(t *testing.T) {
	// Given
	honorRepo := &stubHonorRepositoryForApplyHonorsTest{}
	uc := &playerDataUsecase{honorRepo: honorRepo}
	masters := newApplyHonorsTestMasters()

	// When
	skipped, registered, err := uc.applyHonors(context.Background(), nil, 100, nil, masters)

	// Then
	// 称号が1件も渡されない場合は削除も登録も行わず、既存の称号を残す。
	require.NoError(t, err)
	assert.Empty(t, skipped)
	assert.Empty(t, registered)
	assert.Equal(t, 0, honorRepo.deleteCount)
	assert.Empty(t, honorRepo.ensureCalls)
	assert.Empty(t, honorRepo.assignments)
}

func TestNewPlayerDataUsecase_PlayerRecRepoがnilの場合はpanicする(t *testing.T) {
	assert.PanicsWithValue(t, "player record repository is required", func() {
		newPlayerDataUsecaseForTest(nil, nil, nil, nil, nil, nil, nil, nil, nil)
	})
}

type honorEnsureCallForApplyHonorsTest struct {
	title       string
	honorTypeID int
	imageURL    *string
}

type stubHonorRepositoryForApplyHonorsTest struct {
	deleteCount    int
	preservedSlots []int
	ensureCalls    []honorEnsureCallForApplyHonorsTest
	assignments    []repository.HonorAssignment
	nextHonorID    int
	existing       bool
	ensureErr      error
	assignErr      error
}

func (s *stubHonorRepositoryForApplyHonorsTest) FindAll(_ context.Context, _ repository.Executor) ([]*entity.Honor, error) {
	return []*entity.Honor{}, nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) FindByID(_ context.Context, _ repository.Executor, _ int) (*entity.Honor, error) {
	return nil, repository.ErrHonorNotFound
}

func (s *stubHonorRepositoryForApplyHonorsTest) Create(_ context.Context, _ repository.Executor, honor *entity.Honor) (*entity.Honor, error) {
	return honor, nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) Save(_ context.Context, _ repository.Executor, _ *entity.Honor) error {
	return nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) Delete(_ context.Context, _ repository.Executor, _ int) error {
	return nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) EnsureHonor(_ context.Context, _ repository.Executor, title string, honorTypeID int, imageURL *string) (repository.HonorEnsureResult, error) {
	s.ensureCalls = append(s.ensureCalls, honorEnsureCallForApplyHonorsTest{
		title:       title,
		honorTypeID: honorTypeID,
		imageURL:    imageURL,
	})
	if s.ensureErr != nil {
		return repository.HonorEnsureResult{}, s.ensureErr
	}
	s.nextHonorID++
	return repository.HonorEnsureResult{ID: s.nextHonorID, ImageURLRegistered: imageURL != nil && !s.existing}, nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) DeletePlayerHonors(_ context.Context, _ repository.Executor, _ int) error {
	s.deleteCount++
	return nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) DeletePlayerHonorsExceptSlots(_ context.Context, _ repository.Executor, _ int, preservedSlots []int) error {
	s.deleteCount++
	s.preservedSlots = append(s.preservedSlots, preservedSlots...)
	return nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) BulkAssignHonors(_ context.Context, _ repository.Executor, assignments []repository.HonorAssignment) error {
	if s.assignErr != nil {
		return s.assignErr
	}
	s.assignments = append(s.assignments, assignments...)
	return nil
}

func (s *stubHonorRepositoryForApplyHonorsTest) ensureImageURLs() []string {
	imageURLs := make([]string, 0, len(s.ensureCalls))
	for _, call := range s.ensureCalls {
		if call.imageURL == nil {
			imageURLs = append(imageURLs, "")
			continue
		}
		imageURLs = append(imageURLs, *call.imageURL)
	}
	return imageURLs
}

func (s *stubHonorRepositoryForApplyHonorsTest) ensureTitles() []string {
	titles := make([]string, 0, len(s.ensureCalls))
	for _, call := range s.ensureCalls {
		titles = append(titles, call.title)
	}
	return titles
}

func newApplyHonorsTestMasters() *playerDataMaster {
	return &playerDataMaster{
		PlayerDataMasters: &domainmasterdata.PlayerDataMasters{
			HonorTypes: map[string]mastervo.HonorType{
				"normal": {ID: 1, Name: "normal"},
				"sp":     {ID: 11, Name: "sp"},
			},
		},
	}
}

func TestCalculateOverpowerSummaryFromPlayerRecords(t *testing.T) {
	t.Run("ChartDifficultyがnilのレコードをスキップしWARNログを出力する", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_000_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(10.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID: 1,
				ChartID:  10,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "テスト曲1"},
				Chart:    &entity.Chart{ID: 10, Const: chartConst},
			},
			{
				PlayerID: 1,
				ChartID:  11,
				Score:    recordScore,
				Song:     &entity.Song{ID: 101, Title: "テスト曲2"},
				Chart:    &entity.Chart{ID: 11, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   1,
					Name: "MASTER",
				},
			},
		}

		lockedSongs := []*entity.PlayerLockedSong{
			{PlayerID: 1, SongID: 200, IsUltima: false},
		}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// スコア 1,000,000・譜面定数 10.0・コンボランプなしの単曲OPは、仕様 (docs/overpower_calculation.md §1 の SS の式)
		// より (10.0+1)×5+0=55.0。難易度欠損の1件が外れて解禁済み1件だけ残るため、合計 55.0、分母 100.0 に対する割合も 55.0 になる。
		assert.InDelta(t, 55.0, *result.Value, 0.0001)
		assert.InDelta(t, 55.0, *result.Percent, 0.0001)

		logOutput := logBuffer.String()
		assert.Contains(t, logOutput, "level=WARN")
		assert.Contains(t, logOutput, "skipped player records during overpower recalculation")
		assert.Contains(t, logOutput, "chart_difficulty_nil")
	})

	t.Run("ロック楽曲のレコードをスキップしてもWARNログは出力しない", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_000_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(10.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID: 1,
				ChartID:  10,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "ロック曲"},
				Chart:    &entity.Chart{ID: 10, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   1,
					Name: "MASTER",
				},
			},
			{
				PlayerID: 1,
				ChartID:  11,
				Score:    recordScore,
				Song:     &entity.Song{ID: 101, Title: "通常曲"},
				Chart:    &entity.Chart{ID: 11, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   1,
					Name: "MASTER",
				},
			},
		}

		lockedSongs := []*entity.PlayerLockedSong{
			{PlayerID: 1, SongID: 100, IsUltima: false},
		}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// ロック曲 (SongID=100) が外れて通常曲 (SongID=101、単曲OP 55.0) だけ残るため、合計 55.0、割合 55.0 になる。
		// ロック判定が無効になると2楽曲合算で 110.0 になるため、この固定値でリグレッションを検知できる。
		assert.InDelta(t, 55.0, *result.Value, 0.0001)
		assert.InDelta(t, 55.0, *result.Percent, 0.0001)

		logOutput := logBuffer.String()
		assert.NotContains(t, logOutput, "skipped player records during overpower recalculation")
	})

	t.Run("異常なスキップと混在してもロック楽曲はWARNログに含めない", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_000_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(10.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID: 1,
				ChartID:  10,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "ロック曲"},
				Chart:    &entity.Chart{ID: 10, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   1,
					Name: "MASTER",
				},
			},
			{
				PlayerID: 1,
				ChartID:  11,
				Score:    recordScore,
				Song:     &entity.Song{ID: 101, Title: "難易度欠損曲"},
				Chart:    &entity.Chart{ID: 11, Const: chartConst},
			},
		}
		lockedSongs := []*entity.PlayerLockedSong{
			{PlayerID: 1, SongID: 100, IsUltima: false},
		}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// ロック曲は静かに外れ、難易度欠損の記録も外れるため集計対象が残らず、合計 0.0、割合 0.0 になる。
		// ロック判定が無効になるとロック曲の 55.0 が残るため、この固定値でリグレッションを検知できる。
		assert.InDelta(t, 0.0, *result.Value, 0.0001)
		assert.InDelta(t, 0.0, *result.Percent, 0.0001)
		logOutput := logBuffer.String()
		assert.Contains(t, logOutput, "level=WARN")
		assert.Contains(t, logOutput, "chart_difficulty_nil")
		assert.NotContains(t, logOutput, "locked_song")
	})

	t.Run("ULTIMAのロック楽曲も正しくスキップする", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_000_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(10.0)
		require.NoError(t, err)
		ultimaConst, err := chartconstant.NewChartConstant(12.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID: 1,
				ChartID:  10,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "ULTIMA曲"},
				Chart:    &entity.Chart{ID: 10, Const: ultimaConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   5,
					Name: "ULTIMA",
				},
			},
			{
				PlayerID: 1,
				ChartID:  11,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "ULTIMA曲"},
				Chart:    &entity.Chart{ID: 11, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   1,
					Name: "MASTER",
				},
			},
		}

		lockedSongs := []*entity.PlayerLockedSong{
			{PlayerID: 1, SongID: 100, IsUltima: true},
		}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// ULTIMA 限定ロックでは ULTIMA 記録だけが外れ、同曲の MASTER 記録 (単曲OP 55.0) が残る。
		// 同一楽曲内は最高値1件の採用のため、合計 55.0、割合 55.0 になる。
		// ULTIMA 限定ロックが通常譜面に波及すると 0.0 に、ULTIMA 記録 (定数 12.0、単曲OP 65.0) が
		// 除かれないと 65.0 になるため、この固定値で両方向のリグレッションを検知できる。
		assert.InDelta(t, 55.0, *result.Value, 0.0001)
		assert.InDelta(t, 55.0, *result.Percent, 0.0001)

		logOutput := logBuffer.String()
		assert.NotContains(t, logOutput, "skipped player records during overpower recalculation")
	})

	t.Run("ロック楽曲がない場合はスキップ処理をバイパスする", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_000_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(10.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID: 1,
				ChartID:  10,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "通常曲"},
				Chart:    &entity.Chart{ID: 10, Const: chartConst},
			},
		}

		lockedSongs := []*entity.PlayerLockedSong{}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// 未解禁設定がない場合は判定をバイパスするため、難易度欠損の記録も集計に含まれる。
		// 単曲OP 55.0 の1件だけなので合計 55.0、割合 55.0 になり、WARN も出ない。
		// バイパスが外れると 0.0 になり WARN が出るため、この固定値でリグレッションを検知できる。
		assert.InDelta(t, 55.0, *result.Value, 0.0001)
		assert.InDelta(t, 55.0, *result.Percent, 0.0001)

		logOutput := logBuffer.String()
		assert.NotContains(t, logOutput, "skipped player records during overpower recalculation")
		assert.NotContains(t, logOutput, "chart_difficulty_nil")
		assert.NotContains(t, logOutput, "locked_song")
	})

	t.Run("スキップレコードが空の場合はWARNログを出力しない", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_000_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(10.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID: 1,
				ChartID:  10,
				Score:    recordScore,
				Song:     &entity.Song{ID: 100, Title: "通常曲"},
				Chart:    &entity.Chart{ID: 10, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{
					ID:   1,
					Name: "MASTER",
				},
			},
		}

		lockedSongs := []*entity.PlayerLockedSong{
			{PlayerID: 1, SongID: 200, IsUltima: false},
		}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// 除外が1件もない通常曲1件 (単曲OP 55.0) のため、合計 55.0、割合 55.0 になり、WARN は出ない。
		assert.InDelta(t, 55.0, *result.Value, 0.0001)
		assert.InDelta(t, 55.0, *result.Percent, 0.0001)

		logOutput := logBuffer.String()
		assert.NotContains(t, logOutput, "skipped player records during overpower recalculation")
	})

	t.Run("通常譜面群が未解禁の楽曲はULTIMA記録もスキップする", func(t *testing.T) {
		// Given
		logBuffer := captureDefaultSlog(t)
		recordScore, err := score.NewScore(1_010_000)
		require.NoError(t, err)
		chartConst, err := chartconstant.NewChartConstant(15.0)
		require.NoError(t, err)

		records := []*entity.PlayerRecord{
			{
				PlayerID:        1,
				ChartID:         10,
				Score:           recordScore,
				Song:            &entity.Song{ID: 100, Title: "通常譜面未解禁曲"},
				Chart:           &entity.Chart{ID: 10, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{ID: 5, Name: info.DifficultyNameUltima},
			},
			{
				PlayerID:        1,
				ChartID:         11,
				Score:           recordScore,
				Song:            &entity.Song{ID: 101, Title: "解禁済み曲"},
				Chart:           &entity.Chart{ID: 11, Const: chartConst},
				ChartDifficulty: &entity.ChartDifficulty{ID: 4, Name: "MASTER"},
			},
		}

		lockedSongs := []*entity.PlayerLockedSong{
			{PlayerID: 1, SongID: 100, IsUltima: false},
		}

		// When
		result, err := calculateOverpowerSummaryFromPlayerRecords(context.Background(), records, lockedSongs, 100.0)

		// Then
		require.NoError(t, err)
		require.NotNil(t, result.Value)
		require.NotNil(t, result.Percent)
		// スコア 1,010,000 は理論値のため、仕様 (docs/overpower_calculation.md §2 の AJC 簡略式)
		// より (15.0+3)×5=90.0。通常譜面群未解禁では ULTIMA 記録も外れるため、解禁済み曲の 90.0 だけが残る。
		// ロック判定が無効になると2楽曲合算で 180.0 になるため、この固定値でリグレッションを検知できる。
		assert.InDelta(t, 90.0, *result.Value, 0.0001)
		assert.InDelta(t, 90.0, *result.Percent, 0.0001)
		assert.NotContains(t, logBuffer.String(), "skipped player records during overpower recalculation")
	})
}
