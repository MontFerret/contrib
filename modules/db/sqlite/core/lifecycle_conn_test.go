package core

import (
	"context"
	"database/sql/driver"
	"errors"
)

type privateMemoryLifecycleConn struct {
	driver.Conn
	hooks *privateMemoryLifecycleHooks
}

func (c *privateMemoryLifecycleConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if c.hooks.probeBeginError != nil {
		if c.hooks.probeBeginTypedNil {
			var tx *privateMemoryProbeTx

			return tx, c.hooks.probeBeginError
		}

		return nil, c.hooks.probeBeginError
	}

	beginTxConn, ok := c.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, errors.New("underlying SQLite connection does not support ConnBeginTx")
	}

	tx, err := beginTxConn.BeginTx(ctx, opts)
	if err != nil {
		return tx, err
	}

	if c.hooks.probeBeginAfterErr != nil {
		return tx, c.hooks.probeBeginAfterErr
	}

	if c.hooks.probeRollbackError != nil {
		return &privateMemoryProbeTx{
			Tx:          tx,
			rollbackErr: c.hooks.probeRollbackError,
		}, nil
	}

	return tx, nil
}

func (c *privateMemoryLifecycleConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	execer, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}

	switch normalizeLifecycleCommand(query) {
	case "BEGIN":
		if c.hooks.waitBeforeBegin {
			c.hooks.signalBeginStarted()
			<-ctx.Done()

			return nil, ctx.Err()
		}

		result, err := execer.ExecContext(ctx, query, args)
		if err != nil {
			return nil, err
		}

		if c.hooks.waitAfterBegin {
			c.hooks.signalBeginStarted()
			<-ctx.Done()
			if c.hooks.returnContextAfterBegin {
				return nil, ctx.Err()
			}

			return result, nil
		}

		return result, nil

	case "COMMIT":
		c.hooks.signalCommitStarted()
		if c.hooks.waitCommit {
			<-ctx.Done()

			return nil, ctx.Err()
		}

	case "ROLLBACK":
		if c.hooks.rollbackStarted != nil {
			c.hooks.signalRollbackStarted()
			<-c.hooks.rollbackRelease
			if c.hooks.rollbackError != nil {
				return nil, c.hooks.rollbackError
			}
		}
	}

	return execer.ExecContext(ctx, query, args)
}

func (c *privateMemoryLifecycleConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, errors.New("underlying SQLite connection does not support QueryContext")
	}

	return queryer.QueryContext(ctx, query, args)
}
