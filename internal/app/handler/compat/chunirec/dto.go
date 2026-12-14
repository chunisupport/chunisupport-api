package chunirec

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/domain/service"
	"github.com/chunisupport/chunisupport-api/internal/dto"
	"github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/infra/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// MusicShowAllResponse は全楽曲情報のレスポンスを表します
type MusicShowAllResponse []*MusicItemDTO

// MusicItemDTO は個々の楽曲情報を表します
type MusicItemDTO struct {
	Meta MusicMetaDTO `json:"meta"`
	Data MusicDataDTO `json:"data"`
}

// MusicMetaDTO は楽曲のメタデータを表します
type MusicMetaDTO struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Genre   *string  `json:"genre"`
	Artist  string   `json:"artist"`
	Release *string  `json:"release"`
	BPM     *float64 `json:"bpm"`
}

// MusicDataDTO は楽曲の譜面データを表します
type MusicDataDTO struct {
	BAS *ChartDataDTO `json:"BAS,omitempty"`
	ADV *ChartDataDTO `json:"ADV,omitempty"`
	EXP *ChartDataDTO `json:"EXP,omitempty"`
	MAS *ChartDataDTO `json:"MAS,omitempty"`
	ULT *ChartDataDTO `json:"ULT,omitempty"`
}

// ChartDataDTO は個々の譜面情報を表します
type ChartDataDTO struct {
	Level          float64 `json:"level"`
	Const          float64 `json:"const"`
	MaxCombo       *int    `json:"maxcombo"`
	IsConstUnknown bool    `json:"is_const_unknown"`
}

// RecordsShowAllResponse は通常譜面のプレイヤーレコード一覧レスポンスを表します。
type RecordsShowAllResponse struct {
	Records []*RecordItemDTO `json:"records"`
}

// RecordItemDTO はchunirec互換の譜面別プレイヤーレコードを表します。
type RecordItemDTO struct {
	ID             string  `json:"id"`
	Diff           string  `json:"diff"`
	Level          float64 `json:"level"`
	Title          string  `json:"title"`
	Const          float64 `json:"const"`
	Score          uint32  `json:"score"`
	Rating         float64 `json:"rating"`
	IsConstUnknown bool    `json:"is_const_unknown"`
	IsClear        bool    `json:"is_clear"`
	IsFullCombo    bool    `json:"is_fullcombo"`
	IsAllJustice   bool    `json:"is_alljustice"`
	IsFullChain    bool    `json:"is_fullchain"`
	Genre          string  `json:"genre"`
	UpdatedAt      string  `json:"updated_at"`
	IsPlayed       bool    `json:"is_played"`
}

// ToMusicShowAllResponse はドメインエンティティのリストをDTOに変換します
func ToMusicShowAllResponse(songs []*entity.Song, masters *domainmasterdata.SongMasters) MusicShowAllResponse {
	response := make(MusicShowAllResponse, 0, len(songs))
	var genres map[int]string
	if masters != nil {
		genres = masters.GenreNamesByID
	}

	for _, s := range songs {
		item := toMusicItemDTO(s, genres)
		response = append(response, item)
	}

	return response
}

// ToMusicShowResponse は単一のドメインエンティティをDTOに変換します（配列ではなくオブジェクトを返す）
func ToMusicShowResponse(song *entity.Song, masters *domainmasterdata.SongMasters) *MusicItemDTO {
	var genres map[int]string
	if masters != nil {
		genres = masters.GenreNamesByID
	}

	return toMusicItemDTO(song, genres)
}

