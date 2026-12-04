package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib atomically registers the security::oauth2 namespace functions.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("discover", Discover),
		sdk.Func("provider", Provider),
		sdk.Func("client", Client),
		sdk.Func("client_credentials", ClientCredentials),
		sdk.Func("refresh", Refresh),
		sdk.Func("token", Token),
		sdk.Func("access_token", AccessToken),
		sdk.Func("refresh_token", RefreshToken),
		sdk.Func("id_token", IDToken),
		sdk.Func("token_type", TokenType),
		sdk.Func("scopes", Scopes),
		sdk.Func("expires_at", ExpiresAt),
		sdk.Func("expired", Expired),
		sdk.Func("valid_for", ValidFor),
		sdk.Func("auth_header", AuthHeader),
	)
}
