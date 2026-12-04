package xlsx

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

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
