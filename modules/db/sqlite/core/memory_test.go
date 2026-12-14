package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"modernc.org/sqlite"
)

type queryStartedTestState struct {
	entered     chan struct{}
	enteredOnce sync.Once
}

type heldSQLiteQueryState struct {
	entered     chan struct{}
	release     chan struct{}
	enteredOnce sync.Once
	releaseOnce sync.Once
}

var (
	queryStartedFunctionRegistration sync.Once
	queryStartedFunctionError        error
	queryStartedStates               sync.Map
	heldSQLiteQueryRegistration      sync.Once
	heldSQLiteQueryError             error
	heldSQLiteQueries                sync.Map
)

func installQueryStartedFunction(t *testing.T) {
	t.Helper()

	queryStartedFunctionRegistration.Do(func() {
		queryStartedFunctionError = sqlite.RegisterScalarFunction("ferret_test_query_started", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			queryID := args[0].(int64)
			stateValue, ok := queryStartedStates.Load(queryID)
			if !ok {
				return nil, errors.New("query-started SQLite state not found")
			}

			state := stateValue.(*queryStartedTestState)
			state.enteredOnce.Do(func() {
				close(state.entered)
			})

			return int64(1), nil
		})
	})
	if queryStartedFunctionError != nil {
		t.Fatalf("register query-started SQLite function: %v", queryStartedFunctionError)
	}
}

func installHeldSQLiteQuery(t *testing.T) {
	t.Helper()

	heldSQLiteQueryRegistration.Do(func() {
		heldSQLiteQueryError = sqlite.RegisterScalarFunction("ferret_test_hold_query", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			queryID := args[0].(int64)
			stateValue, ok := heldSQLiteQueries.Load(queryID)
			if !ok {
				return nil, errors.New("held SQLite query state not found")
			}

			state := stateValue.(*heldSQLiteQueryState)
			state.enteredOnce.Do(func() {
				close(state.entered)
			})
			<-state.release

			return int64(1), nil
		})
	})
	if heldSQLiteQueryError != nil {
		t.Fatalf("register held SQLite query function: %v", heldSQLiteQueryError)
	}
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

	for range 3 {
		_, err = db.Query(ctx, runtime.Query{
			Kind:       runtime.NewString("sql"),
			Expression: runtime.NewString(`SELECT name FROM users`),
		})
		if !errors.Is(err, sql.ErrConnDone) && !errors.Is(err, errMemoryHandleUnusable) {
			t.Fatalf("expected unavailable dedicated connection error, got %v", err)
		}

		_, err = db.Begin(ctx)
		if !errors.Is(err, errMemoryHandleUnusable) {
			t.Fatalf("expected begin to reject the lost dedicated connection, got %v", err)
		}
	}

	if got := db.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("expected the lost connection not to be replaced, got %d open connections", got)
	}
}

func TestPrivateMemoryBeginFailureReleasesTransactionAdmission(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("baseline"))

	if _, err := db.memoryConn.ExecContext(ctx, `BEGIN`); err != nil {
		t.Fatalf("start conflicting transaction: %v", err)
	}
	if _, err := db.memoryConn.ExecContext(ctx, `INSERT INTO users(name) VALUES (?)`, "uncommitted"); err != nil {
		t.Fatalf("insert into conflicting transaction: %v", err)
	}

	if _, err := db.Begin(ctx); err == nil {
		t.Fatal("expected begin to fail while SQLite already has a transaction")
	}
	if db.activeTx != nil {
		t.Fatal("failed begin left a transaction reservation")
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString("baseline") {
		t.Fatalf("expected failed begin to roll back the pre-existing transaction, got %v", got)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin failed after the earlier begin error: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback after recovered begin failed: %v", err)
	}
}

func TestPrivateMemoryCommitFailureLeavesHandleTerminal(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `PRAGMA foreign_keys = ON`)
	queryExecForTest(t, ctx, db, `CREATE TABLE parents (id INTEGER PRIMARY KEY)`)
	queryExecForTest(t, ctx, db, `CREATE TABLE children (parent_id INTEGER REFERENCES parents(id) DEFERRABLE INITIALLY DEFERRED)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}
	queryExecForTest(t, ctx, tx, `INSERT INTO children(parent_id) VALUES (42)`)

	err = tx.Commit()
	if err == nil {
		t.Fatal("expected deferred foreign-key commit to fail")
	}
	if db.activeTx != nil {
		t.Fatal("failed commit left a transaction reservation")
	}

	_, err = db.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	if !errors.Is(err, errMemoryHandleUnusable) {
		t.Fatalf("expected failed commit to leave the private handle terminal, got %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close after injected commit failure: %v", err)
	}
	if got := db.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("expected commit failure cleanup to close the connection, got %d", got)
	}
}

func TestPrivateMemoryTransactionContextCancellationInterruptsInFlightQuery(t *testing.T) {
	t.Parallel()

	installQueryStartedFunction(t)

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Grace"))

	const queryID int64 = 170
	state := &queryStartedTestState{entered: make(chan struct{})}
	queryStartedStates.Store(queryID, state)
	defer queryStartedStates.Delete(queryID)

	txCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	tx, err := db.Begin(txCtx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	queryCtx, cancelQuery := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelQuery()
	result := make(chan error, 1)
	queryFinished := false
	defer func() {
		cancel()
		cancelQuery()
		if queryFinished {
			return
		}

		select {
		case <-result:
		case <-time.After(2 * time.Second):
			t.Error("query did not stop during test cleanup")
		}
	}()

	go func() {
		_, err := tx.Query(queryCtx, runtime.Query{
			Kind:       runtime.NewString("sql"),
			Expression: runtime.NewString(`WITH RECURSIVE running(n) AS (
				SELECT ferret_test_query_started(170)
				UNION ALL
				SELECT n FROM running
			)
			SELECT count(*) FROM running`),
		})
		result <- err
	}()

	select {
	case <-state.entered:
	case err := <-result:
		queryFinished = true
		t.Fatalf("query returned before SQLite function was entered: %v", err)
	case <-queryCtx.Done():
		t.Fatalf("query watchdog expired before SQLite function was entered: %v", queryCtx.Err())
	}

	cancel()

	select {
	case err := <-result:
		queryFinished = true
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected in-flight transaction query cancellation, got %v", err)
		}
	case <-queryCtx.Done():
		t.Fatalf("query watchdog expired before transaction cancellation interrupted it: %v", queryCtx.Err())
	}
	if err := queryCtx.Err(); err != nil {
		t.Fatalf("query context expired independently of transaction cancellation: %v", err)
	}

	select {
	case <-tx.done:
	case <-queryCtx.Done():
		t.Fatalf("query watchdog expired while waiting for transaction cleanup: %v", queryCtx.Err())
	case <-time.After(2 * time.Second):
		t.Fatal("transaction cleanup did not finish after in-flight cancellation")
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString("Grace") {
		t.Fatalf("expected the original row after transaction cancellation, got %v", got)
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
