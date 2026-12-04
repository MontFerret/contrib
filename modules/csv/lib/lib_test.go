package lib

import (
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisterLib(t *testing.T) {
	lib := runtime.NewLibrary()
	if err := RegisterLib(lib.Namespace("csv")); err != nil {
		t.Fatalf("unexpected registration error: %v", err)
	}
	if err := RegisterLib(lib.Namespace("csv")); err == nil {
		t.Fatal("expected duplicate registration error")
	}

	funcs, err := lib.Build()
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	expected := []string{
		"csv::decode",
		"csv::decode_rows",
		"csv::decode_stream",
		"csv::decode_rows_stream",
		"csv::encode",
	}

	if funcs.Size() != len(expected) {
		t.Fatalf("expected %d registered functions, got %d", len(expected), funcs.Size())
	}

	for _, name := range expected {
		if !funcs.Has(name) {
			t.Fatalf("expected function %q to be registered", name)
		}
	}

	names := funcs.List()
	slices.Sort(names)
	slices.Sort(expected)

	if !slices.Equal(names, expected) {
		t.Fatalf("unexpected registered names: got %v, want %v", names, expected)
	}
}
