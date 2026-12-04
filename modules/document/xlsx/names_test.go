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
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestFunctionNamesResolveCaseInsensitively(t *testing.T) {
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
