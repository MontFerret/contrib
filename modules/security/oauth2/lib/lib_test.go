package lib

import (
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisterLibRegistersCompleteNamespace(t *testing.T) {
	library := runtime.NewLibrary()
	if err := RegisterLib(library.Namespace("security").Namespace("oauth2")); err != nil {
		t.Fatalf("unexpected registration error: %v", err)
	}

	functions, err := library.Build()
	if err != nil {
		t.Fatalf("unexpected library build error: %v", err)
	}

	expected := []string{
		"security::oauth2::access_token",
		"security::oauth2::auth_header",
		"security::oauth2::client",
		"security::oauth2::client_credentials",
		"security::oauth2::discover",
		"security::oauth2::expired",
		"security::oauth2::expires_at",
		"security::oauth2::id_token",
		"security::oauth2::provider",
		"security::oauth2::refresh",
		"security::oauth2::refresh_token",
		"security::oauth2::scopes",
		"security::oauth2::token",
		"security::oauth2::token_type",
		"security::oauth2::valid_for",
	}

	actual := functions.List()
	slices.Sort(actual)
	slices.Sort(expected)

	if functions.Size() != len(expected) {
		t.Fatalf("registered %d functions, want %d", functions.Size(), len(expected))
	}
	if !slices.Equal(actual, expected) {
		t.Fatalf("registered names = %v, want %v", actual, expected)
	}

	// Every function is registered once, as a variadic definition that
	// validates its own arity.
	variadic := functions.Var().Names()
	slices.Sort(variadic)

	if !slices.Equal(variadic, expected) {
		t.Fatalf("variadic names = %v, want %v", variadic, expected)
	}
}

func TestRegisterLibIsAtomicOnDuplicate(t *testing.T) {
	library := runtime.NewLibrary()
	namespace := library.Namespace("security").Namespace("oauth2")

	// The uppercase spelling differs from the canonical "token" only by case,
	// so it must be treated as the same name and arity.
	namespace.Function().Var().Add("TOKEN", Token)
	if err := RegisterLib(namespace); err == nil {
		t.Fatal("expected duplicate registration error")
	}

	if library.Size() != 1 {
		t.Fatalf("registration was not atomic: size = %d, want 1", library.Size())
	}
}
