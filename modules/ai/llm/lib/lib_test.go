package lib

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisterLib(t *testing.T) {
	library := runtime.NewLibrary()
	RegisterLib(library.Namespace("ai").Namespace("llm"))

	functions, err := library.Build()
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	expected := []string{
		"ai::llm::chat",
		"ai::llm::classify",
		"ai::llm::extract",
		"ai::llm::fork",
		"ai::llm::generate",
		"ai::llm::history",
		"ai::llm::model",
		"ai::llm::reset",
		"ai::llm::session",
		"ai::llm::summarize",
	}

	if functions.Size() != len(expected) {
		t.Fatalf("expected %d registered functions, got %d", len(expected), functions.Size())
	}

	names := functions.List()
	slices.Sort(names)
	slices.Sort(expected)

	if !slices.Equal(names, expected) {
		t.Fatalf("unexpected registered names: got %v, want %v", names, expected)
	}
}

// TestRegisterLibPreservesLegacyInventory pins the pre-migration export surface
// (AI::LLM with uppercase names) so the canonical lowercase registration keeps
// every function at its original arity without case-only duplicates.
func TestRegisterLibPreservesLegacyInventory(t *testing.T) {
	legacy := map[string]string{
		"AI::LLM::MODEL":     "2",
		"AI::LLM::SESSION":   "2",
		"AI::LLM::GENERATE":  "var",
		"AI::LLM::CHAT":      "var",
		"AI::LLM::SUMMARIZE": "var",
		"AI::LLM::EXTRACT":   "var",
		"AI::LLM::CLASSIFY":  "var",
		"AI::LLM::RESET":     "1",
		"AI::LLM::FORK":      "1",
		"AI::LLM::HISTORY":   "1",
	}

	library := runtime.NewLibrary()
	RegisterLib(library.Namespace("ai").Namespace("llm"))

	functions, err := library.Build()
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	actual := make(map[string]string)
	collect := func(arity string, names []string) {
		for _, name := range names {
			normalized := strings.ToUpper(name)
			if previous, exists := actual[normalized]; exists {
				t.Fatalf("duplicate registration for %s at arities %s and %s", normalized, previous, arity)
			}

			actual[normalized] = arity
		}
	}

	collect("var", functions.Var().Names())
	collect("0", functions.A0().Names())
	collect("1", functions.A1().Names())
	collect("2", functions.A2().Names())
	collect("3", functions.A3().Names())
	collect("4", functions.A4().Names())

	if !maps.Equal(actual, legacy) {
		t.Fatalf("unexpected inventory by normalized name and arity: got %v, want %v", actual, legacy)
	}

	for name := range legacy {
		for _, spelling := range []string{name, strings.ToLower(name)} {
			if !functions.Has(spelling) {
				t.Fatalf("expected %q to resolve", spelling)
			}
		}
	}
}
