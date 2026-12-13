package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type privateMemoryQueryResult struct {
	rows runtime.List
	err  error
}

func TestPrivateMemoryDatabasesAreIsolated(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	first := openMemoryDB(t, ctx)
	second := openMemoryDB(t, ctx)

	queryExecForTest(t, ctx, first, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, first, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	_, err := second.Query(ctx, runtime.Query{Kind: runtime.NewString("sql"), Expression: runtime.NewString(`SELECT name FROM users`)})
	assertErrorContains(t, err, "no such table: users")
}

func TestPrivateMemoryParentQueriesWaitForTransaction(t *testing.T) {
	t.Parallel()

	cases := []struct {
		finish func(*Transaction) error
		name   string
		rows   int
	}{
		{name: "commit", finish: (*Transaction).Commit, rows: 1},
		{name: "rollback", finish: (*Transaction).Rollback},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := openMemoryDB(t, ctx)
			queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatalf("unexpected begin error: %v", err)
			}

			defer tx.Close()
			queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

			queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()

			resultCh := make(chan privateMemoryQueryResult, 1)
			finished := make(chan struct{})
			waitCount := db.db.Stats().WaitCount
			go func() {
				rows, err := db.Query(queryCtx, runtime.Query{
					Kind:       runtime.NewString("sql"),
					Expression: runtime.NewString(`SELECT name FROM users`),
				})
				resultCh <- privateMemoryQueryResult{rows: rows, err: err}
				close(finished)
			}()

			waitForPoolWait(t, db, waitCount+1, finished)

			if err := tt.finish(tx); err != nil {
				t.Fatalf("unexpected transaction finish error: %v", err)
			}

			var result privateMemoryQueryResult
			select {
			case result = <-resultCh:
			case <-time.After(time.Second):
				t.Fatal("parent query did not resume after the transaction finished")
			}
			if result.err != nil {
				t.Fatalf("unexpected parent query error: %v", result.err)
			}

			rows, ok := result.rows.(*runtime.Array)
			if !ok {
				t.Fatalf("expected runtime array, got %T", result.rows)
			}
			assertArrayLen(t, ctx, rows, tt.rows)
		})
	}
}

func TestCancelledPrivateMemoryWaitPreservesDatabase(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	defer tx.Close()
	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	resultCh := make(chan privateMemoryQueryResult, 1)
	finished := make(chan struct{})
	waitCount := db.db.Stats().WaitCount
	go func() {
		rows, err := db.Query(queryCtx, runtime.Query{
			Kind:       runtime.NewString("sql"),
			Expression: runtime.NewString(`SELECT name FROM users`),
		})
		resultCh <- privateMemoryQueryResult{rows: rows, err: err}
		close(finished)
	}()

	waitForPoolWait(t, db, waitCount+1, finished)

	cancel()

	var result privateMemoryQueryResult
	select {
	case result = <-resultCh:
	case <-time.After(time.Second):
		t.Fatal("parent query did not stop after its context was cancelled")
	}
	if !errors.Is(result.err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", result.err)
	}

	inTx := queryRowsForTest(t, ctx, tx, `SELECT name FROM users`)
	assertArrayLen(t, ctx, inTx, 1)

	if err := tx.Commit(); err != nil {
		t.Fatalf("unexpected commit error: %v", err)
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := db.db.Stats().OpenConnections; got != 1 {
		t.Fatalf("expected one open SQLite connection, got %d", got)
	}
}

func TestPrivateMemorySecondBeginWaitRespectsDeadline(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	first, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected first begin error: %v", err)
	}

	defer first.Close()

	beginCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	type beginResult struct {
		tx  *Transaction
		err error
	}
	resultCh := make(chan beginResult, 1)
	finished := make(chan struct{})
	waitCount := db.db.Stats().WaitCount
	go func() {
		tx, err := db.Begin(beginCtx)
		if tx != nil {
			defer tx.Close()
		}
		resultCh <- beginResult{tx: tx, err: err}
		close(finished)
	}()

	waitForPoolWait(t, db, waitCount+1, finished)

	var result beginResult
	select {
	case result = <-resultCh:
	case <-time.After(3 * time.Second):
		t.Fatal("second begin did not stop after its deadline")
	}
	if result.tx != nil {
		t.Fatal("expected second begin not to acquire a transaction")
	}
	if !errors.Is(result.err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", result.err)
	}

	inTx := queryRowsForTest(t, ctx, first, `SELECT name FROM users`)
	assertArrayLen(t, ctx, inTx, 0)
}

func TestSharedURIMemoryDatabase(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	uri := "file:ferret_shared_uri_unit?mode=memory&cache=shared"
	first, err := Open(ctx, OpenOptions{URI: stringPtr(uri)})
	if err != nil {
		t.Fatalf("unexpected first open error: %v", err)
	}
	defer first.Close()

	second, err := Open(ctx, OpenOptions{URI: stringPtr(uri)})
	if err != nil {
		t.Fatalf("unexpected second open error: %v", err)
	}
	defer second.Close()

	queryExecForTest(t, ctx, first, `CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, first, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Ada"))

	rows := queryRowsForTest(t, ctx, second, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
}

func TestExplicitMemoryURIDatabaseUsesMultipleConnections(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db, err := Open(ctx, OpenOptions{URI: stringPtr("file:ferret_explicit_uri_pool_test?mode=memory&cache=shared")})
	if err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Fatalf("unexpected close error: %v", err)
		}
	})

	first, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected first begin error: %v", err)
	}

	defer first.Close()

	beginCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	second, err := db.Begin(beginCtx)
	if err != nil {
		t.Fatalf("unexpected second begin error: %v", err)
	}

	defer second.Close()

	if got := db.db.Stats().OpenConnections; got != 2 {
		t.Fatalf("expected two open connections for explicit URI, got %d", got)
	}
}

func waitForPoolWait(t *testing.T, db *Connection, waitCount int64, finished <-chan struct{}) {
	t.Helper()

	timeout := time.NewTimer(time.Second)
	defer timeout.Stop()

	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()

	for db.db.Stats().WaitCount < waitCount {
		select {
		case <-finished:
			t.Fatal("operation completed instead of waiting for the private-memory connection")
		case <-ticker.C:
		case <-timeout.C:
			t.Fatal("operation did not wait for the private-memory connection")
		}
	}
}
