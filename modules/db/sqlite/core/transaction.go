package core

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	commonresource "github.com/MontFerret/contrib/pkg/common/resource"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Transaction is an opaque SQLite transaction handle exposed to Ferret.
type Transaction struct {
	parent         *Connection
	tx             *sql.Tx
	privateConn    *sql.Conn
	privateMemory  bool
	operationGate  chan struct{}
	lifetimeCtx    context.Context
	done           chan struct{}
	stopContext    func() bool
	completionErr  error
	cleanupErr     error
	contextErr     error
	mu             sync.Mutex
	id             uint64
	finished       bool
	closedByParent bool
}

type privateCompletionOptions struct {
	allowParentClosed    bool
	closedByParent       bool
	returnIfFinished     bool
	suppressContextError bool
	contextErr           error
}

// NewTransaction creates a tracked SQLite transaction handle.
func NewTransaction(parent *Connection, tx *sql.Tx) *Transaction {
	return &Transaction{
		parent:        parent,
		tx:            tx,
		operationGate: make(chan struct{}, 1),
		done:          make(chan struct{}),
		id:            newResourceID(),
	}
}

func newPrivateMemoryTransaction(parent *Connection, conn *sql.Conn) *Transaction {
	return &Transaction{
		parent:        parent,
		privateConn:   conn,
		privateMemory: true,
		operationGate: make(chan struct{}, 1),
		done:          make(chan struct{}),
		id:            newResourceID(),
	}
}

func (t *Transaction) Query(ctx context.Context, q runtime.Query) (runtime.List, error) {
	if err := t.acquireOperation(ctx, "QUERY"); err != nil {
		return nil, err
	}
	defer t.releaseOperation()

	t.mu.Lock()
	runner, err := t.activeRunnerLocked("QUERY")
	if err != nil {
		t.mu.Unlock()

		return nil, err
	}

	queryCtx := ctx
	cancel := func() {}
	if t.lifetimeCtx != nil {
		queryCtx, cancel = context.WithCancel(ctx)
		stop := context.AfterFunc(t.lifetimeCtx, cancel)
		defer stop()
	}
	t.mu.Unlock()
	defer cancel()

	result, err := querySQL(queryCtx, "QUERY", runner, q)
	t.parent.recordMemoryConnectionError(err)

	return result, err
}

func (t *Transaction) QueryOne(ctx context.Context, q runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, q, t.Query)
}

func (t *Transaction) QueryCount(ctx context.Context, q runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, q, t.Query)
}

func (t *Transaction) QueryExists(ctx context.Context, q runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, q, t.Query)
}

func (t *Transaction) Commit() error {
	if t.privateMemory {
		return t.finishPrivate("COMMIT", privateCompletionOptions{})
	}

	return t.finishPooled("COMMIT", (*sql.Tx).Commit)
}

func (t *Transaction) Rollback() error {
	if t.privateMemory {
		return t.finishPrivate("ROLLBACK", privateCompletionOptions{})
	}

	return t.finishPooled("ROLLBACK", func(tx *sql.Tx) error {
		err := tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			return nil
		}

		return err
	})
}

func (t *Transaction) Close() error {
	if t.privateMemory {
		return t.finishPrivate("ROLLBACK", privateCompletionOptions{
			allowParentClosed:    true,
			returnIfFinished:     true,
			suppressContextError: true,
		})
	}

	t.acquireCompletion()
	defer t.releaseOperation()

	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()

		return nil
	}

	if t.tx == nil {
		t.mu.Unlock()

		return OperationError("ROLLBACK", errTransactionDone)
	}

	tx := t.tx
	t.mu.Unlock()

	err := tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}

	t.mu.Lock()
	t.completeLocked(false, err, false)
	t.mu.Unlock()

	if err != nil {
		return OperationError("ROLLBACK", err)
	}

	return nil
}

func (t *Transaction) ResourceID() uint64 {
	return t.id
}

func (t *Transaction) String() string {
	return commonresource.Display("db.sqlite.transaction")
}

func (t *Transaction) Hash() uint64 {
	return commonresource.Hash("db.sqlite.transaction", t.id)
}

func (t *Transaction) Copy() runtime.Value {
	return t
}

func (t *Transaction) MarshalJSON() ([]byte, error) {
	return commonresource.MarshalDisplayJSON("db.sqlite.transaction")
}