// ToRecordsShowAllResponse は通常譜面のプレイヤーレコードをchunirec互換形式に変換します。
func ToRecordsShowAllResponse(records []*dto.PlayerRecordDTO, genresBySongID map[string]string, location *time.Location) *RecordsShowAllResponse {
	response := &RecordsShowAllResponse{
		Records: make([]*RecordItemDTO, 0, len(records)),
	}

	for _, record := range records {
		if record == nil || !record.IsPlayed || record.UpdatedAt == nil {
			continue
		}

		response.Records = append(response.Records, &RecordItemDTO{
			ID:             record.ID,
			Diff:           toChunirecDifficulty(record.Difficulty),
			Level:          calculateLevel(record.Const.Float64()),
			Title:          record.Title,
			Const:          record.Const.Float64(),
			Score:          record.Score,
			Rating:         record.Rating,
			IsConstUnknown: record.IsConstUnknown,
			IsClear:        isClearLamp(record.ClearLamp),
			IsFullCombo:    isFullCombo(record.ComboLamp),
			IsAllJustice:   isAllJustice(record.ComboLamp),
			IsFullChain:    record.FullChain != nil,
			Genre:          compatibleGenreName(genresBySongID[record.ID]),
			UpdatedAt:      record.UpdatedAt.In(location).Format("2006-01-02T15:04:05-0700"),
			IsPlayed:       true,
		})
	}

	return response
}

func toChunirecDifficulty(difficulty string) string {
	switch strings.ToUpper(difficulty) {
	case "BASIC", "BAS":
		return "BAS"
	case "ADVANCED", "ADV":
		return "ADV"
	case "EXPERT", "EXP":
		return "EXP"
	case "MASTER", "MAS":
		return "MAS"
	case "ULTIMA", "ULT":
		return "ULT"
	default:
		return ""
	}
}

func isFullCombo(comboLamp *string) bool {
	if comboLamp == nil {
		return false
	}
	return *comboLamp == "FULL COMBO" || *comboLamp == "ALL JUSTICE"
}

func isAllJustice(comboLamp *string) bool {
	return comboLamp != nil && *comboLamp == "ALL JUSTICE"
}

// isClearLamp はFAILEDとクリア系ランプを区別して互換APIのis_clearを判定します。
func isClearLamp(clearLamp *string) bool {
	if clearLamp == nil {
		return false
	}

	switch *clearLamp {
	case "FAILED":
		return false
	case "CLEAR", "HARD", "BRAVE", "ABSOLUTE", "CATASTROPHY":
		return true
	default:
		return false
	}
}

// toMusicItemDTO は1曲のSongをMusicItemDTOに変換する内部ヘルパー関数です
func toMusicItemDTO(s *entity.Song, genres map[int]string) *MusicItemDTO {
	item := &MusicItemDTO{
		Meta: MusicMetaDTO{
			ID:      s.DisplayID,
			Title:   s.Title,
			Artist:  s.Artist,
			Release: nil,
			BPM:     nil,
		},
		Data: MusicDataDTO{},
	}

	if s.GenreID != nil {
		if genreName, ok := genres[*s.GenreID]; ok {
			genreName = compatibleGenreName(genreName)
			item.Meta.Genre = &genreName
		}
	}
	if s.ReleasedAt != nil {
		dateStr := s.ReleasedAt.Format("2006-01-02")
		item.Meta.Release = &dateStr
	}
	if s.BPM != nil {
		bpmVal := float64(*s.BPM)
		item.Meta.BPM = &bpmVal
	}

	for _, c := range s.Charts {
		chartDTO := &ChartDataDTO{
			Const:          c.Const.Float64(),
			IsConstUnknown: c.IsConstUnknown,
			Level:          calculateLevel(c.Const.Float64()),
		}

		if c.Notes != nil {
			maxCombo := int(*c.Notes)
			chartDTO.MaxCombo = &maxCombo
		}

		switch c.DifficultyID {
		case 1:
			item.Data.BAS = chartDTO
		case 2:
			item.Data.ADV = chartDTO
		case 3:
			item.Data.EXP = chartDTO
		case 4:
			item.Data.MAS = chartDTO
		case 5:
			item.Data.ULT = chartDTO
		}
	}

	return item
}

func compatibleGenreName(name string) string {
	if name == masterGenrePOPSAndAnime {
		return compatibleGenrePOPSAndAnime
	}
	return name
}

