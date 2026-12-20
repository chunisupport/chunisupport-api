package entity

import (
	"errors"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/masterfingerprint"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/playername"
)

// ErrPlayerAccountMismatch は保存済みと異なるCHUNITHMアカウントのデータを登録しようとした場合に返されます。
var ErrPlayerAccountMismatch = errors.New("player account mismatch")

// Player はプレイヤーのエンティティを表します。
// 称号情報は player_honors テーブルで管理されるため、このエンティティには含まれません。
type Player struct {
	ID                            int
	UserID                        int
	Name                          playername.PlayerName          // プレイヤー名
	Level                         int                            // プレイヤーレベル
	OfficialRating                float64                        // 公式レーティング (official_player_rating)
	CalculatedRating              *float64                       // 計算レーティング (calculated_player_rating)
	NewAverageRating              *float64                       // 新曲枠平均レーティング (new_average_rating)
	BestAverageRating             *float64                       // ベスト枠平均レーティング (best_average_rating)
	ClassEmblemID                 *int                           // クラスエンブレムID
	ClassEmblemBaseID             *int                           // クラスエンブレムのベースID
	PossessionID                  int                            // ポゼッションID（未指定時は normal）
	Team                          *PlayerTeam                    // 所属チーム（未所属・未取得はnil）
	LastPlayedAt                  *time.Time                     // 最終プレイ日時
	OverpowerValue                *float64                       // オーバーパワー値
	OfficialOverpower             float64                        // 公式オーバーパワー値
	OfficialOverpowerPercent      *float64                       // 公式オーバーパワー割合
	OverpowerPercent              *float64                       // オーバーパワー割合
	DataCollectedAt               *time.Time                     // CHUNITHM-NETからのデータ取得完了日時
	CreatedAt                     time.Time                      // 作成日時
	UpdatedAt                     time.Time                      // 更新日時
	RecalculatedMasterFingerprint *masterfingerprint.Fingerprint // 直近の再計算に使ったマスタと計算ロジックのフィンガープリント（nilは次回の再計算バッチで再計算が必要）
	FriendCodeHash                *friendcodehash.Hash           // 登録元CHUNITHMアカウントを識別するフレンドコード由来のハッシュ（nilは未記録）
	metricHistoryToAppend         *PlayerMetricHistoryEntry      // 今回の集約保存で追記する公式指標履歴
}

