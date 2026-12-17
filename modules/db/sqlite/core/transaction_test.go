package core

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"modernc.org/sqlite"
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

func TestPrivateMemoryCommitDeadlineRollsBackAttachedWrite(t *testing.T) {
	t.Parallel()

	watchdogCtx, cancelWatchdog := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelWatchdog()

	path := tempDBPath(t)
	readerDB, err := sql.Open(driverName, path)
	if err != nil {
		t.Fatalf("open attached database reader: %v", err)
	}
	defer readerDB.Close()
	if _, err := readerDB.ExecContext(watchdogCtx, `CREATE TABLE events (name TEXT NOT NULL)`); err != nil {
		t.Fatalf("create attached database table: %v", err)
	}

	hooks := &privateMemoryLifecycleHooks{commitStarted: make(chan struct{})}
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, watchdogCtx, db, `PRAGMA busy_timeout = 10000`)
	queryExecForTest(t, watchdogCtx, db, `ATTACH DATABASE ? AS attached`, runtime.NewString(path))

	readerTx, err := readerDB.BeginTx(watchdogCtx, nil)
	if err != nil {
		t.Fatalf("begin attached database reader transaction: %v", err)
	}
	readerTxOpen := true
	defer func() {
		if readerTxOpen {
			_ = readerTx.Rollback()
		}
	}()
	var initialCount int
	if err := readerTx.QueryRowContext(watchdogCtx, `SELECT COUNT(*) FROM events`).Scan(&initialCount); err != nil {
		t.Fatalf("establish attached database read lock: %v", err)
	}
	if initialCount != 0 {
		t.Fatalf("expected empty attached table before transaction, got %d rows", initialCount)
	}

	txCtx, cancelTx := context.WithTimeout(watchdogCtx, 2*time.Second)
	defer cancelTx()
	tx, err := db.Begin(txCtx)
	if err != nil {
		t.Fatalf("begin private-memory transaction: %v", err)
	}
	queryExecForTest(t, watchdogCtx, tx, `INSERT INTO attached.events(name) VALUES (?)`, runtime.NewString("pending"))

	commitResult := make(chan error, 1)
	commitFinished := false
	defer func() {
		cancelTx()
		if readerTxOpen {
			_ = readerTx.Rollback()
		}
		if !commitFinished {
			select {
			case <-commitResult:
			case <-time.After(2 * time.Second):
				t.Error("commit did not stop during test cleanup")
			}
		}
	}()
	go func() {
		commitResult <- tx.Commit()
	}()

	select {
	case <-hooks.commitStarted:
	case <-watchdogCtx.Done():
		t.Fatalf("commit did not reach the SQLite driver: %v", watchdogCtx.Err())
	}
	select {
	case <-txCtx.Done():
		if !errors.Is(txCtx.Err(), context.DeadlineExceeded) {
			t.Fatalf("expected transaction deadline while commit waited, got %v", txCtx.Err())
		}
	case <-watchdogCtx.Done():
		t.Fatalf("watchdog expired before the transaction deadline: %v", watchdogCtx.Err())
	}

	select {
	case err := <-commitResult:
		commitFinished = true
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected commit to return the transaction deadline, got %v", err)
		}
	case <-watchdogCtx.Done():
		t.Fatalf("commit did not return after its deadline: %v", watchdogCtx.Err())
	}

	if err := readerTx.Rollback(); err != nil {
		t.Fatalf("release attached database read lock: %v", err)
	}
	readerTxOpen = false

	var persisted int
	if err := readerDB.QueryRowContext(watchdogCtx, `SELECT COUNT(*) FROM events WHERE name = ?`, "pending").Scan(&persisted); err != nil {
		t.Fatalf("read attached database after cancelled commit: %v", err)
	}
	if persisted != 0 {
		t.Fatalf("cancelled commit persisted %d rows", persisted)
	}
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

func TestPrivateMemoryUniqueConstraintRollbackKeepsHandleUsable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT UNIQUE ON CONFLICT ROLLBACK)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES ('baseline')`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES ('pending')`)

	_, err = tx.QueryOne(ctx, runtime.Query{
		Kind:       runtime.NewString("sql_exec"),
		Expression: runtime.NewString(`INSERT INTO users(name) VALUES ('baseline')`),
	})
	requireSQLiteDriverError(t, err)

	rollbackErr := tx.Rollback()
	rollbackCause := requireSQLiteDriverError(t, rollbackErr)

	if err := tx.Close(); err != nil {
		t.Fatalf("first close after confirmed rollback: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("second close after confirmed rollback: %v", err)
	}
	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	assertFinishedSQLiteDriverCause(t, err, rollbackCause)

	assertOnlyUserName(t, ctx, db, "baseline")
	assertManagedTransactionCanCommit(t, ctx, db)
}

