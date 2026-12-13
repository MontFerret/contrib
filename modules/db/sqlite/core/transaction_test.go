package core

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestTransactionCommitPersistsChanges(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	inTx := queryRowsForTest(t, ctx, tx, `SELECT name FROM users`)
	assertArrayLen(t, ctx, inTx, 1)

	if err := tx.Commit(); err != nil {
		t.Fatalf("unexpected commit error: %v", err)
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
}

func TestTransactionRollbackDiscardsChanges(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	if err := tx.Rollback(); err != nil {
		t.Fatalf("unexpected rollback error: %v", err)
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 0)
}

func TestTransactionAfterFinishFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("unexpected commit error: %v", err)
	}

	_, err = tx.Query(ctx, runtime.Query{Kind: runtime.NewString("sql"), Expression: runtime.NewString("SELECT 1")})
	assertErrorContains(t, err, "transaction has already been finished")
}

func TestActiveTransactionRollsBackOnClose(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}
	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	if err := tx.Close(); err != nil {
		t.Fatalf("unexpected tx close error: %v", err)
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 0)
}

func TestPrivateMemoryTransactionContextCancellationReleasesOwnership(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Grace"))

	txCtx, cancel := context.WithCancel(ctx)
	tx, err := db.Begin(txCtx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}
	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	cancel()
	select {
	case <-tx.done:
	case <-time.After(2 * time.Second):
		t.Fatal("transaction did not finish after its context was cancelled")
	}

	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString("SELECT 1"),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancelled transaction error, got %v", err)
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString("Grace") {
		t.Fatalf("expected the original row after transaction cancellation, got %v", got)
	}

	next, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin failed after context cancellation: %v", err)
	}
	if err := next.Commit(); err != nil {
		t.Fatalf("commit failed after context cancellation: %v", err)
	}
}

func TestPrivateMemoryRollbackFailureLeavesHandleTerminal(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	injectedErr := errors.New("injected rollback completion failure")
	err = tx.finish("ROLLBACK", func(sqlTx *sql.Tx) error {
		if err := sqlTx.Rollback(); err != nil {
			return err
		}

		return injectedErr
	})
	if !errors.Is(err, injectedErr) {
		t.Fatalf("expected injected rollback failure, got %v", err)
	}
	if db.activeTx != nil {
		t.Fatal("failed rollback left a transaction reservation")
	}

	_, err = db.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	if !errors.Is(err, errMemoryHandleUnusable) {
		t.Fatalf("expected failed rollback to leave the private handle terminal, got %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close after injected rollback failure: %v", err)
	}
	if got := db.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("expected rollback failure cleanup to close the connection, got %d", got)
	}
}

func TestPrivateMemoryCloseInvalidatesActiveTransactionAndIsIdempotent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}
	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	if err := db.Close(); err != nil {
		t.Fatalf("unexpected database close error: %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("repeated database close failed: %v", err)
	}

	if got := db.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("expected all SQLite connections to be closed, got %d", got)
	}

	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString("SELECT 1"),
	})
	assertErrorContains(t, err, "parent database has been closed")
	if err := tx.Close(); err != nil {
		t.Fatalf("transaction close after parent close failed: %v", err)
	}
}

func TestPrivateMemoryConcurrentBeginQueryCommitAndClose(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	txCtx, cancelTx := context.WithCancel(ctx)
	defer cancelTx()
	tx, err := db.Begin(txCtx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	start := make(chan struct{})
	results := make(chan error, 4)

	go func() {
		<-start
		queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		_, err := db.Query(queryCtx, runtime.Query{
			Kind:       runtime.NewString("sql"),
			Expression: runtime.NewString(`SELECT name FROM users`),
		})
		if err != nil &&
			!errors.Is(err, context.Canceled) &&
			!errors.Is(err, errConnectionClosed) &&
			!errors.Is(err, errParentClosed) &&
			!errors.Is(err, errMemoryParentQueryDuringTransaction) {
			results <- err

			return
		}

		results <- nil
	}()

	go func() {
		<-start
		beginCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		next, err := db.Begin(beginCtx)
		if err != nil {
			if errors.Is(err, errConnectionClosed) || errors.Is(err, errParentClosed) || errors.Is(err, errMemoryTransactionActive) {
				results <- nil

				return
			}

			results <- err

			return
		}

		results <- next.Close()
	}()

	go func() {
		<-start
		err := tx.Commit()
		if errors.Is(err, context.Canceled) || errors.Is(err, errParentClosed) {
			err = nil
		}

		results <- err
	}()

	go func() {
		<-start
		results <- db.Close()
	}()

	go func() {
		<-start
		cancelTx()
		results <- nil
	}()

	close(start)

	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()

	for range 5 {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf("concurrent operation failed: %v", err)
			}
		case <-timeout.C:
			t.Fatal("concurrent transaction operations and close did not finish")
		}
	}

	if err := db.Close(); err != nil {
		t.Fatalf("repeated database close failed: %v", err)
	}
}

func TestClosingDBInvalidatesAllTransactions(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openFileDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)

	first, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	beginCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	second, err := db.Begin(beginCtx)
	if err != nil {
		t.Fatalf("unexpected second begin error: %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("unexpected db close error: %v", err)
	}

	_, err = first.Query(ctx, runtime.Query{Kind: runtime.NewString("sql"), Expression: runtime.NewString("SELECT 1")})
	assertErrorContains(t, err, "parent database has been closed")

	_, err = second.Query(ctx, runtime.Query{Kind: runtime.NewString("sql"), Expression: runtime.NewString("SELECT 1")})
	assertErrorContains(t, err, "parent database has been closed")
}
