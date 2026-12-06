package sqlite

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

// TestFunctionNamesResolveCaseInsensitively pins the canonical lowercase
// spelling while keeping uppercase and mixed-case calls working.
func TestFunctionNamesResolveCaseInsensitively(t *testing.T) {
	harness := sdktest.New(t, ferret.WithModules(New()))

	for _, query := range []string{
		`return db::sqlite::close(db::sqlite::open({ memory: true }))`,
		`RETURN DB::SQLITE::CLOSE(DB::SQLITE::OPEN({ memory: TRUE }))`,
		`Return Db::Sqlite::Close(Db::Sqlite::Open({ memory: True }))`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `true` {
			t.Fatalf("%s: got %s, want %s", query, got, `true`)
		}
	}
}
