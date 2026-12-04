package lib

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestFunctionsValidateArity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		function runtime.Function
		name     string
		min      int
		max      int
	}{
		{name: "discover", function: Discover, min: 1, max: 2},
		{name: "provider", function: Provider, min: 1, max: 1},
		{name: "client", function: Client, min: 2, max: 2},
		{name: "client_credentials", function: ClientCredentials, min: 1, max: 2},
		{name: "refresh", function: Refresh, min: 2, max: 2},
		{name: "token", function: Token, min: 2, max: 2},
		{name: "access_token", function: AccessToken, min: 1, max: 1},
		{name: "refresh_token", function: RefreshToken, min: 1, max: 1},
		{name: "id_token", function: IDToken, min: 1, max: 1},
		{name: "token_type", function: TokenType, min: 1, max: 1},
		{name: "scopes", function: Scopes, min: 1, max: 1},
		{name: "expires_at", function: ExpiresAt, min: 1, max: 1},
		{name: "expired", function: Expired, min: 1, max: 2},
		{name: "valid_for", function: ValidFor, min: 1, max: 1},
		{name: "auth_header", function: AuthHeader, min: 1, max: 1},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			tooFew := make([]runtime.Value, test.min-1)
			if _, err := test.function(context.Background(), tooFew...); err == nil {
				t.Fatal("expected too-few-arguments error")
			}

			tooMany := make([]runtime.Value, test.max+1)
			if _, err := test.function(context.Background(), tooMany...); err == nil {
				t.Fatal("expected too-many-arguments error")
			}
		})
	}
}

func TestFunctionsRejectWrongHostAndConfigTypes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	stringValue := runtime.NewString("wrong")

	if _, err := Provider(ctx, stringValue); err == nil {
		t.Fatal("provider accepted a string config")
	}
	if _, err := Client(ctx, stringValue, runtime.NewObject()); err == nil {
		t.Fatal("client accepted a non-provider host value")
	}
	if _, err := AccessToken(ctx, stringValue); err == nil {
		t.Fatal("access_token accepted a non-token host value")
	}
	if _, err := Discover(ctx, runtime.NewInt(1)); err == nil {
		t.Fatal("discover accepted a non-string issuer")
	}
}
