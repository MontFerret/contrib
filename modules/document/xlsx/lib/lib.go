package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// RegisterLib registers the document::xlsx namespace functions in the provided
// namespace.
func RegisterLib(ns runtime.Namespace) error {
	return sdk.RegisterFunctions(
		ns,
		sdk.Func("create", Create),
		sdk.Func("open", Open),
		sdk.Func("sheets", Sheets),
		sdk.Func("save", Save),
		sdk.Func("close", Close),
		sdk.Func("sheet", Sheet),
		sdk.Func("add_sheet", AddSheet),
		sdk.Func("delete_sheet", DeleteSheet),
		sdk.Func("get", Get),
		sdk.Func("range", Range),
		sdk.Func("append", Append),
		sdk.Func("save_as", SaveAs),
		sdk.Func("set", Set),
		sdk.Func("write_range", WriteRange),
	)
}
