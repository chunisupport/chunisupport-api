package usecase

import (
	"context"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

// SongsUpdatedAtOutput は公開中の楽曲カタログの更新時刻と変更世代です。
// UpdatedAt は秒精度の updated_at の最大値で、同じ秒内の変更や削除済み行の扱いによっては変化しません。
// Revision は楽曲・譜面の変更ごとに必ず進むため、キャッシュの更新判定には Revision を使います。
type SongsUpdatedAtOutput struct {
	UpdatedAt *time.Time
	Revision  uint64
}

// UpdateChartInput は譜面の一括更新値です。
type UpdateChartInput struct {
	Const          float64
	IsConstUnknown bool
	Notes          *int
	NotesDesigner  *string
}

// UpdateSongInput は楽曲と譜面の一括更新値です。
// UpdateWikiPageTitle が false の場合、WikiPageTitle は無視して既存値を維持します。
// Wiki ページタイトルを扱わない更新経路（v1 API や項目省略時）で既存値を消さないためです。
// UnlockRequired と IsNew が nil の場合も同じ理由で既存値を維持します。
type UpdateSongInput struct {
	DisplayID           string
	Title               string
	WikiPageTitle       *string
	UpdateWikiPageTitle bool
	Reading             *string
	Artist              string
	Genre               *string
	BPM                 *int
	ReleasedAt          *time.Time
	Jacket              *string
	IsNew               *bool
	UnlockRequired      *bool
	CreateUltima        bool
	Charts              map[string]*UpdateChartInput
}

// CreateChartInput は譜面追加入力を表します。
type CreateChartInput struct {
	Difficulty     string
	Const          float64
	IsConstUnknown bool
	Notes          *int
	NotesDesigner  *string
}

// CreateSongInput は楽曲追加入力を表します。
type CreateSongInput struct {
	OfficialIdx    string
	Title          string
	WikiPageTitle  *string
	Reading        *string
	Artist         string
	Genre          string
	BPM            *int
	ReleasedAt     *time.Time
	Jacket         *string
	IsNew          bool
	UnlockRequired bool
	Charts         []*CreateChartInput
}

// UpdateChartConstantInput は公式IDを使った譜面定数更新の入力です。
type UpdateChartConstantInput struct {
	OfficialIdx    string
	Difficulty     string
	Const          float64
	IsConstUnknown bool
}

// SongUsecase は楽曲に関するユースケースを提供します。
type SongUsecase interface {
	// GetAllSongsExcludingWorldsend はWORLD'S END以外の全楽曲を取得します。
	// includeDeleted が true かつ requesterAccountTypeID が EDITOR 権限を満たさない場合、削除済み楽曲は除外されます。
	GetAllSongsExcludingWorldsend(ctx context.Context, includeDeleted bool, requesterAccountTypeID *int) ([]*entity.Song, error)

	// GetSongByDisplayID は指定されたDisplayIDの楽曲を取得します。
	// requesterAccountTypeIDがnilまたはEDITOR権限を満たさない場合、削除済み楽曲はErrSongNotFoundを返します。
	GetSongByDisplayID(ctx context.Context, displayID string, requesterAccountTypeID *int) (*entity.Song, error)

	// GetSongsUpdatedAt は公開中の楽曲カタログ（楽曲データと同じ世代）の更新時刻と変更世代を取得します。
	// 通常はDBへ問い合わせません。
	GetSongsUpdatedAt(ctx context.Context) (*SongsUpdatedAtOutput, error)

	// DeleteSong は指定されたDisplayIDの楽曲を論理削除します。
	DeleteSong(ctx context.Context, displayID string) error

	// DeleteUltimaChart は参照のない ULTIMA 譜面を通常楽曲から物理削除します。
	DeleteUltimaChart(ctx context.Context, displayID string) error

	// RestoreSong は指定されたDisplayIDの楽曲を復活させます。
	RestoreSong(ctx context.Context, displayID string) error

	// UpdateSongs は楽曲および譜面情報を一括更新します。
	// マスタデータの検証およびリポジトリへの委譲を行います。
	UpdateSongs(ctx context.Context, requests []*UpdateSongInput) error

	// UpdateChartConstant は公式IDと難易度の先頭3文字を使って既存譜面の定数を更新し、更新後の楽曲を返します。
	UpdateChartConstant(ctx context.Context, input UpdateChartConstantInput) (*entity.Song, error)

	// CreateSong は新規楽曲を追加します。
	// display_id はサーバー側で crypto/rand を使って生成します。
	// official_idx が重複する場合は repository.ErrDuplicateOfficialIdx を返します。
	CreateSong(ctx context.Context, input *CreateSongInput) (*entity.Song, error)

	// CalcSongMaxOP は楽曲の譜面から理論値の最大OPを計算します。
	CalcSongMaxOP(song *entity.Song) float64
}