func TestPrivateMemoryTriggerRollbackKeepsHandleUsable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES ('baseline')`)
	queryExecForTest(t, ctx, db, `
		CREATE TRIGGER rollback_users BEFORE INSERT ON users
		BEGIN
			SELECT RAISE(ROLLBACK, 'trigger rollback');
		END
	`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}

	_, err = tx.QueryOne(ctx, runtime.Query{
		Kind:       runtime.NewString("sql_exec"),
		Expression: runtime.NewString(`INSERT INTO users(name) VALUES ('rejected')`),
	})
	requireSQLiteDriverError(t, err)

	closeErr := tx.Close()
	closeCause := requireSQLiteDriverError(t, closeErr)

	if err := tx.Close(); err != nil {
		t.Fatalf("first repeated close after confirmed trigger rollback: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("second repeated close after confirmed trigger rollback: %v", err)
	}
	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	assertFinishedSQLiteDriverCause(t, err, closeCause)

	assertOnlyUserName(t, ctx, db, "baseline")
	assertManagedTransactionCanCommit(t, ctx, db)
}

func TestPrivateMemoryRawCommitKeepsHandleUsable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	queryExecForTest(t, ctx, tx, `INSERT INTO users(name) VALUES ('committed')`)
	queryExecForTest(t, ctx, tx, `COMMIT`)

	commitErr := tx.Commit()
	commitCause := requireSQLiteDriverError(t, commitErr)

	if err := tx.Close(); err != nil {
		t.Fatalf("first close after confirmed raw commit: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("second close after confirmed raw commit: %v", err)
	}
	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	assertFinishedSQLiteDriverCause(t, err, commitCause)

	assertOnlyUserName(t, ctx, db, "committed")
	assertManagedTransactionCanCommit(t, ctx, db)
}

func TestFinishedCommitErrorsRetainDriverCause(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		open   func(*testing.T, context.Context) *Connection
		pooled bool
	}{
		{name: "private-memory", open: openMemoryDB},
		{name: "pooled-file-backed", open: openFileDB, pooled: true},
	} {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := testCase.open(t, ctx)
			if testCase.pooled {
				// Pin the pool to the connection configured by PRAGMA below.
				db.db.SetMaxOpenConns(1)
			}

			queryExecForTest(t, ctx, db, `PRAGMA foreign_keys = ON`)
			queryExecForTest(t, ctx, db, `CREATE TABLE parents (id INTEGER PRIMARY KEY)`)
			queryExecForTest(t, ctx, db, `CREATE TABLE children (parent_id INTEGER REFERENCES parents(id) DEFERRABLE INITIALLY DEFERRED)`)

			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatalf("begin transaction: %v", err)
			}
			foreignKeys := queryRowsForTest(t, ctx, tx, `PRAGMA foreign_keys`)
			if got := objectField(t, ctx, mustObjectAt(t, ctx, foreignKeys, 0), "foreign_keys"); got != runtime.NewInt(1) {
				t.Fatalf("expected foreign keys enabled on the transaction connection, got %v", got)
			}
			queryExecForTest(t, ctx, tx, `INSERT INTO children(parent_id) VALUES (42)`)

			commitErr := tx.Commit()
			commitCause := requireSQLiteDriverError(t, commitErr)

			assertFinishedCause := func(operation string, err error) {
				t.Helper()

				if !errors.Is(err, errTransactionDone) {
					t.Errorf("%s error did not include transaction-finished cause: %v", operation, err)
				}
				if !errors.Is(err, commitCause) {
					t.Errorf("%s error did not retain the original commit cause: %v", operation, err)
				}
				cause := requireSQLiteDriverError(t, err)
				if cause.Code() != commitCause.Code() {
					t.Errorf("%s error retained a different SQLite driver code: got %d, want %d", operation, cause.Code(), commitCause.Code())
				}
			}

			assertFinishedCause("second commit", tx.Commit())

			_, err = tx.Query(ctx, runtime.Query{
				Kind:       runtime.NewString("sql"),
				Expression: runtime.NewString(`SELECT 1`),
			})
			assertFinishedCause("query after commit", err)
		})
	}
}

func assertOnlyUserName(t *testing.T, ctx context.Context, db *Connection, expected string) {
	t.Helper()

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users ORDER BY name`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString(expected) {
		t.Fatalf("expected only user %q to remain, got %v", expected, got)
	}
}

