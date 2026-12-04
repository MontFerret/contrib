package xml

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
		`let doc = xml::decode("<a>hi</a>") return xml::text(xml::root(doc))`,
		`LET DOC = XML::DECODE("<a>hi</a>") RETURN XML::TEXT(XML::ROOT(DOC))`,
		`Let Doc = Xml::Decode("<a>hi</a>") Return Xml::Text(Xml::Root(Doc))`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `"hi"` {
			t.Fatalf("%s: got %s, want %s", query, got, `"hi"`)
		}
	}
}
