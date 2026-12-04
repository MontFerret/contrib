package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the web::robots namespace functions.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("parse", Parse),
		sdk.Func("allows", Allows),
		sdk.Func("match", Match),
		sdk.Func("sitemaps", Sitemaps),
	)
}