func assertManagedTransactionCanCommit(t *testing.T, ctx context.Context, db *Connection) {
	t.Helper()

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction after SQLite rollback: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit transaction after SQLite rollback: %v", err)
	}
}

func requireSQLiteDriverError(t *testing.T, err error) *sqlite.Error {
	t.Helper()

	var driverErr *sqlite.Error
	if !errors.As(err, &driverErr) {
		t.Fatalf("expected a SQLite driver error, got %v", err)
	}

	return driverErr
}

func assertFinishedSQLiteDriverCause(t *testing.T, err error, original *sqlite.Error) {
	t.Helper()

	if !errors.Is(err, errTransactionDone) {
		t.Fatalf("expected a finished-transaction error, got %v", err)
	}
	if !errors.Is(err, original) {
		t.Fatalf("finished-transaction error did not retain the original SQLite cause: %v", err)
	}
	if cause := requireSQLiteDriverError(t, err); cause.Code() != original.Code() {
		t.Fatalf("finished-transaction error retained SQLite code %d, want %d", cause.Code(), original.Code())
	}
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
	injectedErr := errors.New("injected driver rollback failure")
	releaseRollback := make(chan struct{})
	hooks := &privateMemoryLifecycleHooks{
		rollbackStarted: make(chan struct{}),
		rollbackRelease: releaseRollback,
		rollbackError:   injectedErr,
	}
	hooks.releaseRollback()
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("unexpected begin error: %v", err)
	}

	err = tx.Rollback()
	if !errors.Is(err, injectedErr) {
		t.Fatalf("expected driver rollback failure, got %v", err)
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
	if _, err := db.Begin(ctx); !errors.Is(err, errMemoryHandleUnusable) {
		t.Fatalf("expected begin to reject the terminal private handle, got %v", err)
	}
	if err := tx.Close(); !errors.Is(err, injectedErr) {
		t.Fatalf("expected transaction close to preserve the injected rollback failure, got %v", err)
	}
	if err := tx.Close(); !errors.Is(err, injectedErr) {
		t.Fatalf("expected repeated transaction close to preserve the injected rollback failure, got %v", err)
	}
	if got := db.db.Stats().OpenConnections; got != 1 {
		t.Fatalf("expected the terminal handle to retain only its original connection, got %d", got)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close after injected rollback failure: %v", err)
	}
	if got := db.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("expected rollback failure cleanup to close the connection, got %d", got)
	}
}

func TestPrivateMemoryCancellationRollbackRetainsBothErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	injectedErr := errors.New("injected cancellation rollback failure")
	hooks := &privateMemoryLifecycleHooks{
		rollbackStarted: make(chan struct{}),
		rollbackRelease: make(chan struct{}),
		rollbackError:   injectedErr,
	}
	db := openControlledMemoryDB(t, hooks)

	txCtx, cancel := context.WithCancel(ctx)
	tx, err := db.Begin(txCtx)
	if err != nil {
		cancel()
		t.Fatalf("begin transaction: %v", err)
	}
	defer cancel()
	defer hooks.releaseRollback()

	cancel()
	select {
	case <-hooks.rollbackStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation watcher did not start rollback")
	}
	hooks.releaseRollback()

	select {
	case <-tx.done:
	case <-time.After(2 * time.Second):
		t.Fatal("transaction did not finish after injected rollback failure")
	}

	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	if !errors.Is(err, context.Canceled) || !errors.Is(err, injectedErr) {
		t.Fatalf("expected subsequent transaction operation to retain both causes, got %v", err)
	}
	if err := tx.Close(); !errors.Is(err, injectedErr) {
		t.Fatalf("expected transaction close to expose the driver rollback failure, got %v", err)
	}
	if err := tx.Close(); !errors.Is(err, injectedErr) {
		t.Fatalf("expected repeated transaction close to expose the driver rollback failure, got %v", err)
	}
}

