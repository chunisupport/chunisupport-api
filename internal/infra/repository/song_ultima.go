package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/go-sql-driver/mysql"
)

// DeleteUltimaChart は楽曲・譜面をロック済みのトランザクションで参照の有無を確認し、ULTIMA 譜面だけを削除します。
func (r *songRepository) DeleteUltimaChart(ctx context.Context, exec repository.Executor, chartID int) error {
	// 親の譜面行を先に排他ロックしているため、外部キーを持つ新規参照は削除完了まで追加できません。
	// ULTIMA の未解禁設定も登録時に同じ楽曲行をロックします。
	var referenced bool
	if err := exec.GetContext(ctx, &referenced, `
		SELECT EXISTS (SELECT 1 FROM player_records WHERE chart_id = ? FOR UPDATE)
		    OR EXISTS (SELECT 1 FROM player_record_histories WHERE chart_id = ? FOR UPDATE)
		    OR EXISTS (SELECT 1 FROM player_play_logs WHERE chart_id = ? FOR UPDATE)
		    OR EXISTS (SELECT 1 FROM course_track_charts WHERE chart_id = ? FOR UPDATE)
		    OR EXISTS (
		        SELECT 1 FROM player_locked_songs
		        WHERE song_id = (SELECT song_id FROM charts WHERE id = ?) AND is_ultima = TRUE
		        FOR UPDATE
		    )
	`, chartID, chartID, chartID, chartID, chartID); err != nil {
		return fmt.Errorf("failed to check ULTIMA chart references: %w", err)
	}
	if referenced {
		return repository.ErrUltimaInUse
	}

	result, err := exec.ExecContext(ctx, "DELETE FROM charts WHERE id = ? AND difficulty_id = ?", chartID, entity.DifficultyIDUltima)
	if err != nil {
		if mysqlErr, ok := errors.AsType[*mysql.MySQLError](err); ok && mysqlErr.Number == mysqlCannotDeleteOrUpdateParentRowErrorNumber {
			return fmt.Errorf("%w: %w", repository.ErrUltimaInUse, err)
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return entity.ErrChartNotFound
	}
	return TouchSongCatalogRevision(ctx, exec)
}
