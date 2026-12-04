package lib

import (
	"github.com/MontFerret/contrib/modules/security/jwt/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers security::jwt namespace functions.
func RegisterLib(ns runtime.Namespace, cfg core.Config) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("inspect", inspectWithConfig(cfg)),
		sdk.Func("verify", verifyWithConfig(cfg)),
		sdk.Func("sign", signWithConfig(cfg)),
		sdk.Func("hmac_key", HMACKey),
		sdk.Func("public_key", PublicKey),
		sdk.Func("private_key", PrivateKey),
	)
}