// calculateLevel は定数から表記レベルを計算します
// .0 ~ .4 -> .0
// .5 ~ .9 -> .5
func calculateLevel(constant float64) float64 {
	intPart := math.Floor(constant)
	fracPart := constant - intPart

	if fracPart >= 0.5 {
		return intPart + 0.5
	}
	return intPart
}

// ChunirecUserDTO はchunirec互換のユーザープロフィールを表します
type ChunirecUserDTO struct {
	UserID          int     `json:"user_id"`
	PlayerName      string  `json:"player_name"`
	Title           *string `json:"title"`
	TitleRarity     *string `json:"title_rarity"`
	Level           int     `json:"level"`
	Rating          *string `json:"rating"`
	RatingMax       *string `json:"rating_max"`
	ClassEmblem     *string `json:"classemblem"`
	ClassEmblemBase *string `json:"classemblem_base"`
	IsJoinedTeam    *bool   `json:"is_joined_team"` // 常にnil（ChuniSupportでは保持しない）
	UpdatedAt       string  `json:"updated_at"`
}

// ToChunirecUserDTO は内部APIのUserProfileWithRecordsDTOをchunirec互換形式に変換します
func ToChunirecUserDTO(profile *api_internal.UserProfileWithRecordsDTO, masterCache *masterdata.Cache, location *time.Location) *ChunirecUserDTO {
	if profile == nil || profile.Player == nil {
		return nil
	}

	dto := &ChunirecUserDTO{
		UserID:       undisclosedUserID,
		PlayerName:   profile.Player.Name,
		Level:        profile.Player.Level,
		IsJoinedTeam: nil, // ChuniSupportでは保持しないデータ
		UpdatedAt:    profile.Player.UpdatedAt.In(location).Format("2006-01-02T15:04:05-07:00"),
	}

	if profile.Player.Rating != nil {
		ratingStr := formatRating(*profile.Player.Rating)
		dto.Rating = &ratingStr
		dto.RatingMax = &ratingStr
	}

	if profile.Player.ClassEmblemID != nil && masterCache != nil {
		emblemName := masterCache.GetClassEmblemNameByID(*profile.Player.ClassEmblemID)
		if emblemName != "" {
			dto.ClassEmblem = &emblemName
		}
	}

	if profile.Player.ClassEmblemBaseID != nil && masterCache != nil {
		emblemBaseName := masterCache.GetClassEmblemBaseNameByID(*profile.Player.ClassEmblemBaseID)
		if emblemBaseName != "" {
			dto.ClassEmblemBase = &emblemBaseName
		}
	}

	if len(profile.Player.Honors) > 0 {
		for _, honor := range profile.Player.Honors {
			if honor.Slot == 1 {
				dto.Title = &honor.Name
				rarity := honor.TypeName
				if rarity == "platina" {
					rarity = "platinum"
				}
				dto.TitleRarity = &rarity
				break
			}
		}
	}

	return dto
}

// formatRating はレーティングを小数点以下2桁の文字列にフォーマットします
func formatRating(rating float64) string {
	return formatFloat(rating, 2)
}

// formatFloat は浮動小数点数を指定した小数点以下の桁数で文字列にフォーマットします
func formatFloat(value float64, precision int) string {
	return fmt.Sprintf("%.*f", precision, value)
}

func ToChunirecProfileDTO(profile *repository.ChunirecProfile, masterCache *masterdata.Cache, location *time.Location) *ChunirecUserDTO {
	if profile == nil {
		return nil
	}
	player := &dto.PlayerDTO{
		Name: profile.Name, Level: profile.Level, Rating: profile.Rating,
		ClassEmblemID: profile.ClassEmblemID, ClassEmblemBaseID: profile.ClassEmblemBaseID, UpdatedAt: profile.UpdatedAt,
	}
	if profile.Title != nil && profile.TitleRarity != nil {
		player.Honors = []*dto.HonorDTO{{Slot: 1, Name: *profile.Title, TypeName: *profile.TitleRarity}}
	}
	return ToChunirecUserDTO(&api_internal.UserProfileWithRecordsDTO{Player: player}, masterCache, location)
}

