package core

import (
	"database/sql/driver"
	"testing"
)

type privateMemoryValueTx int

func (privateMemoryValueTx) Commit() error {
	return nil
}

func (privateMemoryValueTx) Rollback() error {
	return nil
}

func TestHasDriverTransaction(t *testing.T) {
	var nilTx driver.Tx
	var typedNil *privateMemoryProbeTx

	for _, testCase := range []struct {
		name string
		tx   driver.Tx
		want bool
	}{
		{name: "nil interface", tx: nilTx, want: false},
		{name: "typed nil pointer", tx: typedNil, want: false},
		{name: "non-nil pointer", tx: &privateMemoryProbeTx{}, want: true},
		{name: "non-pointer implementation", tx: privateMemoryValueTx(1), want: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := hasDriverTransaction(testCase.tx); got != testCase.want {
				t.Fatalf("hasDriverTransaction(%T) = %t, want %t", testCase.tx, got, testCase.want)
			}
		})
	}
}