// NewPlayer は新規プレイヤーを生成し、永続化に必要な初期状態を設定します。
func NewPlayer(userID int, name playername.PlayerName) *Player {
	now := time.Now().UTC()

	return &Player{
		UserID:       userID,
		Name:         name,
		Level:        DefaultPlayerLevel,
		PossessionID: DefaultPossessionID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

// HasOfficialMetricsChanged は、現在の公式RATING・公式OVER POWER・公式OP%の組から変化するかを判定します。
func (p *Player) HasOfficialMetricsChanged(rating, overpower, overpowerPercent float64) bool {
	return p.OfficialRating != rating ||
		p.OfficialOverpower != overpower ||
		p.OfficialOverpowerPercent == nil ||
		*p.OfficialOverpowerPercent != overpowerPercent
}

// ChangeOfficialMetrics は取得日時の単調性を守りつつ公式指標を更新し、必要なら更新前状態を履歴化します。
func (p *Player) ChangeOfficialMetrics(rating, overpower, overpowerPercent float64, collectedAt time.Time) error {
	if p.DataCollectedAt != nil {
		if collectedAt.Before(*p.DataCollectedAt) {
			return ErrStalePlayerData
		}
		if collectedAt.Equal(*p.DataCollectedAt) && p.HasOfficialMetricsChanged(rating, overpower, overpowerPercent) {
			return ErrConflictingPlayerDataTimestamp
		}
		if p.HasOfficialMetricsChanged(rating, overpower, overpowerPercent) {
			p.metricHistoryToAppend = &PlayerMetricHistoryEntry{
				PlayerID: p.ID, OfficialRating: p.OfficialRating,
				OfficialOverpower:        p.OfficialOverpower,
				OfficialOverpowerPercent: p.OfficialOverpowerPercent,
				DataCollectedAt:          *p.DataCollectedAt,
			}
		}
	}
	p.OfficialRating = rating
	p.OfficialOverpower = overpower
	p.OfficialOverpowerPercent = &overpowerPercent
	p.DataCollectedAt = &collectedAt
	p.UpdatedAt = collectedAt
	return nil
}

// PendingMetricHistory は次回の集約保存で追記する公式指標履歴を返します。
func (p *Player) PendingMetricHistory() *PlayerMetricHistoryEntry {
	return p.metricHistoryToAppend
}

// ChangeProfile は既存のプロフィール更新呼び出しとの互換性を保つため、ポゼッションを変更せずに更新します。
func (p *Player) ChangeProfile(name playername.PlayerName, level int, classEmblemID, classEmblemBaseID *int, lastPlayedAt *time.Time) {
	p.changeProfile(name, level, classEmblemID, classEmblemBaseID, p.PossessionID, lastPlayedAt)
}

// ChangeProfileWithPossession はプロフィールとポゼッションを更新します。
func (p *Player) ChangeProfileWithPossession(name playername.PlayerName, level int, classEmblemID, classEmblemBaseID *int, possessionID int, lastPlayedAt *time.Time) {
	p.changeProfile(name, level, classEmblemID, classEmblemBaseID, possessionID, lastPlayedAt)
}

func (p *Player) changeProfile(name playername.PlayerName, level int, classEmblemID, classEmblemBaseID *int, possessionID int, lastPlayedAt *time.Time) {
	p.Name = name
	p.Level = level
	p.ClassEmblemID = classEmblemID
	p.ClassEmblemBaseID = classEmblemBaseID
	if possessionID == 0 {
		possessionID = DefaultPossessionID
	}
	p.PossessionID = possessionID
	p.LastPlayedAt = lastPlayedAt
	// 最終プレイ日時は現行バージョンかどうかの判定に使うため、再計算済みの記録を無効にします。
	p.RecalculatedMasterFingerprint = nil
}

// ChangeTeam は所属チームを変更します。nilはチーム未所属を表します。
// チームはレーティング計算に影響しないため、再計算済みの記録は維持します。
func (p *Player) ChangeTeam(team *PlayerTeam) {
	p.Team = team
}

// ChangeCalculatedRatings は公式指標と取得日時を維持して、再計算した指標だけを反映します。
func (p *Player) ChangeCalculatedRatings(rating, bestAverage, newAverage float64) {
	p.CalculatedRating = &rating
	p.BestAverageRating = &bestAverage
	p.NewAverageRating = &newAverage
	p.RecalculatedMasterFingerprint = nil
}

// ChangeOverpower はOVER POWER値と割合を反映します。
// 再計算バッチ以外の経路で計算値が変わった場合に次回の再計算対象へ戻すため、再計算済みの記録を無効にします。
func (p *Player) ChangeOverpower(value, percent *float64) {
	p.OverpowerValue = value
	p.OverpowerPercent = percent
	p.RecalculatedMasterFingerprint = nil
}

// MarkRecalculated は指定したマスタと計算ロジックで再計算済みであることを記録します。
// ChangeCalculatedRatings と ChangeOverpower は記録を無効にするため、再計算バッチはそれらの後に呼び出します。
func (p *Player) MarkRecalculated(fingerprint masterfingerprint.Fingerprint) {
	p.RecalculatedMasterFingerprint = &fingerprint
}

// VerifyOrSetFriendCodeHash は登録元のCHUNITHMアカウントが保存済みのものと同じかを確かめます。
// 未記録なら最初の登録元として記録し、記録済みで一致しない場合は別アカウントのデータとして ErrPlayerAccountMismatch を返します。
func (p *Player) VerifyOrSetFriendCodeHash(hash friendcodehash.Hash) error {
	if p.FriendCodeHash == nil {
		p.FriendCodeHash = &hash
		return nil
	}
	if !p.FriendCodeHash.Equal(hash) {
		return ErrPlayerAccountMismatch
	}
	return nil
}
