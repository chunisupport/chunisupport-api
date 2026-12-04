package api_internal

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

type playerDataRequest struct {
	AppVersion   string                            `json:"app_ver"`
	Name         string                            `json:"name"`
	Level        int                               `json:"level"`
	Rating       *float64                          `json:"rating"`
	LastPlayed   string                            `json:"last_played"`
	Overpower    playerDataOverpowerRequest        `json:"overpower"`
	ClassEmblem  playerDataClassRequest            `json:"class_emblem"`
	Possession   string                            `json:"possession"`
	Team         playerDataTeamRequest             `json:"team"`
	Honors       map[string]playerDataHonorRequest `json:"honors"`
	Scores       playerDataScoreRequest            `json:"scores"`
	ScoreHistory []playerDataPlayLogRequest        `json:"score_history"`
	UpdatedAt    string                            `json:"updated_at"`
	// ResearchPlayerID は譜面定数調査用のIDです。
	ResearchPlayerID string `json:"research_player_id"`
}
type playerDataOverpowerRequest struct {
	Value      *float64 `json:"value"`
	Percentage *float64 `json:"percentage"`
}
type playerDataClassRequest struct {
	MedalClass string `json:"medal_class"`
	BaseClass  string `json:"base_class"`
}
type playerDataTeamRequest struct {
	Name  string `json:"name"`
	Color string `json:"color"`
	Code  string `json:"code"`
}
type playerDataHonorRequest struct {
	Title string  `json:"title"`
	Class string  `json:"class"`
	Img   *string `json:"img_url"`
}
type playerDataScoreRequest struct {
	Standard  []playerDataScoreEntryRequest  `json:"standard"`
	Worldsend []playerDataScoreEntryRequest  `json:"worldsend"`
	Course    []playerDataCourseEntryRequest `json:"course"`
}
type playerDataCourseEntryRequest struct {
	Score   int    `json:"score"`
	IsClear bool   `json:"is_clear"`
	ComboLv int    `json:"cmb_lv"`
	Idx     string `json:"idx"`
}
type playerDataScoreEntryRequest struct {
	Diff      string  `json:"diff"`
	Idx       string  `json:"idx"`
	Score     int     `json:"score"`
	ClearLamp *string `json:"clear_lamp"`
	ComboLv   *int    `json:"cmb_lv"`
	FullChain *int    `json:"fch_lv"`
	Slot      *string `json:"slot"`
	Order     *int    `json:"order"`
}

type playerDataPlayLogRequest struct {
	Title     string  `json:"title"`
	Diff      string  `json:"diff"`
	Jacket    *string `json:"jacket_img_id"`
	Score     *int    `json:"score"`
	ClearLamp *string `json:"clear_lamp"`
	ComboLv   *int    `json:"cmb_lv"`
	FullChain *int    `json:"fch_lv"`
	IsNew     *bool   `json:"is_new"`
	PlayedAt  string  `json:"played_at"`
}

