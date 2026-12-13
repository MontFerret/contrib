package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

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

func TestPrivateMemoryRejectsParentQueriesAndSecondBeginDuringTransaction(t *testing.T) {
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

	queryCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	_, err = db.Query(queryCtx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT name FROM users`),
	})
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("parent query waited for the active transaction: %v", err)
	}
	assertErrorContains(t, err, "active transaction")

	beginCtx, cancelBegin := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancelBegin()
	_, err = db.Begin(beginCtx)
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second begin waited for the active transaction: %v", err)
	}
	assertErrorContains(t, err, "active transaction")

	inTx := queryRowsForTest(t, ctx, tx, `SELECT name FROM users`)
	assertArrayLen(t, ctx, inTx, 1)

	if err := tx.Commit(); err != nil {
		t.Fatalf("unexpected transaction commit error: %v", err)
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
}

func TestPrivateMemoryAdmissionRespectsCancellation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	db.memoryGate <- struct{}{}
	gateHeld := true
	defer func() {
		if gateHeld {
			<-db.memoryGate
		}
	}()

	beginCtx, cancelBegin := context.WithTimeout(ctx, 20*time.Millisecond)
	_, err := db.Begin(beginCtx)
	cancelBegin()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected begin admission deadline, got %v", err)
	}

	queryCtx, cancelQuery := context.WithTimeout(ctx, 20*time.Millisecond)
	_, err = db.Query(queryCtx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT name FROM users`),
	})
	cancelQuery()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected parent query admission deadline, got %v", err)
	}

	<-db.memoryGate
	gateHeld = false

	queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin failed after cancelled admissions: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("transaction close failed after cancelled admissions: %v", err)
	}
}

func TestPrivateMemoryConnectionLossDoesNotOpenReplacement(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	err := db.memoryConn.Raw(func(any) error {
		return driver.ErrBadConn
	})
	if !errors.Is(err, driver.ErrBadConn) {
		t.Fatalf("expected injected bad connection, got %v", err)
	}

	_, err = db.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT name FROM users`),
	})
	if !errors.Is(err, sql.ErrConnDone) {
		t.Fatalf("expected invalid dedicated connection error, got %v", err)
	}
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
