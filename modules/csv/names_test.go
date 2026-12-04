package csv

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
		`return csv::decode_rows("a,b")`,
		`RETURN CSV::DECODE_ROWS("a,b")`,
		`Return Csv::Decode_Rows("a,b")`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `[["a","b"]]` {
			t.Fatalf("%s: got %s, want %s", query, got, `[["a","b"]]`)
		}
	}
}
