package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"

	commonresource "github.com/MontFerret/contrib/pkg/common/resource"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Connection is an opaque SQLite database handle exposed to Ferret.
type Connection struct {
	db              *sql.DB
	memoryConn      *sql.Conn
	memoryGate      chan struct{}
	txs             map[*Transaction]struct{}
	activeTx        *Transaction
	memoryConnErr   error
	closeStarted    chan struct{}
	closeDone       chan struct{}
	closeErr        error
	mu              sync.Mutex
	id              uint64
	closed          bool
}

// NewConnection creates a tracked SQLite connection handle.
func NewConnection(db *sql.DB) *Connection {
	return &Connection{
		db:           db,
		txs:          make(map[*Transaction]struct{}),
		closeDone:    make(chan struct{}),
		id:           newResourceID(),
	}
}

func newPrivateMemoryConnection(db *sql.DB, conn *sql.Conn) *Connection {
	connection := NewConnection(db)
	connection.memoryConn = conn
	connection.memoryGate = make(chan struct{}, 1)
	connection.closeStarted = make(chan struct{})

	return connection
}

func (c *Connection) Query(ctx context.Context, q runtime.Query) (runtime.List, error) {
	if c.memoryConn == nil {
		db, err := c.database("QUERY")
		if err != nil {
			return nil, err
		}

		return querySQL(ctx, "QUERY", db, q)
	}

	if err := c.acquireMemoryGate(ctx, "QUERY"); err != nil {
		return nil, err
	}
	defer c.releaseMemoryGate()

	conn, err := c.memoryRunner("QUERY")
	if err != nil {
		return nil, err
	}

	result, err := querySQL(ctx, "QUERY", conn, q)
	c.recordMemoryConnectionError(err)

	return result, err
}

func (c *Connection) QueryOne(ctx context.Context, q runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, q, c.Query)
}

func (c *Connection) QueryCount(ctx context.Context, q runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, q, c.Query)
}

func (c *Connection) QueryExists(ctx context.Context, q runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, q, c.Query)
}

func (c *Connection) Begin(ctx context.Context) (*Transaction, error) {
	if c.memoryConn == nil {
		db, err := c.database("BEGIN")
		if err != nil {
			return nil, err
		}

		sqlTx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return nil, OperationError("BEGIN", err)
		}

		tx := NewTransaction(c, sqlTx)

		if err := c.addTransaction(tx); err != nil {
			closeErr := tx.Close()

			return nil, errors.Join(err, closeErr)
		}

		return tx, nil
	}

	if err := c.acquireMemoryGate(ctx, "BEGIN"); err != nil {
		return nil, err
	}
	defer c.releaseMemoryGate()

	conn, err := c.memoryRunner("BEGIN")
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, OperationError("BEGIN", err)
	}

	transactionMayBeActive, stateErr := probePrivateTransactionState(conn)
	if stateErr != nil {
		c.recordMemoryConnectionError(stateErr)
		if !transactionMayBeActive {
			c.markMemoryConnectionUnusable(stateErr)

			return nil, OperationError("BEGIN", errors.Join(errMemoryHandleUnusable, stateErr))
		}

		return nil, OperationError("BEGIN", errors.Join(errMemoryTransactionActive, stateErr))
	}
	if transactionMayBeActive {
		return nil, OperationError("BEGIN", errMemoryTransactionActive)
	}

	if err := ctx.Err(); err != nil {
		return nil, OperationError("BEGIN", err)
	}

	_, err = conn.ExecContext(ctx, "BEGIN")
	if err != nil {
		transactionMayBeActive, stateErr := probePrivateTransactionState(conn)
		if stateErr != nil {
			if !transactionMayBeActive {
				terminalErr := errors.Join(err, stateErr)
				c.markMemoryConnectionUnusable(terminalErr)

				return nil, OperationError("BEGIN", errors.Join(errMemoryHandleUnusable, terminalErr, ctx.Err()))
			}
			if rollbackErr := c.rollbackPrivateBegin(conn); rollbackErr != nil {
				terminalErr := errors.Join(err, stateErr, rollbackErr)
				c.markMemoryConnectionUnusable(terminalErr)

				return nil, OperationError("BEGIN", errors.Join(terminalErr, ctx.Err()))
			}
		} else if transactionMayBeActive {
			if rollbackErr := c.rollbackPrivateBegin(conn); rollbackErr != nil {
				terminalErr := errors.Join(err, rollbackErr)
				c.markMemoryConnectionUnusable(terminalErr)

				return nil, OperationError("BEGIN", errors.Join(terminalErr, ctx.Err()))
			}
		}

		c.recordMemoryConnectionError(err)

		return nil, OperationError("BEGIN", errors.Join(err, ctx.Err()))
	}

	if err := ctx.Err(); err != nil {
		if rollbackErr := c.rollbackPrivateBegin(conn); rollbackErr != nil {
			terminalErr := errors.Join(err, rollbackErr)
			c.markMemoryConnectionUnusable(terminalErr)

			return nil, OperationError("BEGIN", terminalErr)
		}

		return nil, OperationError("BEGIN", err)
	}

	tx := newPrivateMemoryTransaction(c, conn)
	if err := c.addTransaction(tx); err != nil {
		if rollbackErr := c.rollbackPrivateBegin(conn); rollbackErr != nil {
			terminalErr := errors.Join(err, rollbackErr)
			c.markMemoryConnectionUnusable(terminalErr)

			return nil, errors.Join(err, OperationError("ROLLBACK", terminalErr))
		}

		return nil, err
	}

	tx.watchContext(ctx)
	if err := ctx.Err(); err != nil {
		tx.rollbackAfterContextCancellation(ctx)

		return nil, OperationError("BEGIN", err)
	}

	return tx, nil
}

