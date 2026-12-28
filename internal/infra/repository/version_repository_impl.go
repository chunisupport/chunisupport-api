package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/models"
	"github.com/jmoiron/sqlx"
)

type versionRepository struct{ mysql bool }

// NewVersionRepository はVersionRepositoryの実装を生成します。
func NewVersionRepository(db *sqlx.DB) domainrepo.VersionRepository {
	return &versionRepository{mysql: db.DriverName() == "mysql"}
}

func (r *versionRepository) FindAll(ctx context.Context, exec domainrepo.Executor) ([]*entity.Version, error) {
	rows := []models.VersionModel{}
	if err := exec.SelectContext(ctx, &rows, `SELECT id, name, short_name, released_at FROM versions ORDER BY released_at, id`); err != nil {
		return nil, err
	}
	versions := make([]*entity.Version, len(rows))
	for i := range rows {
		versions[i] = rows[i].ToEntity()
	}
	return versions, nil
}

func (r *versionRepository) FindByID(ctx context.Context, exec domainrepo.Executor, id int) (*entity.Version, error) {
	return r.findOne(ctx, exec, `SELECT id, name, short_name, released_at FROM versions WHERE id = ?`, id)
}

func (r *versionRepository) FindByIDForUpdate(ctx context.Context, exec domainrepo.Executor, id int) (*entity.Version, error) {
	return r.findOne(ctx, exec, `SELECT id, name, short_name, released_at FROM versions WHERE id = ? FOR UPDATE`, id)
}

func (r *versionRepository) FindLatest(ctx context.Context, exec domainrepo.Executor) (*entity.Version, error) {
	return r.findOne(ctx, exec, `SELECT id, name, short_name, released_at FROM versions ORDER BY released_at DESC, id DESC LIMIT 1`)
}

func (r *versionRepository) findOne(ctx context.Context, exec domainrepo.Executor, query string, args ...any) (*entity.Version, error) {
	var row models.VersionModel
	if err := exec.GetContext(ctx, &row, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainrepo.ErrVersionNotFound
		}
		return nil, err
	}
	return row.ToEntity(), nil
}

func (r *versionRepository) ExistsSongInRange(ctx context.Context, exec domainrepo.Executor, from time.Time, to *time.Time) (bool, error) {
	query := `SELECT 1 FROM songs`
	if r.mysql {
		query += ` FORCE INDEX (idx_songs_released_at)`
	}
	query += ` WHERE released_at >= ?`
	args := []any{from}
	if to != nil {
		query += ` AND released_at < ?`
		args = append(args, *to)
	}
	query += ` LIMIT 1`
	if r.mysql {
		// 通常のスナップショット読み取りでは同期が未コミットの範囲を見落とすため、対象範囲をロックして最新状態を確認します。
		query += ` FOR SHARE`
	}

	var exists int
	err := exec.GetContext(ctx, &exists, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *versionRepository) Create(ctx context.Context, exec domainrepo.Executor, version *entity.Version) (*entity.Version, error) {
	if err := ensureVersionNamesAvailable(ctx, exec, version.Name, version.ShortName, 0); err != nil {
		return nil, err
	}
	model := models.FromVersionEntity(version)
	result, err := exec.ExecContext(ctx, `INSERT INTO versions (name, short_name, released_at) VALUES (?, ?, ?)`, model.Name, model.ShortName, model.ReleasedAt)
	if err != nil {
		return nil, wrapVersionDuplicateError(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	return r.FindByID(ctx, exec, int(id))
}

func (r *versionRepository) Save(ctx context.Context, exec domainrepo.Executor, version *entity.Version) error {
	if err := ensureVersionNamesAvailable(ctx, exec, version.Name, version.ShortName, version.ID); err != nil {
		return err
	}
	model := models.FromVersionEntity(version)
	result, err := exec.ExecContext(ctx, `UPDATE versions SET name = ?, short_name = ? WHERE id = ?`, model.Name, model.ShortName, model.ID)
	if err != nil {
		return wrapVersionDuplicateError(err)
	}
	return versionRowsAffected(result)
}

func (r *versionRepository) Delete(ctx context.Context, exec domainrepo.Executor, id int) error {
	result, err := exec.ExecContext(ctx, `DELETE FROM versions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return versionRowsAffected(result)
}

func versionRowsAffected(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return domainrepo.ErrVersionNotFound
	}
	return nil
}

func ensureVersionNamesAvailable(ctx context.Context, exec domainrepo.Executor, name, shortName string, id int) error {
	// Go側の比較ではMySQLの照合順序と一致せず、重複INSERTでIDを消費する可能性があります。
	const query = `
		SELECT EXISTS(
			SELECT 1 FROM versions
			WHERE (name = ? OR short_name = ?) AND id <> ?
			  AND (? = 0 OR EXISTS (SELECT 1 FROM versions WHERE id = ?))
		)`
	var found bool
	if err := exec.GetContext(ctx, &found, query, name, shortName, id, id, id); err != nil {
		return err
	}
	if found {
		return domainrepo.ErrVersionConflict
	}
	return nil
}

func wrapVersionDuplicateError(err error) error {
	if !isMySQLDuplicateEntryForKey(err, "name") && !isMySQLDuplicateEntryForKey(err, "uq_versions_short_name") {
		return err
	}
	return fmt.Errorf("%w: %w", domainrepo.ErrVersionConflict, err)
}