func ToChunirecRecordsResponse(records []*usecase.ChunirecRecordOutput, location *time.Location) *RecordsShowAllResponse {
	values := make([]*dto.PlayerRecordDTO, 0, len(records))
	genres := make(map[string]string, len(records))
	for _, record := range records {
		values = append(values, &dto.PlayerRecordDTO{
			ID: record.ID, Title: record.Title, Difficulty: record.Difficulty, Const: record.Const,
			IsConstUnknown: record.IsConstUnknown, Score: record.Score, Rating: record.Rating,
			ClearLamp: record.ClearLamp, ComboLamp: record.ComboLamp, FullChain: record.FullChain,
			UpdatedAt: &record.UpdatedAt, IsPlayed: !record.UpdatedAt.IsZero(),
		})
		genres[record.ID] = record.Genre
	}
	return ToRecordsShowAllResponse(values, genres, location)
}

// RatingDataResponse はchunirec互換のレーティング枠を表します。
// 現行の公式レーティングは「BEST枠30件＋新曲枠20件」のため、互換元のキーは残したまま
// 新曲枠を new / new_candidate として追加します。RECENT枠は既存クライアントが落ちないよう null で形だけ残します。
type RatingDataResponse struct {
	Best             RatingSlotDTO    `json:"best"`
	Recent           RatingSlotDTO    `json:"recent"`
	BestCandidate    RatingEntriesDTO `json:"best_candidate"`
	BestCandidateSSS RatingEntriesDTO `json:"best_candidate_sss"`
	BestOutside      RatingEntriesDTO `json:"best_outside"`
	New              RatingSlotDTO    `json:"new"`
	NewCandidate     RatingEntriesDTO `json:"new_candidate"`
}

// RatingSlotDTO は平均値を持つ本枠です。件数に満たない分は null で埋めます。
type RatingSlotDTO struct {
	Value   *float64         `json:"value"`
	Entries []*RecordItemDTO `json:"entries"`
}

// RatingEntriesDTO は平均値を持たない候補枠です。
type RatingEntriesDTO struct {
	Entries []*RecordItemDTO `json:"entries"`
}

// ToRatingDataResponse はレーティング枠をchunirec互換形式に変換します。
func ToRatingDataResponse(output *usecase.UserProfileRatingViewOutput, masters *domainmasterdata.SongMasters, location *time.Location) *RatingDataResponse {
	var genreNames map[int]string
	if masters != nil {
		genreNames = masters.GenreNamesByID
	}
	var bestAverage, newAverage *float64
	if output.Player != nil && output.Player.Player != nil {
		bestAverage, newAverage = output.Player.Player.BestAverageRating, output.Player.Player.NewAverageRating
	}
	records := &usecase.UserRatingRecordOutput{}
	if output.Records != nil {
		records = output.Records
	}

	best := make([]service.RatingSlotRecord, 0, len(records.Best))
	for _, record := range records.Best {
		best = append(best, toRatingSlotRecord(record))
	}
	// 互換元の best_candidate_sss は「SSSを達成すればBEST枠に入る候補」なので、公式の候補枠をその条件で絞ります。
	sssCandidates := slices.DeleteFunc(slices.Clone(records.BestCandidate), func(record *usecase.PlayerRecordOutput) bool {
		return !service.EntersMainSlotAt(toRatingSlotRecord(record), best, constants.BestSlotMaxCount, constants.SSSScore)
	})
	candidates := toRatingRecordItems(records.BestCandidate, genreNames, location)
	// 公式の候補枠はBEST枠外の譜面なので、互換元の best_outside にも同じ内容を返します。
	return &RatingDataResponse{
		Best:             RatingSlotDTO{Value: bestAverage, Entries: padRatingEntries(toRatingRecordItems(records.Best, genreNames, location), constants.BestSlotMaxCount)},
		Recent:           RatingSlotDTO{Entries: make([]*RecordItemDTO, recentSlotCount)},
		BestCandidate:    RatingEntriesDTO{Entries: candidates},
		BestCandidateSSS: RatingEntriesDTO{Entries: toRatingRecordItems(sssCandidates, genreNames, location)},
		BestOutside:      RatingEntriesDTO{Entries: candidates},
		New:              RatingSlotDTO{Value: newAverage, Entries: padRatingEntries(toRatingRecordItems(records.New, genreNames, location), constants.NewSlotMaxCount)},
		NewCandidate:     RatingEntriesDTO{Entries: toRatingRecordItems(records.NewCandidate, genreNames, location)},
	}
}

