package usecase

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// UserUsecase はユーザー関連のユースケースを定義します。
type UserUsecase interface {
	// GetPublicOfficialRating は外部バッジへ認証情報を渡さずに済むよう匿名閲覧可能な公式RATINGだけを取得します。
	GetPublicOfficialRating(ctx context.Context, username string) (*float64, error)

	// GetPublicBadgePlayer は外部バッジ向けに匿名閲覧可能なプレイヤーの保存値を取得します。
	GetPublicBadgePlayer(ctx context.Context, username string) (*entity.Player, error)

	// GetUserProfile はユーザー名をキーにプロファイル（username + player）のみを軽量に取得します。
	// 対象ユーザーが非公開設定の場合、閲覧者が本人または承認済みフレンドでなければ ErrUserPrivate を返します。
	GetUserProfile(ctx context.Context, username string, requester *entity.User) (*UserProfileOutput, error)

	// GetMyRatingNeighbors は認証ユーザー自身の順位とその前後を返します。
	GetMyRatingNeighbors(ctx context.Context, userID int) (*MyRatingNeighborsOutput, error)
	// GetMyOverpowerNeighbors は認証ユーザー自身の計算OP順位とその前後を返します。
	GetMyOverpowerNeighbors(ctx context.Context, userID int) (*MyOverpowerNeighborsOutput, error)
	// GetAdminRatingRanking は管理者向けに、公開設定にかかわらず計算レートの上位を返します。
	GetAdminRatingRanking(ctx context.Context) ([]repository.RatingNeighbor, error)
	// GetAdminOverpowerRanking は管理者向けに、公開設定にかかわらず計算OPの上位を返します。
	GetAdminOverpowerRanking(ctx context.Context) ([]repository.OverpowerNeighbor, error)
	// GetUserRatingRank はプロフィールを閲覧できる場合に計算レートと計算 OVER POWER の順位を返します。
	GetUserRatingRank(ctx context.Context, username string, requester *entity.User) (repository.PlayerProfileRanks, error)

	// GetUserUpdatedAt はユーザーのプロフィールとレコードの updated_at のうち新しい方を取得します。
	// 対象ユーザーが非公開設定の場合、閲覧者が本人または承認済みフレンドでなければ ErrUserPrivate を返します。
	GetUserUpdatedAt(ctx context.Context, username string, requester *entity.User) (*UserUpdatedAtOutput, error)

	// GetUserProfileWithRecords はユーザー名をキーにプロファイルとレコードを一括取得します。
	// 対象ユーザーが非公開設定の場合、閲覧者が本人または承認済みフレンドでなければ ErrUserPrivate を返します。
	GetUserProfileWithRecords(ctx context.Context, username string, requester *entity.User) (*UserProfileWithRecordsOutput, error)

	// GetUserProfileRatingView はユーザー名をキーにレーティング表示向けのプロファイルとレコードを取得します。
	// 対象ユーザーが非公開設定の場合、閲覧者が本人または承認済みフレンドでなければ ErrUserPrivate を返します。
	GetUserProfileRatingView(ctx context.Context, username string, requester *entity.User) (*UserProfileRatingViewOutput, error)

	// GetUserProfileRecordView はユーザー名をキーにレコード表示向けのプロファイルとレコードを取得します。
	// 対象ユーザーが非公開設定の場合、閲覧者が本人または承認済みフレンドでなければ ErrUserPrivate を返します。
	GetUserProfileRecordView(ctx context.Context, username string, requester *entity.User) (*UserProfileRecordViewOutput, error)

	// GetUserSongRecord は通常楽曲1曲分のユーザーレコードを取得します。
	GetUserSongRecord(ctx context.Context, username string, requester *entity.User, displayID string, difficulty string) (*UserSongRecordOutput, error)

	// GetUserWorldsendSongRecord は WORLD'S END 楽曲1曲分のユーザーレコードを取得します。
	GetUserWorldsendSongRecord(ctx context.Context, username string, requester *entity.User, displayID string) (*UserWorldsendSongRecordOutput, error)

	// GetAllUsersForAdmin はADMIN用にすべてのユーザー一覧を取得します。
	GetAllUsersForAdmin(ctx context.Context, page int, limit int, filter repository.AdminUserFilter) ([]AdminUserOutput, error)

	// DeleteUser はユーザーを物理削除します。
	DeleteUser(ctx context.Context, requester *entity.User, username string) error
}
