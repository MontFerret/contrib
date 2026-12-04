package jwt

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

// TestFunctionNamesResolveCaseInsensitively pins the canonical lowercase
// spelling while keeping uppercase and mixed-case calls working.
func TestFunctionNamesResolveCaseInsensitively(t *testing.T) {
	harness := sdktest.New(t, ferret.WithModules(New()))

	for _, query := range []string{
		`let key = security::jwt::hmac_key("0123456789abcdef0123456789abcdef") return security::jwt::inspect(security::jwt::sign({ sub: "u" }, key, { algorithm: "HS256" })).claims.sub`,
		`LET KEY = SECURITY::JWT::HMAC_KEY("0123456789abcdef0123456789abcdef") RETURN SECURITY::JWT::INSPECT(SECURITY::JWT::SIGN({ sub: "u" }, KEY, { algorithm: "HS256" })).claims.sub`,
		`Let Key = Security::Jwt::Hmac_Key("0123456789abcdef0123456789abcdef") Return Security::Jwt::Inspect(Security::Jwt::Sign({ sub: "u" }, Key, { algorithm: "HS256" })).claims.sub`,
	} {
		content, err := collectResult(harness.Run(context.Background(), query))
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		if got := string(content.Data); got != `"u"` {
			t.Fatalf("%s: got %s, want %s", query, got, `"u"`)
		}
	}
}
