package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
)

// playerRepository は PlayerRepository の実装です。
type playerRepository struct{}

// NewPlayerRepository は PlayerRepository の実装を生成します。
func NewPlayerRepository() repository.PlayerRepository {
	return &playerRepository{}
}

// FindProfileRanks は各指標で対象より高い値だけを数え、同値を同順位にします。
func (r *playerRepository) FindProfileRanks(ctx context.Context, exec repository.Executor, playerID int, includeSuspiciousTarget bool) (repository.PlayerProfileRanks, error) {
	const query = `
		SELECT
			CASE WHEN target.calculated_player_rating IS NOT NULL THEN (
				SELECT COUNT(*) + 1 FROM players p
				JOIN users u ON u.id = p.user_id
				WHERE p.calculated_player_rating > target.calculated_player_rating AND u.is_suspicious = 0
			) END AS rating_rank,
			CASE WHEN target.overpower_value IS NOT NULL THEN (
				SELECT COUNT(*) + 1 FROM players p
				JOIN users u ON u.id = p.user_id
				WHERE p.overpower_value > target.overpower_value AND u.is_suspicious = 0
			) END AS overpower_rank,
			(SELECT COUNT(*) FROM users) AS total_users
		FROM players AS target
		JOIN users target_user ON target_user.id = target.user_id
		WHERE target.id = ? AND (target_user.is_suspicious = 0 OR ?)
	`
	var row struct {
		RatingRank    *int `db:"rating_rank"`
		OverpowerRank *int `db:"overpower_rank"`
		TotalUsers    *int `db:"total_users"`
	}
	if err := exec.GetContext(ctx, &row, query, playerID, includeSuspiciousTarget); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.PlayerProfileRanks{}, nil
		}
		return repository.PlayerProfileRanks{}, err
	}
	return repository.PlayerProfileRanks(row), nil
}

// FindByID はIDでプレイヤーを検索します。関連する全てのフィールドを含むエンティティを返します。
func (r *playerRepository) FindByID(ctx context.Context, exec repository.Executor, id int) (*entity.Player, error) {
	return r.findByID(ctx, exec, id, false)
}

func (r *playerRepository) FindByIDForUpdate(ctx context.Context, exec repository.Executor, id int) (*entity.Player, error) {
	return r.findByID(ctx, exec, id, true)
}

func (r *playerRepository) findByID(ctx context.Context, exec repository.Executor, id int, forUpdate bool) (*entity.Player, error) {
	query := `
		SELECT
			id, user_id, player_name, player_level,
			official_player_rating, calculated_player_rating, new_average_rating, best_average_rating,
			class_emblem_id, class_emblem_base_id, possession_id, team_code, team_name, team_color, last_played_at,
			overpower_value, official_overpower, official_overpower_percent,
			data_collected_at,
			created_at, updated_at,
			recalculated_master_fingerprint, friend_code_hash
		FROM players
		WHERE id = ?
	`
	if forUpdate {
		query += " FOR UPDATE"
	}
	var playerModel models.PlayerModel
	if err := exec.GetContext(ctx, &playerModel, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.Join(repository.ErrPlayerNotFound, err)
		}
		return nil, err
	}
	return playerModel.ToEntity()
}

func (r *playerRepository) FindByIDWithHonors(ctx context.Context, exec repository.Executor, id int) (*repository.PlayerWithHonors, error) {
	query := `
		SELECT
			p.id, p.user_id, p.player_name, p.player_level,
			p.official_player_rating, p.calculated_player_rating, p.new_average_rating, p.best_average_rating,
			p.class_emblem_id, p.class_emblem_base_id, p.possession_id, p.team_code, p.team_name, p.team_color, p.last_played_at,
			p.overpower_value, p.official_overpower, p.official_overpower_percent,
			p.data_collected_at,
			p.created_at, p.updated_at,
			p.recalculated_master_fingerprint, p.friend_code_hash,
			ph.slot AS honor_slot,
			h.name AS honor_name,
			ht.name AS honor_type_name,
			NULLIF(h.image_url, '') AS honor_image_url
		FROM players p
		LEFT JOIN player_honors ph ON ph.player_id = p.id
		LEFT JOIN honors h ON ph.honor_id = h.id
		LEFT JOIN honor_types ht ON h.honor_type_id = ht.id
		WHERE p.id = ?
		ORDER BY ph.slot
	`

	type playerWithHonorRow struct {
		models.PlayerModel
		HonorSlot     *int    `db:"honor_slot"`
		HonorName     *string `db:"honor_name"`
		HonorTypeName *string `db:"honor_type_name"`
		HonorImageURL *string `db:"honor_image_url"`
	}

	// 称号は最大3件のため、全行を取得してから集約します。
	var rows []playerWithHonorRow
	if err := exec.SelectContext(ctx, &rows, query, id); err != nil {
		return nil, err
	}

	var result *repository.PlayerWithHonors
	for _, row := range rows {
		if result == nil {
			player, err := row.PlayerModel.ToEntity()
			if err != nil {
				return nil, err
			}
			result = &repository.PlayerWithHonors{
				Player: player,
				Honors: []*entity.PlayerHonor{},
			}
		}

		if row.HonorSlot == nil || row.HonorName == nil || row.HonorTypeName == nil {
			continue
		}

		result.Honors = append(result.Honors, &entity.PlayerHonor{
			Slot:     *row.HonorSlot,
			Name:     *row.HonorName,
			TypeName: *row.HonorTypeName,
			ImageURL: row.HonorImageURL,
		})
	}

	if result == nil {
		return nil, repository.ErrPlayerNotFound
	}

	return result, nil
}

