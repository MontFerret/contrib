package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the csv::decode, csv::decode_rows,
// csv::decode_stream, csv::decode_rows_stream, and csv::encode functions in
// the provided namespace.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("decode", Decode),
		sdk.Func("decode_rows", DecodeRows),
		sdk.Func("decode_stream", DecodeStream),
		sdk.Func("decode_rows_stream", DecodeRowsStream),
		sdk.Func("encode", Encode),
	)
}