func (t *Transaction) activeTxLocked(operation string) (*sql.Tx, error) {
	if t.closedByParent {
		return nil, OperationError(operation, errParentClosed)
	}

	if t.finished {
		return nil, t.finishedError(operation)
	}

	if t.parent.isClosed() {
		return nil, OperationError(operation, errParentClosed)
	}

	if t.lifetimeCtx != nil {
		if err := t.lifetimeCtx.Err(); err != nil {
			return nil, OperationError(operation, err)
		}
	}

	if err := t.parent.memoryConnectionFailure(operation); err != nil {
		return nil, err
	}

	return t.tx, nil
}

func (t *Transaction) activeRunnerLocked(operation string) (queryExecutor, error) {
	if !t.privateMemory {
		tx, err := t.activeTxLocked(operation)
		if err != nil {
			return nil, err
		}

		return tx, nil
	}

	if t.closedByParent {
		return nil, OperationError(operation, errParentClosed)
	}

	if t.finished {
		return nil, t.finishedError(operation)
	}

	if t.parent.isClosed() {
		return nil, OperationError(operation, errParentClosed)
	}

	if t.lifetimeCtx != nil {
		if err := t.lifetimeCtx.Err(); err != nil {
			return nil, OperationError(operation, err)
		}
	}

	if err := t.parent.memoryConnectionFailure(operation); err != nil {
		return nil, err
	}

	return t.privateConn, nil
}

func (t *Transaction) finishPooled(operation string, complete func(*sql.Tx) error) error {
	t.acquireCompletion()
	defer t.releaseOperation()

	t.mu.Lock()
	if t.closedByParent {
		t.mu.Unlock()

		return OperationError(operation, errParentClosed)
	}

	if t.finished {
		err := t.finishedError(operation)
		t.mu.Unlock()

		return err
	}

	if t.parent.isClosed() {
		t.mu.Unlock()

		return OperationError(operation, errParentClosed)
	}

	tx := t.tx
	if tx == nil {
		err := t.finishedError(operation)
		t.mu.Unlock()

		return err
	}

	var contextErr error
	if t.lifetimeCtx != nil {
		contextErr = t.lifetimeCtx.Err()
	}

	if contextErr != nil {
		t.contextErr = contextErr
		t.mu.Unlock()

		err := tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			err = nil
		}
		t.mu.Lock()
		t.completeLocked(false, err, false)
		t.mu.Unlock()

		return OperationError(operation, errors.Join(contextErr, err))
	}

	t.mu.Unlock()

	err := complete(tx)

	t.mu.Lock()
	t.completeLocked(false, err, false)
	t.mu.Unlock()

	if err != nil {
		return OperationError(operation, err)
	}

	return nil
}

func (t *Transaction) closeFromParent() error {
	if t.privateMemory {
		return t.finishPrivate("ROLLBACK", privateCompletionOptions{
			allowParentClosed:    true,
			closedByParent:       true,
			returnIfFinished:     true,
			suppressContextError: true,
		})
	}

	t.acquireCompletion()
	defer t.releaseOperation()

	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()

		return nil
	}

	if t.tx == nil {
		t.mu.Unlock()

		return nil
	}

	tx := t.tx
	t.mu.Unlock()

	err := tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}

	t.mu.Lock()
	t.completeLocked(true, err, false)
	t.mu.Unlock()

	return err
}

func (t *Transaction) watchContext(ctx context.Context) {
	done := ctx.Done()
	t.mu.Lock()
	if !t.finished {
		t.lifetimeCtx = ctx
		if done != nil {
			t.stopContext = context.AfterFunc(ctx, func() {
				t.rollbackAfterContextCancellation(ctx)
			})
		}
	}
	t.mu.Unlock()
}

func (t *Transaction) rollbackAfterContextCancellation(ctx context.Context) {
	if t.privateMemory {
		_ = t.finishPrivate("ROLLBACK", privateCompletionOptions{
			allowParentClosed:    true,
			returnIfFinished:     true,
			suppressContextError: true,
			contextErr:           ctx.Err(),
		})

		return
	}

	t.acquireCompletion()
	defer t.releaseOperation()

	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()

		return
	}

	t.contextErr = ctx.Err()
	tx := t.tx
	t.mu.Unlock()

	err := tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}

	t.mu.Lock()
	t.completeLocked(false, err, false)
	t.mu.Unlock()
}