// FindByUserID はユーザーIDでプレイヤーを検索します。見つからない場合は(nil, nil)を返します。
func (r *playerRepository) FindByUserID(ctx context.Context, exec repository.Executor, userID int) (*entity.Player, error) {
	return r.findByUserID(ctx, exec, userID, false)
}

// FindByUserIDForUpdate はユーザーIDでプレイヤーを検索し、更新用に行ロックします。
func (r *playerRepository) FindByUserIDForUpdate(ctx context.Context, exec repository.Executor, userID int) (*entity.Player, error) {
	return r.findByUserID(ctx, exec, userID, true)
}

func (r *playerRepository) findByUserID(ctx context.Context, exec repository.Executor, userID int, forUpdate bool) (*entity.Player, error) {
	query := `
		SELECT
			id, user_id, player_name, player_level,
			official_player_rating, calculated_player_rating, new_average_rating, best_average_rating,
			class_emblem_id, class_emblem_base_id, possession_id, team_code, team_name, team_color, last_played_at,
			overpower_value, official_overpower, official_overpower_percent,
			data_collected_at,
			created_at, updated_at,
			recalculated_master_fingerprint, friend_code_hash
		FROM players
		WHERE user_id = ?
	`
	if forUpdate {
		query += " FOR UPDATE"
	}
	var playerModel models.PlayerModel
	if err := exec.GetContext(ctx, &playerModel, query, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return playerModel.ToEntity()
}

// Save はプレイヤー情報を保存します（ID=0の場合はINSERT、それ以外はUPDATE）。
// INSERT時は player が user_id や player_name、player_level など必須カラムを保持している前提です。
// INSERTの場合、playerのIDフィールドが更新されます。
func (r *playerRepository) Save(ctx context.Context, exec repository.Executor, player *entity.Player) error {
	if player.ID == 0 {
		return r.insert(ctx, exec, player)
	}
	return r.update(ctx, exec, player)
}

// insert は新しいプレイヤーをINSERTします。
// Saveからのみ呼び出され、INSERTに必要なカラムが満たされていることを前提にします。
func (r *playerRepository) insert(ctx context.Context, exec repository.Executor, player *entity.Player) error {
	query := `
		INSERT INTO players (
			user_id, player_name, player_level, official_player_rating,
			calculated_player_rating, best_average_rating, new_average_rating,
			class_emblem_id, class_emblem_base_id, possession_id, team_code, team_name, team_color, last_played_at,
			overpower_value, official_overpower, official_overpower_percent, data_collected_at, created_at, updated_at,
			recalculated_master_fingerprint, friend_code_hash
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	teamCode, teamName, teamColor := models.PlayerTeamColumns(player.Team)
	result, err := exec.ExecContext(ctx, query,
		player.UserID, player.Name.String(), player.Level, player.OfficialRating,
		player.CalculatedRating, player.BestAverageRating, player.NewAverageRating,
		player.ClassEmblemID, player.ClassEmblemBaseID, player.PossessionID, teamCode, teamName, teamColor, player.LastPlayedAt,
		player.OverpowerValue, player.OfficialOverpower, player.OfficialOverpowerPercent, player.DataCollectedAt, player.CreatedAt, player.UpdatedAt,
		player.RecalculatedMasterFingerprint, player.FriendCodeHash,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	player.ID = int(id)
	return nil
}

// update は既存のプレイヤーをUPDATEします。
// Saveからのみ呼び出され、既存レコード（player.ID != 0）の更新のみを担当します。
func (r *playerRepository) update(ctx context.Context, exec repository.Executor, player *entity.Player) error {
	if history := player.PendingMetricHistory(); history != nil {
		if err := insertPlayerMetricHistory(ctx, exec, *history); err != nil {
			return err
		}
		if err := prunePlayerMetricHistories(ctx, exec, player.ID); err != nil {
			return err
		}
	}
	query := `
		UPDATE players
		SET player_name = ?,
		    player_level = ?,
		    official_player_rating = ?,
		    calculated_player_rating = ?,
		    best_average_rating = ?,
		    new_average_rating = ?,
		    class_emblem_id = ?,
		    class_emblem_base_id = ?,
		    possession_id = ?,
		    team_code = ?,
		    team_name = ?,
		    team_color = ?,
		    last_played_at = ?,
		    overpower_value = ?,
		    official_overpower = ?,
		    official_overpower_percent = ?,
		    data_collected_at = ?,
		    updated_at = ?,
		    recalculated_master_fingerprint = ?,
		    friend_code_hash = ?
		WHERE id = ?
	`
	teamCode, teamName, teamColor := models.PlayerTeamColumns(player.Team)
	_, err := exec.ExecContext(ctx, query,
		player.Name.String(), player.Level, player.OfficialRating,
		player.CalculatedRating, player.BestAverageRating, player.NewAverageRating,
		player.ClassEmblemID, player.ClassEmblemBaseID, player.PossessionID, teamCode, teamName, teamColor, player.LastPlayedAt,
		player.OverpowerValue, player.OfficialOverpower, player.OfficialOverpowerPercent, player.DataCollectedAt, player.UpdatedAt,
		player.RecalculatedMasterFingerprint, player.FriendCodeHash,
		player.ID,
	)
	return err
}

// DeleteByUserID はユーザーに紐づくプレイヤーを削除します。関連データはON DELETE CASCADEで削除されます。
func (r *playerRepository) DeleteByUserID(ctx context.Context, exec repository.Executor, userID int) error {
	query := `DELETE FROM players WHERE user_id = ?`
	_, err := exec.ExecContext(ctx, query, userID)
	return err
}
