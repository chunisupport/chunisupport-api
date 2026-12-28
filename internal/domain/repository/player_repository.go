package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

type PlayerWithHonors struct {
	Player *entity.Player
	Honors []*entity.PlayerHonor
}

// PlayerProfileRanks は保存済みの各指標に対応する全体順位です。
type PlayerProfileRanks struct {
	RatingRank    *int
	OverpowerRank *int
	// TotalUsers はプレイヤー未連携も含む全ユーザー数です。順位の対象がない場合は nil です。
	TotalUsers *int
}

type RatingNeighbor struct {
	Rank        int
	Position    int
	Rating      float64
	BestAverage *float64
	NewAverage  *float64
	Username    *string
	PlayerName  *string
	IsSelf      bool
}

type OverpowerNeighbor struct {
	Rank       int
	Position   int
	Overpower  float64
	Username   *string
	PlayerName *string
	IsSelf     bool
}

// PlayerRepository はプレイヤーに関する永続化を扱うリポジトリです。
type PlayerRepository interface {
	// FindByID はIDでプレイヤーを検索します。対象が存在しない場合は ErrPlayerNotFound を返します。
	FindByID(ctx context.Context, exec Executor, id int) (*entity.Player, error)
	// FindByIDForUpdate は既存集約全体をロックし、同一トランザクション内の変更とSaveに使用します。
	FindByIDForUpdate(ctx context.Context, exec Executor, id int) (*entity.Player, error)
	// FindByIDWithHonors はIDでプレイヤーと称号情報をまとめて検索します。対象が存在しない場合は ErrPlayerNotFound を返します。
	FindByIDWithHonors(ctx context.Context, exec Executor, id int) (*PlayerWithHonors, error)
	// FindByUserID はユーザーIDでプレイヤーを検索します。見つからない場合は(nil, nil)を返します。
	FindByUserID(ctx context.Context, exec Executor, userID int) (*entity.Player, error)
	// FindByUserIDForUpdate はユーザーIDでプレイヤーを検索し、更新用に行ロックします。
	FindByUserIDForUpdate(ctx context.Context, exec Executor, userID int) (*entity.Player, error)
	// FindProfileRanks は保存済みの指標ごとの順位を返します。対象が未登録または指標が未計算なら該当順位は nil です。
	FindProfileRanks(ctx context.Context, exec Executor, playerID int, includeSuspiciousTarget bool) (PlayerProfileRanks, error)
	// FindRatingNeighbors は本人を中心に、レート順で前後それぞれ指定人数まで返します。
	FindRatingNeighbors(ctx context.Context, exec Executor, userID, limit int) ([]RatingNeighbor, error)
	// FindOverpowerNeighbors は本人を中心に、計算OP順で前後それぞれ指定人数まで返します。
	FindOverpowerNeighbors(ctx context.Context, exec Executor, userID, limit int) ([]OverpowerNeighbor, error)
	// FindTopRatingRanking は公開設定にかかわらず、計算レートの上位から指定人数まで名前付きで返します。
	FindTopRatingRanking(ctx context.Context, exec Executor, limit int) ([]RatingNeighbor, error)
	// FindTopOverpowerRanking は公開設定にかかわらず、計算OPの上位から指定人数まで名前付きで返します。
	FindTopOverpowerRanking(ctx context.Context, exec Executor, limit int) ([]OverpowerNeighbor, error)
	// Save はプロフィール・公式指標・計算指標・取得日時をまとめて保存します。
	// 既存集約は更新用検索で取得し、関連レコードの読み書きからSaveまで同じトランザクションでロックを保持します。
	// 新規集約は所有ユーザーのロック、またはuser_idの一意制約で重複を防ぎます。
	// ID・UserID・CreatedAtは作成後不変、OverpowerPercentは永続化しない派生値です。
	// INSERT時は player が user_id や player_name、player_level など必須カラムを保持している前提です。
	// INSERTの場合、playerのIDフィールドが更新されます。
	Save(ctx context.Context, exec Executor, player *entity.Player) error
	// DeleteByUserID はユーザーに紐づくプレイヤーを削除します。関連データはON DELETE CASCADEで削除されます。
	DeleteByUserID(ctx context.Context, exec Executor, userID int) error
}
