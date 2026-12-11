package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"keuangan/internal/repository"
	"keuangan/migrations"
)

var testDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		return m.Run()
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "buka db test:", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	if err := migrations.Up(context.Background(), db); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	testDB = db
	return m.Run()
}

// testTx memberi transaction yang di-rollback di akhir test.
func testTx(t *testing.T) (*sql.Tx, *repository.Queries) {
	t.Helper()
	if testDB == nil {
		t.Skip("TEST_DATABASE_DSN kosong, integration test dilewati (pakai `make test`)")
	}
	tx, err := testDB.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx, repository.New(tx)
}

// savepointTx meniru TxFunc di dalam transaction test: error -> ROLLBACK TO SAVEPOINT.
func savepointTx(tx *sql.Tx) TxFunc {
	return func(ctx context.Context, fn func(q *repository.Queries) error) error {
		if _, err := tx.ExecContext(ctx, "SAVEPOINT sp"); err != nil {
			return err
		}
		if err := fn(repository.New(tx)); err != nil {
			if _, rbErr := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT sp"); rbErr != nil {
				return rbErr
			}
			return err
		}
		_, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT sp")
		return err
	}
}
