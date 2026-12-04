package lib

import (
	"github.com/MontFerret/contrib/modules/document/pdf/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the document::pdf namespace functions in the provided
// namespace.
func RegisterLib(ns runtime.Namespace, options ...core.OpenOptions) error {
	openOptions := core.DefaultOpenOptions()
	if len(options) > 0 {
		openOptions = options[0]
	}

	return sdk.RegisterFunctions(ns, sdk.Func("open", openWithOptions(openOptions)))
}
