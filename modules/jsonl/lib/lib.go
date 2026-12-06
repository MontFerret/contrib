// Package lib adapts JSONL operations to Ferret functions.
package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib atomically registers the canonical decode and encode functions.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(ns, sdk.Func("decode", Decode), sdk.Func("encode", Encode))
}
