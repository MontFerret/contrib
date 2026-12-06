package jsonl

import (
	"github.com/MontFerret/contrib/modules/jsonl/lib"
	"github.com/MontFerret/ferret/v2/pkg/module"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// New returns a module registering jsonl::decode and jsonl::encode.
func New() module.Module {
	return sdk.NewModule("jsonl", func(bootstrap module.Bootstrap) error {
		return lib.RegisterLib(bootstrap.Host().Library().Namespace("jsonl"))
	})
}
