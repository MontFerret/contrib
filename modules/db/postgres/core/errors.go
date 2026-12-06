package core

import (
	"errors"
	"fmt"
	"strings"
)

var (
	errConnectionClosed = errors.New("database connection has been closed")
	errTransactionDone  = errors.New("transaction has already been finished")
	errParentClosed     = errors.New("parent database has been closed")
)

// OperationError wraps an error with the db::postgres operation context.
func OperationError(operation string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("db::postgres %s failed: %w", strings.ToLower(operation), err)
}

// OperationErrorf formats a db::postgres operation error.
func OperationErrorf(operation, format string, args ...any) error {
	return fmt.Errorf("db::postgres %s failed: %s", strings.ToLower(operation), fmt.Sprintf(format, args...))
}
