package core

import (
	"database/sql"
	"database/sql/driver"
	"errors"
)

type privateTransactionInspection struct {
	inactive  bool
	started   bool
	err       error
}

// probePrivateTransactionState confirms an inactive connection only when a
// probe transaction and its rollback both succeed inside Conn.Raw.
func probePrivateTransactionState(conn *sql.Conn) privateTransactionInspection {
	var inspection privateTransactionInspection
	err := conn.Raw(func(raw any) error {
		driverConn, ok := raw.(driver.Conn)
		if !ok {
			return errors.New("SQLite driver connection does not support transaction inspection")
		}

		probe, err := driverConn.Begin()
		if probe != nil {
			inspection.started = true
		}

		if err != nil {
			return err
		}
		if probe == nil {
			return errors.New("SQLite driver returned a nil transaction during state inspection")
		}

		if err := probe.Rollback(); err != nil {
			return err
		}

		inspection.started = false
		inspection.inactive = true

		return nil
	})
	if err != nil {
		inspection.err = err
	}

	return inspection
}
