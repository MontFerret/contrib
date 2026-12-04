package xlsx

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestNewSmoke(t *testing.T) {
	mod := New()

	if mod == nil {
		t.Fatal("expected module to be non-nil")
	}
	if mod.Name() != "document/xlsx" {
		t.Fatalf("expected module name %q, got %q", "document/xlsx", mod.Name())
	}
}

func TestModuleRunsWorkbookWorkflowFromFQL(t *testing.T) {
	t.Parallel()

	harness := sdktest.New(t, ferret.WithModules(New()))

	output, err := collectResult(harness.Run(context.Background(), `
		let workbook = document::xlsx::create()
		let source = document::xlsx::sheet(workbook, "Sheet1")

		document::xlsx::write_range(source, "A1:C4", [
			["Name", "Active", "Score"],
			["Alice", true, 92],
			["Bob", false, 81],
			[none, none, none]
		])

		let rows = query "A1:C4" in source with {
			headers: true,
			trimEmptyRows: true
		}
		let first = query one "A2:C3" in source
		let count = query count "A2:C3" in source
		let exists = query exists "A2:C3" in source

		return rows[0].Name == "Alice"
			and rows[0].Active == true
			and rows[0].Score == 92
			and source[~ "A2:C3"][1][0] == "Bob"
			and first[0] == "Alice"
			and count == 2
			and exists
			and document::xlsx::close(workbook)
	`))
	if err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}

	var actual bool
	if err := json.Unmarshal(output.Data, &actual); err != nil {
		t.Fatalf("failed to decode output: %v", err)
	}
	if !actual {
		t.Fatal("expected FQL workflow to return true")
	}
}

func TestModuleSavesAndReopensWorkbookFromFQL(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := "report.xlsx"
	harness := sdktest.New(t,
		ferret.WithModules(New()),
		ferret.WithFSRoot(root),
		ferret.WithRuntimeParam("path", runtime.NewString(path)),
	)
	output, err := collectResult(harness.Run(context.Background(), `
		let workbook = document::xlsx::create()
		let sheet = document::xlsx::sheet(workbook, "Sheet1")
		document::xlsx::set(sheet, "A1", "Saved")
		document::xlsx::save_as(workbook, @path)
		document::xlsx::set(sheet, "A2", "Again")
		document::xlsx::save(workbook)
		document::xlsx::close(workbook)

		let reopened = document::xlsx::open(@path)
		let reopenedSheet = document::xlsx::sheet(reopened, "Sheet1")
		let ok = document::xlsx::get(reopenedSheet, "A1") == "Saved"
			and document::xlsx::get(reopenedSheet, "A2") == "Again"
		document::xlsx::close(reopened)
		return ok
	`))
	if err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}

	var actual bool
	if err := json.Unmarshal(output.Data, &actual); err != nil {
		t.Fatalf("failed to decode output: %v", err)
	}
	if !actual {
		t.Fatal("expected FQL save/reopen workflow to return true")
	}
}

func TestModuleSaveAsHonorsReadOnlyFSFromFQL(t *testing.T) {
	t.Parallel()

	harness := sdktest.New(t,
		ferret.WithModules(New()),
		ferret.WithFSRoot(t.TempDir()),
		ferret.WithFSReadOnly(),
	)

	_, err := collectResult(harness.Run(context.Background(), `
		let workbook = document::xlsx::create()
		document::xlsx::save_as(workbook, "blocked.xlsx")
		return true
	`))
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("expected read-only filesystem error, got %v", err)
	}
}

func TestModuleResolvesFunctionNamesCaseInsensitively(t *testing.T) {
	t.Parallel()

	// The canonical lowercase query exercises every exported function so each
	// spelling below covers the full registered surface.
	const canonical = `
		let workbook = document::xlsx::create()
		let sheet = document::xlsx::sheet(workbook, "Sheet1")
		document::xlsx::add_sheet(workbook, "Extra")
		document::xlsx::set(sheet, "A1", "Name")
		document::xlsx::write_range(sheet, "A2", [["Alice"], ["Bob"]])
		document::xlsx::append(sheet, [["Carol"]])
		document::xlsx::save_as(workbook, "case.xlsx")
		document::xlsx::delete_sheet(workbook, "Extra")
		document::xlsx::save(workbook)
		document::xlsx::close(workbook)

		let reopened = document::xlsx::open("case.xlsx")
		let reopenedSheet = document::xlsx::sheet(reopened, "Sheet1")
		let result = {
			sheets: document::xlsx::sheets(reopened),
			first: document::xlsx::get(reopenedSheet, "A1"),
			rows: document::xlsx::range(reopenedSheet, "A1:A4")
		}
		document::xlsx::close(reopened)

		return result
	`
	const expected = `{"first":"Name","rows":[["Name"],["Alice"],["Bob"],["Carol"]],"sheets":["Sheet1"]}`

	qualifiedName := regexp.MustCompile(`document::xlsx::[a-z_]+`)
	cases := []struct {
		spell func(string) string
		name  string
	}{
		{name: "lowercase", spell: strings.ToLower},
		{name: "uppercase", spell: strings.ToUpper},
		{name: "mixed-case", spell: mixedCaseName},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			query := qualifiedName.ReplaceAllStringFunc(canonical, tc.spell)
			if tc.name != "lowercase" && query == canonical {
				t.Fatal("expected the query to use a non-canonical spelling")
			}

			harness := sdktest.New(t,
				ferret.WithModules(New()),
				ferret.WithFSRoot(t.TempDir()),
			)

			output, err := collectResult(harness.Run(context.Background(), query))
			if err != nil {
				t.Fatalf("unexpected run error: %v", err)
			}

			var actual, want any
			if err := json.Unmarshal(output.Data, &actual); err != nil {
				t.Fatalf("failed to decode output: %v", err)
			}

			if err := json.Unmarshal([]byte(expected), &want); err != nil {
				t.Fatalf("failed to decode expectation: %v", err)
			}

			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("unexpected result: got %s, want %s", output.Data, expected)
			}
		})
	}
}

// mixedCaseName capitalizes each namespace and word segment, for example
// document::xlsx::write_range becomes Document::Xlsx::Write_Range.
func mixedCaseName(name string) string {
	runes := []rune(name)
	upper := true

	for i, r := range runes {
		if upper {
			runes[i] = unicode.ToUpper(r)
		}

		upper = r == ':' || r == '_'
	}

	return string(runes)
}
