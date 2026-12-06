package lib

import (
	"context"

	"github.com/MontFerret/contrib/modules/jsonl/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// Encode converts a Ferret list of values to bounded JSON Lines text.
//
// @param records {Array<Any>} JSON values, including FQL subquery results.
// @param options {Object?} Encoding options.
// @return {String} Compact JSON Lines text.
func Encode(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	if err := runtime.ValidateArgs(args, 1, 2); err != nil {
		return nil, err
	}

	records, ok := args[0].(runtime.List)
	if !ok {
		return nil, runtime.TypeErrorOf(args[0], runtime.TypeList)
	}

	opts, err := sdk.DecodeArgOr(
		ctx,
		args,
		1,
		core.DefaultEncodeOptions(),
		sdk.DisallowUnknownFields(),
		sdk.DisallowNoneValues(),
	)
	if err != nil {
		return nil, err
	}

	result, err := core.Encode(ctx, records, opts)
	if err != nil {
		return nil, err
	}

	return runtime.NewString(result), nil
}
