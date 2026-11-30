package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
)

type batchJobQueries[Job, Model any] struct {
	db           *sqlx.DB
	table        string
	selectSQL    string
	running      string
	notFound     error
	historyLimit int
	toEntity     func(*Model) (*Job, error)
}

func (r batchJobQueries[Job, Model]) save(ctx context.Context, updateSQL string, updateArgs []any, insertSQL string, insertArgs []any) error {
	// 中断扱いの履歴を元のプロセスが上書きできないよう、更新対象は実行中だけに絞ります。
	// 値が変わらない実行中の行は、本番DSNの clientFoundRows=true で識別します。
	result, err := r.db.ExecContext(ctx, updateSQL, updateArgs...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil || affected > 0 {
		return err
	}
	return r.insertAndTrim(ctx, insertSQL, insertArgs)
}

func (r batchJobQueries[Job, Model]) insertAndTrim(ctx context.Context, insertSQL string, args []any) (err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
			return
		}
		err = tx.Commit()
	}()
	if _, err = tx.ExecContext(ctx, insertSQL, args...); err != nil {
		return err
	}

	// 呼び出し元が実行ロックを保持しているため、作成と古い履歴の整理をまとめて確定できます。
	var cutoff time.Time
	err = tx.GetContext(ctx, &cutoff, `SELECT started_at FROM `+r.table+`
ORDER BY started_at DESC
LIMIT 1 OFFSET ?`, r.historyLimit-1)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM `+r.table+` WHERE started_at < ?`, cutoff)
	return err
}

func (r batchJobQueries[Job, Model]) FindByID(ctx context.Context, id uuid.UUID) (*Job, error) {
	var model Model
	if err := r.db.GetContext(ctx, &model, r.selectSQL+`WHERE j.id = ?`, id[:]); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, r.notFound
		}
		return nil, err
	}
	return r.toEntity(&model)
}

func (r batchJobQueries[Job, Model]) FindRunning(ctx context.Context) ([]*Job, error) {
	return r.selectJobs(ctx, r.selectSQL+`WHERE j.status = ?`, r.running)
}

func (r batchJobQueries[Job, Model]) ListRecent(ctx context.Context, limit int) ([]*Job, error) {
	return r.selectJobs(ctx, r.selectSQL+`ORDER BY j.started_at DESC, j.id DESC LIMIT ?`, limit)
}

func (r batchJobQueries[Job, Model]) selectJobs(ctx context.Context, query string, args ...any) ([]*Job, error) {
	var jobModels []Model
	if err := r.db.SelectContext(ctx, &jobModels, query, args...); err != nil {
		return nil, err
	}
	jobs := make([]*Job, 0, len(jobModels))
	for i := range jobModels {
		job, err := r.toEntity(&jobModels[i])
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}
