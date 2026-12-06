package archive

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
	writeZIPForTest(t, root, "a.zip", []archiveTestEntry{{name: "a.txt", body: "hello", mode: 0o644}})

	harness := sdktest.New(t, ferret.WithModules(New()), ferret.WithFSRoot(root), ferret.WithRuntimeParam("source", runtime.NewString("a.zip")))

	for _, query := range []string{
		`return archive::read(@source, "a.txt", { as: "string" })`,
		`RETURN ARCHIVE::READ(@source, "a.txt", { as: "string" })`,
		`Return Archive::Read(@source, "a.txt", { as: "string" })`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `"hello"` {
			t.Fatalf("%s: got %s, want %s", query, got, `"hello"`)
		}
	}
}
