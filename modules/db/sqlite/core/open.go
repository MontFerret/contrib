package core

import (
	"context"
	"database/sql"
	"errors"

	// Register the pure-Go SQLite driver for database/sql.
	_ "modernc.org/sqlite"
)

const driverName = "sqlite"

// Open opens a SQLite database connection from validated options.
func Open(ctx context.Context, options OpenOptions) (*Connection, error) {
	return OpenWithPolicy(ctx, options, DefaultOpenPolicy())
}

// OpenWithPolicy opens a SQLite database connection after applying an open
// policy.
func OpenWithPolicy(ctx context.Context, options OpenOptions, policy OpenPolicy) (*Connection, error) {
	if err := policy.validate(options); err != nil {
		return nil, OperationError("OPEN", err)
	}

	dsn, err := options.dsn()
	if err != nil {
		return nil, OperationError("OPEN", err)
	}

	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, OperationError("OPEN", err)
	}

	if options.memoryProvided() {
		conn, err := db.Conn(ctx)
		if err != nil {
			return nil, OperationError("OPEN", errors.Join(err, db.Close()))
		}

		if err := conn.PingContext(ctx); err != nil {
			return nil, OperationError("OPEN", errors.Join(err, conn.Close(), db.Close()))
		}

		return newPrivateMemoryConnection(db, conn), nil
	}

	if err := db.PingContext(ctx); err != nil {
		return nil, OperationError("OPEN", errors.Join(err, db.Close()))
	}

	return NewConnection(db), nil
}
