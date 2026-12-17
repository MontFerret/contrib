package core

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if err := registerQueryStartedFunction(); err != nil {
		fmt.Fprintf(os.Stderr, "register query-started SQLite test function: %v\n", err)
		os.Exit(1)
	}
	if err := registerHeldSQLiteQuery(); err != nil {
		fmt.Fprintf(os.Stderr, "register held-query SQLite test function: %v\n", err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}
