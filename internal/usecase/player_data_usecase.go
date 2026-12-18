package usecase

import (
	"context"
	"encoding/json"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

// PlayerDataPayload はCHUNITHMプレイヤーデータインポートの入力構造です。
type PlayerDataPayload struct {
	AppVersion   string
	Name         string
	Level        int
	Rating       *float64
	LastPlayed   string
	Overpower    PlayerDataOverpowerPayload
	ClassEmblem  PlayerDataClassPayload
	Possession   string
	Team         PlayerDataTeamPayload
	Honors       map[string]PlayerDataHonorPayload
	Scores       PlayerDataScorePayload
	ScoreHistory []PlayerDataPlayLogEntry
	UpdatedAt    string
	// ResearchPlayerID はブラウザー内でフレンドコードから作った譜面定数調査用のIDです。
	// サーバーがフレンドコードを知らずに済むよう、値そのものは調査サイトへ渡すだけで保存せず、
	// アカウント切り替えの検知には秘密鍵でHMACを取った不可逆なハッシュだけを保存します。
	ResearchPlayerID string
}

// PlayerDataOverpowerPayload はオーバーパワー情報です。
type PlayerDataOverpowerPayload struct {
	Value      *float64
	Percentage *float64
}

// PlayerDataClassPayload はクラスエンブレム情報です。
type PlayerDataClassPayload struct {
	MedalClass string
	BaseClass  string
}

// PlayerDataTeamPayload はチーム情報です。
// Name と Code がともに空の場合はチーム未所属、Code だけが空の場合はチームコードを取得できなかったものとして扱います。
type PlayerDataTeamPayload struct {
	Name  string
	Color string
	Code  string
}

// PlayerDataHonorPayload は称号スロットの情報です。
type PlayerDataHonorPayload struct {
	Title string
	Class string
	Img   *string
}

// PlayerDataScorePayload はスコア配列を保持します。
type PlayerDataScorePayload struct {
	Standard  []PlayerDataScoreEntry
	Worldsend []PlayerDataScoreEntry
	Course    []PlayerDataCourseEntry
}

// PlayerDataCourseEntry は1件のコースレコード入力です。
type PlayerDataCourseEntry struct {
	Score   int
	IsClear bool
	ComboLv int
	Idx     string
}

type PlayerDataPlayLogEntry struct {
	Title     string
	Diff      string
	Jacket    *string
	Score     *int
	ClearLamp *string
	ComboLv   *int
	FullChain *int
	IsNew     *bool
	PlayedAt  string
}

// PlayerDataScoreEntry は1件のスコア情報です。
type PlayerDataScoreEntry struct {
	Diff      string
	Idx       string
	Score     int
	ClearLamp *string
	ComboLv   *int
	FullChain *int
	Slot      *string
	Order     *int
}

// PlayerDataUsecase はCHUNITHMプレイヤーデータの登録ユースケースを表します。
type PlayerDataUsecase interface {
	Register(ctx context.Context, user *entity.User, payload *PlayerDataPayload, bodyHash string) (*playerdataresult.Result, error)
	// GetLatestUpdate はユーザーに紐づくプレイヤーの最新データ登録結果を返します。
	GetLatestUpdate(ctx context.Context, user *entity.User) (json.RawMessage, error)
	// GetRecentUpdates は直近5件のデータ登録結果を返します。
	GetRecentUpdates(ctx context.Context, user *entity.User) ([]json.RawMessage, error)
	// Delete はユーザーに紐づくプレイヤーと関連データを削除し、連携を解除します。
	Delete(ctx context.Context, user *entity.User) error
}

// PlayerDataValidationError は入力値検証に失敗した場合のエラーです。
// Err には原因エラーを保持し、上位層が errors.Is / errors.As で原因を判定できるようにします。
type PlayerDataValidationError struct {
	Field   string
	Message string
	Err     error
}

func (e *PlayerDataValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

// Unwrap は原因エラーを返します。
func (e *PlayerDataValidationError) Unwrap() error {
	return e.Err
}

// PlayerDataNotFoundError はマスターデータなどが見つからない場合に発生します。
type PlayerDataNotFoundError struct {
	Resource string
	Key      string
}

func (e *PlayerDataNotFoundError) Error() string {
	return "resource not found: " + e.Resource + "(" + e.Key + ")"
}

// PlayerDataConflictError は矛盾した入力などで処理できない場合に返されます。
// Err には原因エラーを保持し、上位層が errors.Is / errors.As で原因を判定できるようにします。
type PlayerDataConflictError struct {
	Reason string
	Err    error
}

func (e *PlayerDataConflictError) Error() string {
	return e.Reason
}

// Unwrap は原因エラーを返します。
func (e *PlayerDataConflictError) Unwrap() error {
	return e.Err
}

// PlayerDataSummaryInput はプレイヤー情報の更新値です。
type PlayerDataSummaryInput struct {
	Name                     string
	Level                    int
	OfficialRating           float64
	OfficialOverpower        float64
	OfficialOverpowerPercent float64
	LastPlayedAt             *time.Time
	OverpowerValue           *float64
	OverpowerPercent         *float64
	ClassEmblemID            *int
	ClassBaseID              *int
	PossessionID             int
	// TeamResolved は所属チームを確定できたかを表します。false の間は保存済みの所属を維持します。
	TeamResolved bool
	// Team は確定した所属チームです。nilはチーム未所属を表します。
	Team *entity.PlayerTeam
	// FriendCodeHash は登録元のCHUNITHMアカウントを識別するハッシュです。nilは照合しないことを表します。
	FriendCodeHash *friendcodehash.Hash
}
