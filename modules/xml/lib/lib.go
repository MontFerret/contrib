package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the XML namespace functions in the provided namespace.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("root", Root),
		sdk.Func("text", Text),
		sdk.Func("children", Children),
		sdk.Func("attr", Attr),
		sdk.Func("decode", Decode),
		sdk.Func("decode_stream", DecodeStream),
		sdk.Func("encode", Encode),
	)
}
