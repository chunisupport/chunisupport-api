package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/jmoiron/sqlx"
)

// ドメイン層の Executor はsqlxの型を公開しないため、実装がsqlxであることはインフラ層で保証します。
var (
	_ repository.Executor = (*sqlx.DB)(nil)
	_ repository.Executor = (*sqlx.Tx)(nil)
)

// transactionManager はトランザクションを管理するインフラ層の実装です。
type transactionManager struct {
	db *sqlx.DB
}

// NewTransactionManager は新しいTransactionManagerを作成します。
func NewTransactionManager(db *sqlx.DB) *transactionManager {
	return &transactionManager{db: db}
}

// Transactional は、渡された関数をトランザクション内で実行します。
// 関数内でエラーが発生した場合はトランザクションをロールバックし、そうでなければコミットします。
func (tm *transactionManager) Transactional(ctx context.Context, f func(tx repository.Executor) error) error {
	return tm.run(ctx, nil, f)
}

// ReadOnly はテーブルをまたぐ読み取りを同じスナップショットで実行します。
func (tm *transactionManager) ReadOnly(ctx context.Context, f func(tx repository.Executor) error) error {
	return tm.run(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}, f)
}

func (tm *transactionManager) run(ctx context.Context, opts *sql.TxOptions, f func(tx repository.Executor) error) (err error) {
	slog.DebugContext(ctx, "Beginning transaction")
	tx, err := tm.db.BeginTxx(ctx, opts)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			slog.DebugContext(ctx, "Rolling back transaction due to panic")
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				slog.ErrorContext(ctx, "Failed to rollback transaction after panic", "error", rbErr)
			}
			panic(p)
		} else if err != nil {
			slog.DebugContext(ctx, "Rolling back transaction due to error", "error", err)
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				slog.ErrorContext(ctx, "Failed to rollback transaction", "error", rbErr)
			}
		} else {
			slog.DebugContext(ctx, "Committing transaction")
			err = tx.Commit()
			if err == nil {
				slog.DebugContext(ctx, "Transaction committed successfully")
			}
		}
	}()

	err = f(tx)
	return err
}
