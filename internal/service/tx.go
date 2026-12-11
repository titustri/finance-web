package service

import (
	"context"
	"database/sql"
	"fmt"

	"keuangan/internal/repository"
)

// TxFunc menjalankan fn dalam satu DB transaction: fn error -> rollback, selain itu commit.
// Isolation READ COMMITTED: hitung saldo setelah lock FOR UPDATE harus melihat data
// commit terbaru. Di REPEATABLE READ (default MySQL) snapshot diambil di read pertama,
// jadi SELECT biasa sebelum lock bisa membuat saldo dihitung dari data basi.
// Dibuat sebagai fungsi supaya test bisa menggantinya dengan SAVEPOINT di dalam
// transaction test yang di-rollback.
type TxFunc func(ctx context.Context, fn func(q *repository.Queries) error) error

func NewTxFunc(db *sql.DB) TxFunc {
	return func(ctx context.Context, fn func(q *repository.Queries) error) error {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return fmt.Errorf("begin tx: %w", err)
		}
		if err := fn(repository.New(tx)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		return nil
	}
}
