package article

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
		`return typename(web::article::extract("<html><body><p>hello</p></body></html>"))`,
		`RETURN TYPENAME(WEB::ARTICLE::EXTRACT("<html><body><p>hello</p></body></html>"))`,
		`Return Typename(Web::Article::Extract("<html><body><p>hello</p></body></html>"))`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `"Object"` {
			t.Fatalf("%s: got %s, want %s", query, got, `"Object"`)
		}
	}
}
