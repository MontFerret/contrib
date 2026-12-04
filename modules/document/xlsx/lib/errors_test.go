package lib

import (
	"context"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestFunctionErrorsUseCanonicalLowercaseNames(t *testing.T) {
	ctx := context.Background()

	_, err := Open(ctx, runtime.NewInt(1))
	if err == nil || !strings.Contains(err.Error(), "document::xlsx open failed: path must be a string") {
		t.Fatalf("expected canonical open error, got %v", err)
	}

	_, err = Sheets(ctx, runtime.NewString("not a workbook"))
	if err == nil || !strings.Contains(err.Error(), "document::xlsx sheets failed: expected XLSX workbook handle") {
		t.Fatalf("expected canonical sheets error, got %v", err)
	}

	_, err = Get(ctx, runtime.NewString("not a sheet"), runtime.NewString("A1"))
	if err == nil || !strings.Contains(err.Error(), "document::xlsx get failed: expected XLSX worksheet handle") {
		t.Fatalf("expected canonical get error, got %v", err)
	}

	workbook, err := Create(ctx)
	if err != nil {
		t.Fatalf("unexpected create error: %v", err)
	}

	defer func() {
		_, _ = Close(ctx, workbook)
	}()

	_, err = AddSheet(ctx, workbook, runtime.NewInt(1))
	if err == nil || !strings.Contains(err.Error(), "document::xlsx add_sheet failed: name must be a string") {
		t.Fatalf("expected canonical add_sheet error, got %v", err)
	}
}
