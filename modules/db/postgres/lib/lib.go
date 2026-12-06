package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the db::postgres namespace functions in the provided
// namespace.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("open", Open),
		sdk.Func("close", Close),
		sdk.Func("begin", Begin),
		sdk.Func("commit", Commit),
		sdk.Func("rollback", Rollback),
	)
}