func TestPrivateMemoryCancelledCommitReportsCleanupResultToClose(t *testing.T) {
	t.Parallel()

	injectedErr := errors.New("injected rollback cleanup failure after cancelled commit")
	for _, testCase := range []struct {
		name        string
		rollbackErr error
	}{
		{name: "successful cleanup"},
		{name: "failed cleanup", rollbackErr: injectedErr},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			hooks := &privateMemoryLifecycleHooks{
				commitStarted:   make(chan struct{}),
				rollbackStarted: make(chan struct{}),
				rollbackRelease: make(chan struct{}),
				rollbackError:   testCase.rollbackErr,
				waitCommit:      true,
			}
			if testCase.rollbackErr != nil {
				hooks.expectedCloseError = testCase.rollbackErr
			}

			db := openControlledMemoryDB(t, hooks)
			queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
			txCtx, cancelTx := context.WithCancel(ctx)
			tx, err := db.Begin(txCtx)
			if err != nil {
				cancelTx()
				t.Fatalf("begin transaction: %v", err)
			}

			commitResult := make(chan error, 1)
			closeResult := make(chan error, 1)
			txCloseResult := make(chan error, 1)
			commitFinished := false
			closeFinished := false
			txCloseFinished := false
			defer func() {
				cancelTx()
				hooks.releaseRollback()
				if !commitFinished {
					select {
					case <-commitResult:
					case <-time.After(2 * time.Second):
						t.Error("cancelled commit did not stop during cleanup")
					}
				}
				if !closeFinished {
					select {
					case <-closeResult:
					case <-time.After(2 * time.Second):
						t.Error("parent close did not stop during cleanup")
					}
				}
				if !txCloseFinished {
					select {
					case <-txCloseResult:
					case <-time.After(2 * time.Second):
						t.Error("transaction close did not stop during cleanup")
					}
				}
			}()

			go func() {
				commitResult <- tx.Commit()
			}()
			select {
			case <-hooks.commitStarted:
			case <-time.After(2 * time.Second):
				t.Fatal("commit did not reach the controlled driver")
			}

			cancelTx()
			select {
			case <-hooks.rollbackStarted:
			case <-time.After(2 * time.Second):
				t.Fatal("cancelled commit did not begin rollback cleanup")
			}

			go func() {
				closeResult <- db.Close()
			}()
			select {
			case <-db.closeStarted:
			case <-time.After(2 * time.Second):
				t.Fatal("parent close did not enter its closed state")
			}
			go func() {
				txCloseResult <- tx.Close()
			}()

			hooks.releaseRollback()

			select {
			case err := <-commitResult:
				commitFinished = true
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected cancelled commit result, got %v", err)
				}

				if testCase.rollbackErr != nil && !errors.Is(err, testCase.rollbackErr) {
					t.Fatalf("commit result omitted rollback cleanup failure: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("cancelled commit did not return after rollback cleanup")
			}

			select {
			case err := <-closeResult:
				closeFinished = true
				if testCase.rollbackErr == nil && err != nil {
					t.Fatalf("parent close returned the cancelled commit error after successful cleanup: %v", err)
				}

				if testCase.rollbackErr != nil && !errors.Is(err, testCase.rollbackErr) {
					t.Fatalf("parent close omitted rollback cleanup failure: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("parent close did not return after rollback cleanup")
			}

			select {
			case err := <-txCloseResult:
				txCloseFinished = true
				if testCase.rollbackErr == nil && err != nil {
					t.Fatalf("transaction close returned the cancelled commit error after successful cleanup: %v", err)
				}

				if testCase.rollbackErr != nil && !errors.Is(err, testCase.rollbackErr) {
					t.Fatalf("transaction close omitted rollback cleanup failure: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("transaction close did not return after rollback cleanup")
			}
		})
	}
}

func TestPrivateMemoryTransactionCloseSuppressesCancellationError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	txCtx, cancel := context.WithCancel(ctx)
	tx, err := db.Begin(txCtx)
	if err != nil {
		cancel()
		t.Fatalf("unexpected begin error: %v", err)
	}

	stopTransactionContextWatcher(t, tx)
	cancel()
	if err := tx.Close(); err != nil {
		t.Fatalf("transaction close returned a cancellation error after rollback: %v", err)
	}

	_, err = tx.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected later transaction operations to retain cancellation state, got %v", err)
	}

	queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
}

func TestPrivateMemoryParentCloseAfterCancellationIsIdempotent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	txCtx, cancel := context.WithCancel(ctx)
	tx, err := db.Begin(txCtx)
	if err != nil {
		cancel()
		t.Fatalf("unexpected begin error: %v", err)
	}

	stopTransactionContextWatcher(t, tx)
	cancel()
	if err := db.Close(); err != nil {
		t.Fatalf("parent close returned a cancellation error after rollback: %v", err)
	}

	if err := tx.Commit(); !errors.Is(err, errParentClosed) {
		t.Fatalf("expected commit after parent close to return parent-closed error, got %v", err)
	}
	if err := tx.Rollback(); !errors.Is(err, errParentClosed) {
		t.Fatalf("expected rollback after parent close to return parent-closed error, got %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("repeated transaction close failed: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("repeated parent close failed: %v", err)
	}
}

func TestPrivateMemoryRollbackRetainsOwnershipUntilDriverReturns(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hooks := &privateMemoryLifecycleHooks{
		rollbackStarted: make(chan struct{}),
		rollbackRelease: make(chan struct{}),
	}
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Grace"))

	txCtx, cancel := context.WithCancel(ctx)
	tx, err := db.Begin(txCtx)
	if err != nil {
		cancel()
		t.Fatalf("unexpected begin error: %v", err)
	}
	defer cancel()
	defer hooks.releaseRollback()

	cancel()
	select {
	case <-hooks.rollbackStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("driver rollback did not start after transaction cancellation")
	}

	_, err = db.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT name FROM users`),
	})
	if !errors.Is(err, errMemoryParentQueryDuringTransaction) {
		t.Fatalf("expected parent query to remain rejected during rollback, got %v", err)
	}

	if _, err := db.Begin(ctx); !errors.Is(err, errMemoryTransactionActive) {
		t.Fatalf("expected second begin to remain rejected during driver rollback, got %v", err)
	}

	hooks.releaseRollback()
	select {
	case <-tx.done:
	case <-time.After(2 * time.Second):
		t.Fatal("transaction did not finish after driver rollback returned")
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString("Grace") {
		t.Fatalf("expected parent access after rollback, got %v", got)
	}
}

func stopTransactionContextWatcher(t *testing.T, tx *Transaction) {
	t.Helper()

	tx.mu.Lock()
	defer tx.mu.Unlock()

	if tx.stopContext == nil || !tx.stopContext() {
		t.Fatal("transaction context watcher already started")
	}
	tx.stopContext = nil
}

func TestPrivateMemoryBeginCancellationRollsBackBeforeParentAccess(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hooks := &privateMemoryLifecycleHooks{
		beginStarted:   make(chan struct{}),
		waitAfterBegin: true,
	}
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Grace"))

	beginCtx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	beginFinished := false
	defer func() {
		cancel()
		if beginFinished {
			return
		}

		select {
		case <-result:
		case <-time.After(2 * time.Second):
			t.Error("cancelled BEGIN did not stop during test cleanup")
		}
	}()
	go func() {
		_, err := db.Begin(beginCtx)
		result <- err
	}()

	select {
	case <-hooks.beginStarted:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("driver did not pause after executing BEGIN")
	}

	cancel()
	select {
	case err := <-result:
		beginFinished = true
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancelled BEGIN, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("BEGIN cleanup did not finish after cancellation")
	}

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString("Grace") {
		t.Fatalf("expected parent access after cancelled BEGIN cleanup, got %v", got)
	}
}

func TestPrivateMemoryBeginCancellationErrorAfterExecutionMakesHandleUnusable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hooks := &privateMemoryLifecycleHooks{
		beginStarted:            make(chan struct{}),
		waitAfterBegin:          true,
		returnContextAfterBegin: true,
	}
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Grace"))

	beginCtx, cancel := context.WithCancel(ctx)
	type beginResult struct {
		tx  *Transaction
		err error
	}
	result := make(chan beginResult, 1)
	beginFinished := false
	defer func() {
		cancel()
		if beginFinished {
			return
		}

		select {
		case <-result:
		case <-time.After(2 * time.Second):
			t.Error("cancelled BEGIN did not stop during test cleanup")
		}
	}()
	go func() {
		tx, err := db.Begin(beginCtx)
		result <- beginResult{tx: tx, err: err}
	}()

	select {
	case <-hooks.beginStarted:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("driver did not pause after executing BEGIN")
	}

	cancel()
	select {
	case got := <-result:
		beginFinished = true
		if got.tx != nil {
			t.Fatalf("cancelled BEGIN returned a usable transaction: %v", got.tx)
		}
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("expected cancelled BEGIN, got %v", got.err)
		}
		if !errors.Is(got.err, errMemoryHandleUnusable) {
			t.Fatalf("expected unconfirmed transaction state to make the handle unusable, got %v", got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("BEGIN state inspection did not finish after cancellation")
	}

	// Unlike the successful-return cancellation case, the driver reports an
	// error after BEGIN took effect, leaving its state unconfirmed.
	if _, err := db.Query(ctx, runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT name FROM users`),
	}); !errors.Is(err, errMemoryHandleUnusable) {
		t.Fatalf("expected parent query to reject the unusable handle rather than use a replacement database, got %v", err)
	}
	if _, err := db.Begin(ctx); !errors.Is(err, errMemoryHandleUnusable) {
		t.Fatalf("expected managed begin to reject the unusable handle, got %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close unusable private-memory handle: %v", err)
	}
	if got := db.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("expected close to release the dedicated connection, got %d open connections", got)
	}
}

