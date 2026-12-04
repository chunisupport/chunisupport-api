package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

const chartConstantResearchSettingColumns = "id, enabled, updated_by_user_id, updated_at"

type chartConstantResearchSettingRepository struct {
	db *sqlx.DB
}

// NewChartConstantResearchSettingRepository は譜面定数調査の送信設定リポジトリを生成します。
func NewChartConstantResearchSettingRepository(db *sqlx.DB) domainrepo.ChartConstantResearchSettingRepository {
	return &chartConstantResearchSettingRepository{db: db}
}

// Find はsingleton行を取得し、ドメインの不変条件を検証して復元します。
func (r *chartConstantResearchSettingRepository) Find(ctx context.Context) (*entity.ChartConstantResearchSetting, error) {
	var model models.ChartConstantResearchSettingModel
	query := `SELECT ` + chartConstantResearchSettingColumns + ` FROM chart_constant_research_setting WHERE id = ?`
	if err := r.db.GetContext(ctx, &model, query, entity.ChartConstantResearchSettingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainrepo.ErrChartConstantResearchSettingNotFound
		}
		return nil, err
	}
	return model.ToEntity()
}

// Save は送信設定の集約全体を既存のsingleton行へ保存します。
// 値が変わらない更新では影響行数が0になるため、行の存在を確かめてから不在を判定します。
func (r *chartConstantResearchSettingRepository) Save(ctx context.Context, setting *entity.ChartConstantResearchSetting) error {
	model := models.FromChartConstantResearchSettingEntity(setting)
	result, err := r.db.ExecContext(ctx, `
UPDATE chart_constant_research_setting
SET enabled = ?, updated_by_user_id = ?, updated_at = ?
WHERE id = ?
`, model.Enabled, model.UpdatedByUserID, model.UpdatedAt, model.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	var exists int
	if err := r.db.GetContext(ctx, &exists, `SELECT COUNT(*) FROM chart_constant_research_setting WHERE id = ?`, model.ID); err != nil {
		return err
	}
	if exists == 0 {
		return domainrepo.ErrChartConstantResearchSettingNotFound
	}
	return nil
}

var _ domainrepo.ChartConstantResearchSettingRepository = (*chartConstantResearchSettingRepository)(nil)
