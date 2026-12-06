package pdf

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

// TestFunctionNamesResolveCaseInsensitively pins the canonical lowercase
// spelling while keeping uppercase and mixed-case calls working.
func TestFunctionNamesResolveCaseInsensitively(t *testing.T) {
	root := t.TempDir()
	writePDFForTest(t, root, "a.pdf", []pdfTestPage{{Text: "hello"}})

	harness := sdktest.New(t, ferret.WithModules(New()), ferret.WithFSRoot(root), ferret.WithRuntimeParam("path", runtime.NewString("a.pdf")))

	for _, query := range []string{
		`return length(document::pdf::open(@path).pages)`,
		`RETURN LENGTH(DOCUMENT::PDF::OPEN(@path).pages)`,
		`Return Length(Document::Pdf::Open(@path).pages)`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `1` {
			t.Fatalf("%s: got %s, want %s", query, got, `1`)
		}
	}
}
