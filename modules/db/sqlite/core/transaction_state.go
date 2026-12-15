package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
)

type privateTransactionInspection struct {
	inactive bool
	started  bool
	err      error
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

		beginTxConn, ok := driverConn.(driver.ConnBeginTx)
		if !ok {
			return errors.New("SQLite driver connection does not support ConnBeginTx transaction inspection")
		}

		probe, err := beginTxConn.BeginTx(context.Background(), driver.TxOptions{})
		inspection.started = hasDriverTransaction(probe)

		if err != nil {
			return err
		}

		if !inspection.started {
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

func hasDriverTransaction(tx driver.Tx) bool {
	if tx == nil {
		return false
	}

	value := reflect.ValueOf(tx)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface,
		reflect.Map, reflect.Pointer, reflect.Slice:
		return !value.IsNil()
	default:
		return true
	}
}
