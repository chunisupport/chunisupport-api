package api_internal

import (
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/dto"
)

// UserProfileWithRecordsDTO はユーザープロファイルとレコードを統合したDTOです。
type UserProfileWithRecordsDTO struct {
	UserID    int                        `json:"-"`
	Username  string                     `json:"username"`
	Player    *dto.PlayerDTO             `json:"player"`
	Records   *dto.UserRecordResponseDTO `json:"records"`
	UpdatedAt *time.Time                 `json:"updated_at"`
}

// UserRatingRecordResponseDTO はレーティング関連のレコードDTOです。
type UserRatingRecordResponseDTO struct {
	UpdatedAt     time.Time              `json:"updated_at"`
	Best          []*dto.PlayerRecordDTO `json:"best"`
	BestCandidate []*dto.PlayerRecordDTO `json:"best_candidate"`
	New           []*dto.PlayerRecordDTO `json:"new"`
	NewCandidate  []*dto.PlayerRecordDTO `json:"new_candidate"`
}

// UserRatingMetaDTO はレーティングAPIのメタ情報です。
type UserRatingMetaDTO struct {
	UpdatedAt *time.Time `json:"updated_at"`
}

// UserRatingDTO は公開向けのレーティング枠レスポンスです。
type UserRatingDTO struct {
	Rating        *float64               `json:"rating"`
	BestAverage   *float64               `json:"best_average"`
	NewAverage    *float64               `json:"new_average"`
	Best          []*dto.PlayerRecordDTO `json:"best"`
	BestCandidate []*dto.PlayerRecordDTO `json:"best_candidate"`
	New           []*dto.PlayerRecordDTO `json:"new"`
	NewCandidate  []*dto.PlayerRecordDTO `json:"new_candidate"`
	Meta          *UserRatingMetaDTO     `json:"meta"`
}

// UserRecordMetaDTO はレコードAPIのメタ情報です。
type UserRecordMetaDTO struct {
	UpdatedAt *time.Time `json:"updated_at"`
}

// UserRecordDTO は公開向けのレコードレスポンスです。
type UserRecordDTO struct {
	All       []*dto.PlayerRecordDTO    `json:"standard"`
	Worldsend []*dto.WorldsendRecordDTO `json:"worldsend"`
	Courses   []*dto.CourseRecordDTO    `json:"course"`
	Meta      *UserRecordMetaDTO        `json:"meta"`
}

// UserRecordViewResponseDTO はレコードビュー向けのレコードDTOです。
type UserRecordViewResponseDTO struct {
	UpdatedAt time.Time                 `json:"updated_at"`
	All       []*dto.PlayerRecordDTO    `json:"standard"`
	Worldsend []*dto.WorldsendRecordDTO `json:"worldsend"`
	Courses   []*dto.CourseRecordDTO    `json:"course"`
}

// UserProfileRatingViewDTO はレーティングビュー用のユーザープロファイルDTOです。
type UserProfileRatingViewDTO struct {
	Username  string                       `json:"username"`
	Player    *dto.PlayerDTO               `json:"player"`
	Records   *UserRatingRecordResponseDTO `json:"records"`
	UpdatedAt *time.Time                   `json:"updated_at"`
}

// UserProfileRecordViewDTO はレコードビュー用のユーザープロファイルDTOです。
type UserProfileRecordViewDTO struct {
	Username  string                     `json:"username"`
	Player    *dto.PlayerDTO             `json:"player"`
	Records   *UserRecordViewResponseDTO `json:"records"`
	UpdatedAt *time.Time                 `json:"updated_at"`
}

// UserProfileDTO はユーザー名とプレイヤー情報のみを含む軽量なプロファイルDTOです。
type UserProfileDTO struct {
	Username string         `json:"username"`
	Player   *dto.PlayerDTO `json:"player"`
}

type UserRatingRankDTO struct {
	RatingRank    *int `json:"rating_rank"`
	OverpowerRank *int `json:"overpower_rank"`
	TotalUsers    *int `json:"total_users,omitempty"`
}

// UserDTO はユーザー情報を外部に公開するためのDTOです。
// パスワードハッシュなどの機密情報は含まれません。
type UserDTO struct {
	Username        string     `json:"username"`
	AccountType     string     `json:"account_type"`
	IsPrivate       bool       `json:"is_private"`
	LastScoreUpdate *time.Time `json:"last_score_update"`
}

// ToUserDTO はエンティティからDTOへ変換します。
// accountTypeNameはUsecase層で解決された値を受け取ります。
func ToUserDTO(user *entity.User, accountTypeName string, isPrivate bool, lastScoreUpdate *time.Time) *UserDTO {
	if user == nil {
		return nil
	}

	return &UserDTO{
		Username:        user.Username.String(),
		AccountType:     accountTypeName,
		IsPrivate:       isPrivate,
		LastScoreUpdate: lastScoreUpdate,
	}
}
