package rest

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
		`return typename(net::rest::client({ baseUrl: "http://127.0.0.1:1" }))`,
		`RETURN TYPENAME(NET::REST::CLIENT({ baseUrl: "http://127.0.0.1:1" }))`,
		`Return Typename(Net::Rest::Client({ baseUrl: "http://127.0.0.1:1" }))`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `"Queryable"` {
			t.Fatalf("%s: got %s, want %s", query, got, `"Queryable"`)
		}
	}
}
