package toml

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
		`return toml::decode(toml::encode({ count: 7 }))`,
		`RETURN TOML::DECODE(TOML::ENCODE({ count: 7 }))`,
		`Return Toml::Decode(Toml::Encode({ count: 7 }))`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `{"count":7}` {
			t.Fatalf("%s: got %s, want %s", query, got, `{"count":7}`)
		}
	}
}
