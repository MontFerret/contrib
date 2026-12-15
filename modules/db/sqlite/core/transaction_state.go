package core

import (
	"database/sql"
	"database/sql/driver"
	"errors"
)

// probePrivateTransactionState uses the driver's Begin contract because modernc
// does not expose SQLite's transaction-state API through its public connection.
func probePrivateTransactionState(conn *sql.Conn) (transactionMayBeActive bool, err error) {
	var probe driver.Tx
	err = conn.Raw(func(raw any) error {
		driverConn, ok := raw.(driver.Conn)
		if !ok {
			return errors.New("SQLite driver connection does not support transaction inspection")
		}

		var err error
		probe, err = driverConn.Begin()

		return err
	})
	if err != nil {
		return true, err
	}
	if probe == nil {
		return false, errors.New("SQLite driver returned a nil transaction during state inspection")
	}

	if err := probe.Rollback(); err != nil {
		return false, err
	}

	return false, nil
}
