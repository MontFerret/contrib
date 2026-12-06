package lib

import (
	"context"

	"github.com/MontFerret/contrib/modules/jsonl/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// Decode accepts UTF-8 String or Binary input and returns an eager array.
func Decode(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	if err := runtime.ValidateArgs(args, 1, 2); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, &core.Error{Op: "decode", Err: err}
	}

	opts, err := sdk.DecodeArgOr(ctx, args, 1, core.DefaultDecodeOptions(), sdk.DisallowUnknownFields())
	if err != nil {
		return nil, err
	}

	var input string
	switch value := args[0].(type) {
	case runtime.String:
		input = string(value)
	case runtime.Binary:
		// Check before copying binary input into a string.
		if len(value) > min(opts.MaxBytes, core.DefaultDecodeOptions().MaxBytes) {
			return nil, &core.Error{Op: "decode", Err: core.ErrLimit}
		}

		input = string(value)
	default:
		return nil, runtime.TypeErrorOf(args[0], runtime.TypeString, runtime.TypeBinary)
	}

	return core.Decode(ctx, input, opts)
}