func (c *Connection) rollbackPrivateBegin(conn *sql.Conn) error {
	_, err := conn.ExecContext(context.Background(), "ROLLBACK")

	return err
}

func (c *Connection) Close() error {
	c.mu.Lock()

	if c.closed {
		done := c.closeDone
		c.mu.Unlock()
		<-done

		c.mu.Lock()
		err := c.closeErr
		c.mu.Unlock()

		return err
	}

	c.closed = true
	if c.closeStarted != nil {
		close(c.closeStarted)
	}
	txs := make([]*Transaction, 0, len(c.txs))

	for tx := range c.txs {
		txs = append(txs, tx)
	}

	c.txs = make(map[*Transaction]struct{})
	db := c.db
	memoryConn := c.memoryConn
	c.mu.Unlock()

	if memoryConn != nil {
		c.memoryGate <- struct{}{}
	}

	errs := make([]error, 0)

	for _, tx := range txs {
		if err := tx.closeFromParent(); err != nil {
			errs = append(errs, err)
		}
	}

	if memoryConn != nil {
		if err := memoryConn.Close(); err != nil && !errors.Is(err, sql.ErrConnDone) {
			errs = append(errs, err)
		}
	}

	if err := db.Close(); err != nil {
		errs = append(errs, err)
	}

	if memoryConn != nil {
		c.releaseMemoryGate()
	}

	var closeErr error
	if err := errors.Join(errs...); err != nil {
		closeErr = OperationError("CLOSE", err)
	}

	c.mu.Lock()
	c.closeErr = closeErr
	close(c.closeDone)
	err := c.closeErr
	c.mu.Unlock()

	return err
}

func (c *Connection) ResourceID() uint64 {
	return c.id
}

func (c *Connection) String() string {
	return commonresource.Display("db.sqlite.connection")
}

func (c *Connection) Hash() uint64 {
	return commonresource.Hash("db.sqlite.connection", c.id)
}

func (c *Connection) Copy() runtime.Value {
	return c
}

func (c *Connection) MarshalJSON() ([]byte, error) {
	return commonresource.MarshalDisplayJSON("db.sqlite.connection")
}

func (c *Connection) database(operation string) (*sql.DB, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, OperationError(operation, errConnectionClosed)
	}

	return c.db, nil
}

func (c *Connection) memoryRunner(operation string) (*sql.Conn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, OperationError(operation, errConnectionClosed)
	}

	if c.memoryConnErr != nil {
		return nil, OperationError(operation, errors.Join(errMemoryHandleUnusable, c.memoryConnErr))
	}

	if c.activeTx != nil {
		if operation == "QUERY" {
			return nil, OperationError(operation, errMemoryParentQueryDuringTransaction)
		}

		return nil, OperationError(operation, errMemoryTransactionActive)
	}

	return c.memoryConn, nil
}

func (c *Connection) memoryConnectionFailure(operation string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.memoryConnErr == nil {
		return nil
	}

	return OperationError(operation, errors.Join(errMemoryHandleUnusable, c.memoryConnErr))
}

func (c *Connection) acquireMemoryGate(ctx context.Context, operation string) error {
	if err := ctx.Err(); err != nil {
		return OperationError(operation, err)
	}

	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return OperationError(operation, errConnectionClosed)
	}

	select {
	case c.memoryGate <- struct{}{}:
	case <-ctx.Done():
		return OperationError(operation, ctx.Err())
	}

	if err := ctx.Err(); err != nil {
		c.releaseMemoryGate()

		return OperationError(operation, err)
	}

	c.mu.Lock()
	closed = c.closed
	c.mu.Unlock()
	if closed {
		c.releaseMemoryGate()

		return OperationError(operation, errConnectionClosed)
	}

	return nil
}

func (c *Connection) releaseMemoryGate() {
	<-c.memoryGate
}

func (c *Connection) recordMemoryConnectionError(err error) {
	if c.memoryConn == nil || (!errors.Is(err, driver.ErrBadConn) && !errors.Is(err, sql.ErrConnDone)) {
		return
	}

	c.markMemoryConnectionUnusable(err)
}

func (c *Connection) markMemoryConnectionUnusable(err error) {
	if c.memoryConn == nil || err == nil {
		return
	}

	c.mu.Lock()
	if c.memoryConnErr == nil {
		c.memoryConnErr = err
	}
	c.mu.Unlock()
}

func (c *Connection) addTransaction(tx *Transaction) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return OperationError("BEGIN", errConnectionClosed)
	}

	if c.memoryConn != nil && c.activeTx != nil {
		return OperationError("BEGIN", errMemoryTransactionActive)
	}

	c.txs[tx] = struct{}{}

	if c.memoryConn != nil {
		c.activeTx = tx
	}

	return nil
}

func (c *Connection) removeTransaction(tx *Transaction) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.txs, tx)
	if c.activeTx == tx {
		c.activeTx = nil
	}
}

func (c *Connection) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.closed
}
