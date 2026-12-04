package lib

import (
	"github.com/MontFerret/contrib/modules/db/sqlite/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the db::sqlite namespace functions in the provided
// namespace.
func RegisterLib(ns runtime.Namespace, policies ...core.OpenPolicy) error {
	policy := core.DefaultOpenPolicy()

	if len(policies) > 0 {
		policy = policies[0]
	}

	return sdk.RegisterFunctions(
		ns,
		sdk.Func("open", openWithPolicy(policy)),
		sdk.Func("close", Close),
		sdk.Func("begin", Begin),
		sdk.Func("commit", Commit),
		sdk.Func("rollback", Rollback),
	)
}
