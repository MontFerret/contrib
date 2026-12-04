package lib

import (
	"slices"
	"testing"

	"github.com/MontFerret/contrib/modules/security/jwt/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisterLib(t *testing.T) {
	library := runtime.NewLibrary()
	if err := RegisterLib(library.Namespace("security").Namespace("jwt"), core.Config{}); err != nil {
		t.Fatalf("unexpected registration error: %v", err)
	}

	funcs, err := library.Build()
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	expected := []string{
		"security::jwt::hmac_key",
		"security::jwt::inspect",
		"security::jwt::private_key",
		"security::jwt::public_key",
		"security::jwt::sign",
		"security::jwt::verify",
	}

	names := funcs.List()
	slices.Sort(names)

	if !slices.Equal(names, expected) {
		t.Fatalf("unexpected registered names: got %v, want %v", names, expected)
	}
}