func toRatingSlotRecord(record *usecase.PlayerRecordOutput) service.RatingSlotRecord {
	return service.RatingSlotRecord{Score: uint32(record.Score), ChartConst: record.Chart.Const.Float64()}
}

func toRatingRecordItems(records []*usecase.PlayerRecordOutput, genreNames map[int]string, location *time.Location) []*RecordItemDTO {
	values := make([]*dto.PlayerRecordDTO, 0, len(records))
	genres := make(map[string]string, len(records))
	for _, record := range records {
		value := dto.ToPlayerRecordDTO(record.PlayerRecord)
		if record.Song != nil && record.Song.GenreID != nil {
			genres[value.ID] = genreNames[*record.Song.GenreID]
		}
		values = append(values, value)
	}
	return ToRecordsShowAllResponse(values, genres, location).Records
}

// padRatingEntries は互換元と同じく、本枠の件数に満たない分を null で埋めます。
func padRatingEntries(entries []*RecordItemDTO, count int) []*RecordItemDTO {
	return append(entries, make([]*RecordItemDTO, max(0, count-len(entries)))...)
}

// 旧ルートの文字列型を維持しながら、共通のプロフィール項目を同じ形式で返します。
type ChunirecRecordsProfileDTO struct {
	*ChunirecUserDTO
	Rating    *float64 `json:"rating"`
	RatingMax *float64 `json:"rating_max"`
}

func ToChunirecRecordsProfileDTO(profile *repository.ChunirecProfile, masterCache *masterdata.Cache, location *time.Location) *ChunirecRecordsProfileDTO {
	if profile == nil {
		return nil
	}
	legacy := ToChunirecProfileDTO(profile, masterCache, location)
	var rating *float64
	if profile.Rating != nil {
		// 二進浮動小数点の誤差で、2桁の保存値がさらに切り捨てられることを防ぎます。
		value := math.Floor(*profile.Rating*profileRatingScale+profileRatingEpsilon) / profileRatingScale
		rating = &value
	}
	return &ChunirecRecordsProfileDTO{
		ChunirecUserDTO: legacy,
		Rating:          rating,
		RatingMax:       rating,
	}
}

// ChunirecUserShowDTO は users/show の応答です。
// 既存利用者向けのプロフィール項目はそのまま残し、互換元 users/show のアカウント情報を足しています。
// ChuniSupport に対応するデータがない項目は null で返します。
type ChunirecUserShowDTO struct {
	*ChunirecUserDTO
	UserName        string  `json:"user_name"`
	Lang            *string `json:"lang"`
	IsProtected     *bool   `json:"is_protected"`
	UserDescription *string `json:"user_description"`
	DefaultRegion   *string `json:"default_region"`
}

func ToChunirecUserShowDTO(profile *repository.ChunirecProfile, username string, masterCache *masterdata.Cache, location *time.Location) *ChunirecUserShowDTO {
	if profile == nil {
		return nil
	}
	return &ChunirecUserShowDTO{
		ChunirecUserDTO: ToChunirecProfileDTO(profile, masterCache, location),
		UserName:        username,
	}
}