func TestPrivateMemoryBeginCancellationBeforeExecutionPreservesParent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hooks := &privateMemoryLifecycleHooks{
		beginStarted:    make(chan struct{}),
		waitBeforeBegin: true,
	}
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)
	queryExecForTest(t, ctx, db, `INSERT INTO users(name) VALUES (?)`, runtime.NewString("Grace"))

	beginCtx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	beginFinished := false
	defer func() {
		cancel()
		if beginFinished {
			return
		}

		select {
		case <-result:
		case <-time.After(2 * time.Second):
			t.Error("cancelled BEGIN did not stop during test cleanup")
		}
	}()
	go func() {
		_, err := db.Begin(beginCtx)
		result <- err
	}()

	select {
	case <-hooks.beginStarted:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("driver did not pause before forwarding BEGIN")
	}

	cancel()
	select {
	case err := <-result:
		beginFinished = true
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancelled BEGIN, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("BEGIN admission did not finish after cancellation")
	}

	hooks.waitBeforeBegin = false

	rows := queryRowsForTest(t, ctx, db, `SELECT name FROM users`)
	assertArrayLen(t, ctx, rows, 1)
	if got := objectField(t, ctx, mustObjectAt(t, ctx, rows, 0), "name"); got != runtime.NewString("Grace") {
		t.Fatalf("expected original row after pre-execution cancellation, got %v", got)
	}

	recoveryCtx, cancelRecovery := context.WithTimeout(ctx, 2*time.Second)
	defer cancelRecovery()
	tx, err := db.Begin(recoveryCtx)
	if err != nil {
		t.Fatalf("begin failed after pre-execution cancellation: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback after pre-execution cancellation: %v", err)
	}
}

