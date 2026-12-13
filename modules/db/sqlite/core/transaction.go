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
	lifetimeCtx    context.Context
	done           chan struct{}
	stopContext    func() bool
	completionErr  error
	contextErr     error
	mu             sync.Mutex
	id             uint64
	finished       bool
	closedByParent bool
}

// NewTransaction creates a tracked SQLite transaction handle.
func NewTransaction(parent *Connection, tx *sql.Tx) *Transaction {
	return &Transaction{
		parent: parent,
		tx:     tx,
		done:   make(chan struct{}),
		id:     newResourceID(),
	}
}

func (t *Transaction) Query(ctx context.Context, q runtime.Query) (runtime.List, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	tx, err := t.activeTxLocked("QUERY")
	if err != nil {
		return nil, err
	}

	queryCtx := ctx
	cancel := func() {}
	if t.lifetimeCtx != nil {
		queryCtx, cancel = context.WithCancel(ctx)
		stop := context.AfterFunc(t.lifetimeCtx, cancel)
		defer stop()
	}
	defer cancel()

	result, err := querySQL(queryCtx, "QUERY", tx, q)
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
	return t.finish("COMMIT", (*sql.Tx).Commit)
}

func (t *Transaction) Rollback() error {
	return t.finish("ROLLBACK", func(tx *sql.Tx) error {
		err := tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			return nil
		}

		return err
	})
}

func (t *Transaction) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.finished {
		return nil
	}

	err := t.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}
	t.completeLocked(false, err)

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

	if err := t.expireLocked(operation); err != nil {
		return nil, err
	}

	if err := t.parent.memoryConnectionFailure(operation); err != nil {
		return nil, err
	}

	return t.tx, nil
}

func (t *Transaction) finish(operation string, complete func(*sql.Tx) error) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closedByParent {
		return OperationError(operation, errParentClosed)
	}

	if t.finished {
		return t.finishedError(operation)
	}

	if t.parent.isClosed() {
		return OperationError(operation, errParentClosed)
	}

	if err := t.expireLocked(operation); err != nil {
		return err
	}

	err := complete(t.tx)
	t.completeLocked(false, err)

	if err != nil {
		return OperationError(operation, err)
	}

	return nil
}

func (t *Transaction) closeFromParent() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.finished {
		return nil
	}

	err := t.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}
	t.completeLocked(true, err)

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
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.finished {
		return
	}

	t.contextErr = ctx.Err()
	err := t.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}
	t.completeLocked(false, err)
}

func (t *Transaction) expireLocked(operation string) error {
	if t.lifetimeCtx == nil {
		return nil
	}

	err := t.lifetimeCtx.Err()
	if err == nil {
		return nil
	}

	t.contextErr = err
	rollbackErr := t.tx.Rollback()
	if errors.Is(rollbackErr, sql.ErrTxDone) {
		rollbackErr = nil
	}
	t.completeLocked(false, rollbackErr)

	if rollbackErr != nil {
		return OperationError(operation, errors.Join(err, rollbackErr))
	}

	return OperationError(operation, err)
}

func (t *Transaction) finishedError(operation string) error {
	if t.completionErr != nil {
		return OperationError(operation, t.completionErr)
	}

	if t.contextErr != nil {
		return OperationError(operation, t.contextErr)
	}

	return OperationError(operation, errTransactionDone)
}

func (t *Transaction) completeLocked(parent bool, err error) {
	t.tx = nil
	t.lifetimeCtx = nil
	t.finished = true
	t.closedByParent = parent
	t.completionErr = err

	if t.stopContext != nil {
		t.stopContext()
		t.stopContext = nil
	}

	if err != nil {
		t.parent.markMemoryConnectionUnusable(err)
	}

	t.parent.removeTransaction(t)
	close(t.done)
}