func (t *Transaction) finishedError(operation string) error {
	return OperationError(operation, errors.Join(
		errTransactionDone,
		t.contextErr,
		t.completionErr,
	))
}

func (t *Transaction) finishPrivate(operation string, options privateCompletionOptions) error {
	t.acquireCompletion()
	defer t.releaseOperation()

	t.mu.Lock()
	if !options.allowParentClosed && (t.closedByParent || t.parent.isClosed()) {
		t.mu.Unlock()

		return OperationError(operation, errParentClosed)
	}

	if t.finished {
		if options.closedByParent {
			t.closedByParent = true
		}
		if options.returnIfFinished {
			err := t.cleanupErr
			t.mu.Unlock()

			if err != nil {
				return OperationError(operation, err)
			}

			return nil
		}

		err := t.finishedError(operation)
		t.mu.Unlock()

		return err
	}

	if options.contextErr == nil && t.lifetimeCtx != nil {
		options.contextErr = t.lifetimeCtx.Err()
	}
	t.contextErr = options.contextErr
	completionOperation := operation
	if options.contextErr != nil {
		completionOperation = "ROLLBACK"
	}

	conn := t.privateConn
	lifetimeCtx := t.lifetimeCtx
	t.mu.Unlock()

	if conn == nil {
		return OperationError(operation, errTransactionDone)
	}

	completionCtx := context.Background()
	if completionOperation == "COMMIT" && lifetimeCtx != nil {
		completionCtx = lifetimeCtx
	}

	_, completionErr := conn.ExecContext(completionCtx, completionOperation)
	var cleanupErr error
	if completionOperation == "ROLLBACK" {
		cleanupErr = completionErr
	}

	if completionOperation == "COMMIT" && completionErr != nil {
		if contextErr := completionCtx.Err(); contextErr != nil {
			options.contextErr = errors.Join(options.contextErr, contextErr)
		}

		_, cleanupErr = conn.ExecContext(context.Background(), "ROLLBACK")
	}

	var rollbackInspectionErr error
	terminal := false
	if cleanupErr != nil {
		inspection := probePrivateTransactionState(conn)
		if inspection.err != nil || !inspection.inactive {
			terminal = true
			rollbackInspectionErr = errors.Join(errMemoryTransactionStateUnknown, inspection.err)
			cleanupErr = errors.Join(cleanupErr, rollbackInspectionErr)
		}
	}

	recordedErr := completionErr
	if completionOperation == "COMMIT" {
		recordedErr = errors.Join(completionErr, cleanupErr)
	} else {
		recordedErr = errors.Join(completionErr, rollbackInspectionErr)
	}

	t.mu.Lock()
	t.contextErr = options.contextErr
	t.cleanupErr = cleanupErr
	if !terminal {
		t.cleanupErr = nil
	}
	t.completeLocked(options.closedByParent, recordedErr, terminal)
	t.mu.Unlock()

	returnErr := recordedErr
	if !options.suppressContextError {
		returnErr = errors.Join(options.contextErr, returnErr)
	}
	if returnErr != nil {
		return OperationError(operation, returnErr)
	}

	return nil
}

func (t *Transaction) acquireOperation(ctx context.Context, operation string) error {
	if err := ctx.Err(); err != nil {
		return OperationError(operation, err)
	}

	select {
	case t.operationGate <- struct{}{}:
	case <-ctx.Done():
		return OperationError(operation, ctx.Err())
	}

	if err := ctx.Err(); err != nil {
		t.releaseOperation()

		return OperationError(operation, err)
	}

	return nil
}

func (t *Transaction) acquireCompletion() {
	t.operationGate <- struct{}{}
}

func (t *Transaction) releaseOperation() {
	<-t.operationGate
}

func (t *Transaction) completeLocked(parent bool, err error, terminal bool) {
	if t.parent.isClosed() {
		parent = true
	}

	t.tx = nil
	t.privateConn = nil
	t.lifetimeCtx = nil
	t.finished = true
	t.closedByParent = parent
	t.completionErr = err

	if t.stopContext != nil {
		t.stopContext()
		t.stopContext = nil
	}

	if terminal && err != nil {
		t.parent.markMemoryConnectionUnusable(err)
	}

	t.parent.removeTransaction(t)
	close(t.done)
}
