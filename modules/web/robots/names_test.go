package robots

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
		`return web::robots::allows(web::robots::parse("User-agent: *\nDisallow: /private"), "/private/x")`,
		`RETURN WEB::ROBOTS::ALLOWS(WEB::ROBOTS::PARSE("User-agent: *\nDisallow: /private"), "/private/x")`,
		`Return Web::Robots::Allows(Web::Robots::Parse("User-agent: *\nDisallow: /private"), "/private/x")`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `false` {
			t.Fatalf("%s: got %s, want %s", query, got, `false`)
		}
	}
}
