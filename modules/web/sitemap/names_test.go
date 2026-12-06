package sitemap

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
		`return web::sitemap::stream("http://127.0.0.1:1/sitemap.xml") != none`,
		`RETURN WEB::SITEMAP::STREAM("http://127.0.0.1:1/sitemap.xml") != NONE`,
		`Return Web::Sitemap::Stream("http://127.0.0.1:1/sitemap.xml") != None`,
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
