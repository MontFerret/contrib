package core

import (
	"database/sql/driver"
	"fmt"

	"modernc.org/sqlite"
)

const privateMemoryLifecycleDriverName = "ferret_sqlite_private_memory_lifecycle"

var (
	privateMemoryLifecycleDriverOnce sync.Once
	privateMemoryLifecycleHooksByDSN sync.Map
)

type privateMemoryLifecycleDriver struct {
	base driver.Driver
}

func (d privateMemoryLifecycleDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}

	hooksValue, ok := privateMemoryLifecycleHooksByDSN.Load(name)
	if !ok {
		_ = conn.Close()

		return nil, fmt.Errorf("private-memory lifecycle hooks not found for %q", name)
	}

	return &privateMemoryLifecycleConn{
		Conn:  conn,
		hooks: hooksValue.(*privateMemoryLifecycleHooks),
	}, nil
}
