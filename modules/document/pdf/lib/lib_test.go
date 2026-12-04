package lib

import (
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisterLib(t *testing.T) {
	library := runtime.NewLibrary()
	if err := RegisterLib(library.Namespace("document").Namespace("pdf")); err != nil {
		t.Fatalf("unexpected registration error: %v", err)
	}

	funcs, err := library.Build()
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	expected := []string{
		"document::pdf::open",
	}

	if funcs.Size() != len(expected) {
		t.Fatalf("expected %d registered functions, got %d", len(expected), funcs.Size())
	}

	names := funcs.List()
	slices.Sort(names)
	slices.Sort(expected)

	if !slices.Equal(names, expected) {
		t.Fatalf("unexpected registered names: got %v, want %v", names, expected)
	}

	for _, name := range names {
		if strings.HasPrefix(name, "PDF::") {
			t.Fatalf("unexpected top-level PDF alias %q", name)
		}
	}

	removed := []string{
		"document::pdf::blocks",
		"document::pdf::close",
		"document::pdf::page",
		"document::pdf::pages",
		"document::pdf::page_count",
		"document::pdf::page_info",
		"document::pdf::text",
	}
	for _, removedName := range removed {
		if slices.Contains(names, removedName) {
			t.Fatalf("removed function %q is still registered", removedName)
		}
	}
}
