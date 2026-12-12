package repository

import (
	"context"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/jmoiron/sqlx"
)

// collectUniqueDisplayIDs は楽曲配列からdisplay_idを抽出し、重複がないことを検証します。
func collectUniqueDisplayIDs(songs []*entity.Song) ([]string, error) {
	displayIDs := make([]string, 0, len(songs))
	seen := make(map[string]struct{}, len(songs))
	for _, song := range songs {
		if _, exists := seen[song.DisplayID]; exists {
			return nil, fmt.Errorf("%w: display_id=%s", repository.ErrDuplicateDisplayID, song.DisplayID)
		}
		seen[song.DisplayID] = struct{}{}
		displayIDs = append(displayIDs, song.DisplayID)
	}
	return displayIDs, nil
}

// updateExistingRow は既存の1行を updateSQL で更新し、keyColumn = key の行が table になければ notFound を返します。
// 値が変わらない更新では影響行数が0になるため、0件のときだけ行の存在を確かめて不在と区別します。
// table と keyColumn はコード内の固定値だけを渡すため、SQL へ直接埋め込みます。
func updateExistingRow(ctx context.Context, db *sqlx.DB, updateSQL string, args []any, table, keyColumn string, key any, notFound error) error {
	result, err := db.ExecContext(ctx, updateSQL, args...)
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
	if err := db.GetContext(ctx, &exists, `SELECT COUNT(*) FROM `+table+` WHERE `+keyColumn+` = ?`, key); err != nil {
		return err
	}
	if exists == 0 {
		return notFound
	}
	return nil
}
