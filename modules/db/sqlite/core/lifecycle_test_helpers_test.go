package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"modernc.org/sqlite"
)

var privateMemoryLifecycleDSNID atomic.Uint64

func openControlledMemoryDB(t *testing.T, hooks *privateMemoryLifecycleHooks) *Connection {
	t.Helper()

	privateMemoryLifecycleDriverOnce.Do(func() {
		sql.Register(privateMemoryLifecycleDriverName, privateMemoryLifecycleDriver{
			base: &sqlite.Driver{},
		})
	})

	dsn := fmt.Sprintf("file:ferret_private_lifecycle_%d?mode=memory&cache=private", privateMemoryLifecycleDSNID.Add(1))
	privateMemoryLifecycleHooksByDSN.Store(dsn, hooks)

	db, err := sql.Open(privateMemoryLifecycleDriverName, dsn)
	if err != nil {
		privateMemoryLifecycleHooksByDSN.Delete(dsn)
		t.Fatalf("open controlled private-memory database: %v", err)
	}
	db.SetMaxOpenConns(1)

	conn, err := db.Conn(context.Background())
	if err != nil {
		_ = db.Close()
		privateMemoryLifecycleHooksByDSN.Delete(dsn)
		t.Fatalf("acquire controlled private-memory connection: %v", err)
	}

	connection := newPrivateMemoryConnection(db, conn)
	t.Cleanup(func() {
		if err := connection.Close(); err != nil && !errors.Is(err, hooks.expectedCloseError) {
			t.Errorf("close controlled private-memory database: %v", err)
		}
		privateMemoryLifecycleHooksByDSN.Delete(dsn)
	})

	return connection
}

func normalizeLifecycleCommand(query string) string {
	return strings.ToUpper(strings.TrimSpace(query))
}
