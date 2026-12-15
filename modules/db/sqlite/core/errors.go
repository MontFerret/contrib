package core

import (
	"errors"
	"fmt"
	"strings"
)

var (
	errConnectionClosed                   = errors.New("database connection has been closed")
	errMemoryHandleUnusable               = errors.New("private in-memory database handle is no longer usable")
	errMemoryParentQueryDuringTransaction = errors.New("an active transaction is in progress; query through the transaction handle")
	errMemoryTransactionActive            = errors.New("an active transaction already exists on this private in-memory database")
	errMemoryTransactionStateUnknown      = errors.New("could not safely determine the private in-memory database transaction state")
	errTransactionDone                    = errors.New("transaction has already been finished")
	errParentClosed                       = errors.New("parent database has been closed")
)

// OperationError wraps an error with the db::sqlite operation context.
func OperationError(operation string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("db::sqlite %s failed: %w", strings.ToLower(operation), err)
}

// OperationErrorf formats a db::sqlite operation error.
func OperationErrorf(operation, format string, args ...any) error {
	return fmt.Errorf("db::sqlite %s failed: %s", strings.ToLower(operation), fmt.Sprintf(format, args...))
}
