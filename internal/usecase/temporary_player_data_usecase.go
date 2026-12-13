package usecase

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	playerdataresult "github.com/chunisupport/chunisupport-api/internal/usecase/playerdataresult"
)

// TemporaryPlayerDataPayloadDecoder は一時保存された本文をプレイヤーデータへデコードします。
// 入力JSONの形式はユースケースの外側の層が持つため、外側から注入します。
type TemporaryPlayerDataPayloadDecoder func(ctx context.Context, stored []byte) (*PlayerDataPayload, error)

// CreateTemporaryPlayerDataInput は一時登録入力です。
// Payload は受信したままの本文で、IPAddress は保持件数を数える送信元の単位です（IPv6 は /64）。
type CreateTemporaryPlayerDataInput struct {
	IPAddress string
	Payload   []byte
	BodyHash  string
}

// CreateTemporaryPlayerDataOutput は一時登録結果です。
type CreateTemporaryPlayerDataOutput struct {
	UploadToken string
	ExpiresAt   time.Time
}

// CommitTemporaryPlayerDataInput は確定保存入力です。
// IPAddress は CreateTemporaryPlayerDataInput と同じ単位の確定時の送信元です（IPv6 は /64）。
// Confirmed は、送信元が一時登録時と異なる場合に、本人が確認画面で登録内容を確かめたことを表します。
type CommitTemporaryPlayerDataInput struct {
	User        *entity.User
	UploadToken string
	IPAddress   string
	Confirmed   bool
}

// TemporaryPlayerDataProfile は、確定前に本人のデータか確かめるための一時保存データ中の公式プロフィールです。
// 値は CHUNITHM-NET から取得したもので、クラスエンブレム・ポゼッション・称号種別だけをマスタの名称に揃えます。
type TemporaryPlayerDataProfile struct {
	Name             string
	Level            int
	Rating           *float64
	OverpowerValue   *float64
	OverpowerPercent *float64
	// ClassEmblem と ClassEmblemBase は、未設定またはマスタで解決できない場合 nil です。
	ClassEmblem     *string
	ClassEmblemBase *string
	// Possession は、未設定またはマスタで解決できない場合 normal です。
	Possession string
	TeamName   *string
	// Honors は登録時と同じ条件で保存対象になる称号を、スロット順に並べたものです。
	Honors     []TemporaryPlayerDataHonor
	LastPlayed *string
}

// TemporaryPlayerDataHonor は確認用プロフィールの称号です。
// ImageURL は画像でしか表せないSP称号だけに設定します。
type TemporaryPlayerDataHonor struct {
	Slot     int
	Name     string
	TypeName string
	ImageURL *string
}

// TemporaryPlayerDataUsecase は一時プレイヤーデータの登録・確定保存ユースケースです。
type TemporaryPlayerDataUsecase interface {
	Create(ctx context.Context, input CreateTemporaryPlayerDataInput) (*CreateTemporaryPlayerDataOutput, error)
	Commit(ctx context.Context, input CommitTemporaryPlayerDataInput) (*playerdataresult.Result, error)
}
