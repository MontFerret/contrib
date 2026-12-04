package lib

import (
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisterLib(t *testing.T) {
	library := runtime.NewLibrary()
	if err := RegisterLib(library.Namespace("document").Namespace("xlsx")); err != nil {
		t.Fatalf("unexpected registration error: %v", err)
	}

	funcs, err := library.Build()
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	// The canonical inventory: every export is registered exactly once, in
	// lowercase, with a fixed arity.
	expected := map[string]int{
		"document::xlsx::add_sheet":    2,
		"document::xlsx::append":       2,
		"document::xlsx::close":        1,
		"document::xlsx::create":       0,
		"document::xlsx::delete_sheet": 2,
		"document::xlsx::get":          2,
		"document::xlsx::open":         1,
		"document::xlsx::range":        2,
		"document::xlsx::save":         1,
		"document::xlsx::save_as":      2,
		"document::xlsx::set":          3,
		"document::xlsx::sheet":        2,
		"document::xlsx::sheets":       1,
		"document::xlsx::write_range":  3,
	}

	if funcs.Size() != len(expected) {
		t.Fatalf("expected %d registered functions, got %d", len(expected), funcs.Size())
	}

	names := funcs.List()
	want := make([]string, 0, len(expected))

	for name := range expected {
		want = append(want, name)
	}

	slices.Sort(want)

	if !slices.Equal(names, want) {
		t.Fatalf("unexpected registered names: got %v, want %v", names, want)
	}

	arities := map[int]func(string) bool{
		0: funcs.A0().Has,
		1: funcs.A1().Has,
		2: funcs.A2().Has,
		3: funcs.A3().Has,
		4: funcs.A4().Has,
	}

	for name, arity := range expected {
		for candidate, has := range arities {
			if got := has(name); got != (candidate == arity) {
				t.Fatalf("%s: arity %d registered = %t, want arity %d only", name, candidate, got, arity)
			}
		}

		if funcs.Var().Has(name) {
			t.Fatalf("%s: unexpected variadic registration", name)
		}

		// Legacy uppercase spellings resolve to the same canonical entry.
		if !arities[arity](strings.ToUpper(name)) {
			t.Fatalf("%s: uppercase lookup did not resolve", name)
		}
	}
}
