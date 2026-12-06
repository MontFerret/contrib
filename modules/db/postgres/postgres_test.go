package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestNewSmoke(t *testing.T) {
	mod := New()

	if mod == nil {
		t.Fatal("expected module to be non-nil")
	}

	if mod.Name() != "db/postgres" {
		t.Fatalf("expected module name %q, got %q", "db/postgres", mod.Name())
	}
}

func TestOpenValidationThroughFerret(t *testing.T) {
	t.Parallel()

	_, err := runFQL(t, `return db::postgres::open({})`)
	assertErrorContains(t, err, "exactly one of uri or structured connection fields must be provided")
}

func TestCloseRejectsWrongHandleThroughFerret(t *testing.T) {
	t.Parallel()

	_, err := runFQL(t, `return db::postgres::close("invalid")`)
	assertErrorContains(t, err, "expected Postgres database handle")
}

func TestIntegrationPostgresThroughFerret(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not set")
	}

	table := fmt.Sprintf("ferret_postgres_fql_%d", time.Now().UnixNano())
	initialDropSQL := rawFQLString(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
	createSQL := rawFQLString(fmt.Sprintf("CREATE TABLE %s (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL)", table))
	insertSQL := rawFQLString(fmt.Sprintf("INSERT INTO %s(name) VALUES ($1) RETURNING id, name", table))
	updateSQL := rawFQLString(fmt.Sprintf("UPDATE %s SET name = $1 WHERE name = $2", table))
	rollbackInsertSQL := rawFQLString(fmt.Sprintf("INSERT INTO %s(name) VALUES ($1)", table))
	selectSQL := rawFQLString(fmt.Sprintf("SELECT name FROM %s ORDER BY id", table))
	finalDropSQL := rawFQLString(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))

	output, err := runFQL(t, fmt.Sprintf(`
		let db = db::postgres::open({ uri: @dsn })
		let initialDrop = query one %s in db using sql_exec
		let created = query one %s in db using sql_exec
		let inserted = query one %s in db using sql with {
			params: ["Ada"]
		}
		let updated = query one %s in db using sql_exec with {
			params: ["Grace", "Ada"]
		}
		let tx = db::postgres::begin(db)
		let rollbackInsert = query one %s in tx using sql_exec with {
			params: ["Rolled Back"]
		}
		let rollback = db::postgres::rollback(tx)
		let rows = query %s in db using sql
		let finalDrop = query one %s in db using sql_exec
		let closed = db::postgres::close(db)
		return inserted.name == "Ada"
			and updated.rowsAffected == 1
			and updated.lastInsertId == none
			and length(rows) == 1
			and rows[0].name == "Grace"
	`, initialDropSQL, createSQL, insertSQL, updateSQL, rollbackInsertSQL, selectSQL, finalDropSQL),
		ferret.WithRuntimeParam("dsn", runtime.NewString(dsn)),
	)
	if err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}

	assertOutputBool(t, output, true)
}

func runFQL(t *testing.T, query string, opts ...ferret.Option) (*ferret.Content, error) {
	t.Helper()

	engineOpts := append([]ferret.Option{ferret.WithModules(New())}, opts...)
	harness := sdktest.New(t, engineOpts...)

	return collectResult(harness.Run(context.Background(), query))
}

func rawFQLString(value string) string {
	return "`" + value + "`"
}

func assertOutputBool(t *testing.T, output *ferret.Content, expected bool) {
	t.Helper()

	var actual bool
	if err := json.Unmarshal(output.Data, &actual); err != nil {
		t.Fatalf("failed to decode output bool: %v", err)
	}
	if actual != expected {
		t.Fatalf("expected output %v, got %v", expected, actual)
	}
}

func assertErrorContains(t *testing.T, err error, expected string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected error containing %q", expected)
	}
	if !strings.Contains(err.Error(), expected) {
		t.Fatalf("expected error containing %q, got %q", expected, err.Error())
	}
}