func TestPrivateMemoryCancellationRollbackRacesParentClose(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	injectedErr := errors.New("injected driver rollback failure during parent close")
	hooks := &privateMemoryLifecycleHooks{
		rollbackStarted:    make(chan struct{}),
		rollbackRelease:    make(chan struct{}),
		rollbackError:      injectedErr,
		expectedCloseError: injectedErr,
	}
	db := openControlledMemoryDB(t, hooks)
	queryExecForTest(t, ctx, db, `CREATE TABLE users (name TEXT NOT NULL)`)

	txCtx, cancel := context.WithCancel(ctx)
	tx, err := db.Begin(txCtx)
	if err != nil {
		cancel()
		t.Fatalf("unexpected begin error: %v", err)
	}
	defer hooks.releaseRollback()

	cancel()
	select {
	case <-hooks.rollbackStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("driver rollback did not start after transaction cancellation")
	}

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- db.Close()
	}()

	select {
	case <-db.closeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("parent close did not enter its closed state")
	}

	hooks.releaseRollback()

	select {
	case <-tx.done:
	case <-time.After(2 * time.Second):
		t.Fatal("transaction did not finish during concurrent parent close")
	}

	select {
	case err := <-closeResult:
		if !errors.Is(err, injectedErr) {
			t.Fatalf("expected parent close to expose the driver rollback failure, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("parent close did not finish after driver rollback returned")
	}

	if err := tx.Close(); !errors.Is(err, injectedErr) {
		t.Fatalf("expected transaction close to expose the driver rollback failure, got %v", err)
	}
	if err := tx.Close(); !errors.Is(err, injectedErr) {
		t.Fatalf("expected repeated transaction close to expose the driver rollback failure, got %v", err)
	}
}

func TestTransactionQueryAdmissionRespectsCancellation(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"private-memory", "file-backed", "shared-uri"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			var db *Connection
			switch mode {
			case "private-memory":
				db = openMemoryDB(t, ctx)
			case "file-backed":
				db = openFileDB(t, ctx)
			case "shared-uri":
				uri := "file:ferret_transaction_query_admission?mode=memory&cache=shared"
				opened, err := Open(ctx, OpenOptions{URI: stringPtr(uri)})
				if err != nil {
					t.Fatalf("open shared URI database: %v", err)
				}
				db = opened
				t.Cleanup(func() {
					if err := db.Close(); err != nil {
						t.Errorf("close shared URI database: %v", err)
					}
				})
			}

			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatalf("begin transaction: %v", err)
			}
			defer tx.Close()

			const queryID int64 = 512
			state := &heldSQLiteQueryState{
				entered: make(chan struct{}),
				release: make(chan struct{}),
			}
			heldSQLiteQueries.Store(queryID, state)
			defer func() {
				state.releaseOnce.Do(func() {
					close(state.release)
				})
				heldSQLiteQueries.Delete(queryID)
			}()

			queryAContext, cancelA := context.WithTimeout(context.Background(), 10*time.Second)
			queryBBase, cancelB := context.WithCancel(context.Background())
			queryBContext := &admissionObservedContext{
				Context:  queryBBase,
				observed: make(chan struct{}),
			}
			queryAResult := make(chan error, 1)
			queryBResult := make(chan error, 1)
			queryAFinished := false
			queryBFinished := false
			defer func() {
				cancelA()
				cancelB()
				state.releaseOnce.Do(func() {
					close(state.release)
				})
				if !queryAFinished {
					select {
					case <-queryAResult:
					case <-time.After(2 * time.Second):
						t.Error("first transaction query did not stop during cleanup")
					}
				}
				if !queryBFinished {
					select {
					case <-queryBResult:
					case <-time.After(2 * time.Second):
						t.Error("second transaction query did not stop during cleanup")
					}
				}
			}()

			go func() {
				_, err := tx.Query(queryAContext, runtime.Query{
					Kind:       runtime.NewString("sql"),
					Expression: runtime.NewString(`SELECT ferret_test_hold_query(512)`),
				})
				queryAResult <- err
			}()

			select {
			case <-state.entered:
			case err := <-queryAResult:
				queryAFinished = true
				t.Fatalf("first query returned before entering the held SQLite function: %v", err)
			case <-queryAContext.Done():
				t.Fatalf("first query watchdog expired before entering SQLite: %v", queryAContext.Err())
			}

			go func() {
				_, err := tx.Query(queryBContext, runtime.Query{
					Kind:       runtime.NewString("sql"),
					Expression: runtime.NewString(`SELECT 1`),
				})
				queryBResult <- err
			}()

			select {
			case <-queryBContext.observed:
			case <-time.After(2 * time.Second):
				t.Fatal("second query did not reach transaction admission")
			}
			cancelB()

			select {
			case err := <-queryBResult:
				queryBFinished = true
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected waiting transaction query cancellation, got %v", err)
				}
			case <-queryAResult:
				queryAFinished = true
				t.Fatal("first query completed before its release signal")
			case <-time.After(2 * time.Second):
				t.Fatal("waiting transaction query did not return after cancellation")
			}

			state.releaseOnce.Do(func() {
				close(state.release)
			})

			select {
			case err := <-queryAResult:
				queryAFinished = true
				if err != nil {
					t.Fatalf("first transaction query failed after release: %v", err)
				}
			case <-queryAContext.Done():
				t.Fatalf("first query watchdog expired before query completion: %v", queryAContext.Err())
			}

			if err := tx.Rollback(); err != nil {
				t.Fatalf("rollback transaction: %v", err)
			}
		})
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