func (r playerDataRequest) toUsecase() usecase.PlayerDataPayload {
	honors := make(map[string]usecase.PlayerDataHonorPayload, len(r.Honors))
	for key, value := range r.Honors {
		honors[key] = usecase.PlayerDataHonorPayload{Title: value.Title, Class: value.Class, Img: value.Img}
	}
	standard := make([]usecase.PlayerDataScoreEntry, len(r.Scores.Standard))
	for i, value := range r.Scores.Standard {
		standard[i] = value.toUsecase()
	}
	worldsend := make([]usecase.PlayerDataScoreEntry, len(r.Scores.Worldsend))
	for i, value := range r.Scores.Worldsend {
		worldsend[i] = value.toUsecase()
	}
	courses := make([]usecase.PlayerDataCourseEntry, len(r.Scores.Course))
	for i, value := range r.Scores.Course {
		courses[i] = usecase.PlayerDataCourseEntry{Score: value.Score, IsClear: value.IsClear, ComboLv: value.ComboLv, Idx: value.Idx}
	}
	var playLogs []usecase.PlayerDataPlayLogEntry
	if r.ScoreHistory != nil {
		playLogs = make([]usecase.PlayerDataPlayLogEntry, len(r.ScoreHistory))
	}
	for i, value := range r.ScoreHistory {
		playLogs[i] = usecase.PlayerDataPlayLogEntry{
			Title: value.Title, Diff: value.Diff, Jacket: value.Jacket, Score: value.Score,
			ClearLamp: value.ClearLamp, ComboLv: value.ComboLv, FullChain: value.FullChain,
			IsNew: value.IsNew, PlayedAt: value.PlayedAt,
		}
	}
	return usecase.PlayerDataPayload{ScoreHistory: playLogs, AppVersion: r.AppVersion, Name: r.Name, Level: r.Level, Rating: r.Rating, LastPlayed: r.LastPlayed, Overpower: usecase.PlayerDataOverpowerPayload{Value: r.Overpower.Value, Percentage: r.Overpower.Percentage}, ClassEmblem: usecase.PlayerDataClassPayload{MedalClass: r.ClassEmblem.MedalClass, BaseClass: r.ClassEmblem.BaseClass}, Possession: r.Possession, Team: usecase.PlayerDataTeamPayload{Name: r.Team.Name, Color: r.Team.Color, Code: r.Team.Code}, Honors: honors, Scores: usecase.PlayerDataScorePayload{Standard: standard, Worldsend: worldsend, Course: courses}, UpdatedAt: r.UpdatedAt, ResearchPlayerID: r.ResearchPlayerID}
}
func (r playerDataScoreEntryRequest) toUsecase() usecase.PlayerDataScoreEntry {
	return usecase.PlayerDataScoreEntry{Diff: r.Diff, Idx: r.Idx, Score: r.Score, ClearLamp: r.ClearLamp, ComboLv: r.ComboLv, FullChain: r.FullChain, Slot: r.Slot, Order: r.Order}
}

var playerDataRequestFields = func() map[string]int {
	typeInfo := reflect.TypeFor[playerDataRequest]()
	fields := make(map[string]int, typeInfo.NumField())
	for i := range typeInfo.NumField() {
		fields[typeInfo.Field(i).Tag.Get("json")] = i
	}
	return fields
}()

var playerDataRequestFoldedFields = func() map[string]int {
	fields := make(map[string]int, len(playerDataRequestFields))
	for key, index := range playerDataRequestFields {
		fields[strings.ToUpper(key)] = index
	}
	return fields
}()

func decodePlayerDataRequest(data []byte) (playerDataRequest, []string, error) {
	var request playerDataRequest
	fields := reflect.ValueOf(&request).Elem()
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return request, nil, err
	}

	var unknown map[string]struct{}
	switch token {
	case json.Delim('{'):
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return request, nil, err
			}
			key := keyToken.(string)
			index, known := playerDataRequestFields[key]
			if !known {
				if unknown == nil {
					unknown = make(map[string]struct{})
				}
				unknown[key] = struct{}{}
				// 従来のJSONデコードと同じく、キーの大文字小文字が違っても値は受け入れます。
				index, known = playerDataRequestFoldedFields[strings.ToUpper(key)]
			}
			var raw json.RawMessage
			var destination any = &raw
			if known {
				destination = fields.Field(index).Addr().Interface()
			}
			if err := decoder.Decode(destination); err != nil {
				return request, nil, err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return request, nil, err
		}
	case nil:
		// JSONのnullは従来どおり空のリクエストとして扱います。
	default:
		return request, nil, errors.New("expected an object for player data")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("unexpected data after player data")
		}
		return request, nil, err
	}
	if len(unknown) == 0 {
		return request, nil, nil
	}
	return request, slices.Sorted(maps.Keys(unknown)), nil
}
