package core

import "database/sql/driver"

type privateMemoryProbeTx struct {
	driver.Tx
	rollbackErr error
}

func (tx *privateMemoryProbeTx) Rollback() error {
	if tx.rollbackErr != nil {
		return tx.rollbackErr
	}

	return tx.Tx.Rollback()
}
