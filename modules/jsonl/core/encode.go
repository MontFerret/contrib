package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	ferretjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Encode emits compact Core JSON values separated by LF from a Ferret list.
// It does not materialize a second input list; partial output is discarded on failure.
func Encode(ctx context.Context, records runtime.List, opts EncodeOptions) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", &Error{Op: "encode", Err: err}
	}

	if err := validateLimits(opts.MaxBytes, opts.MaxLineBytes, opts.MaxRecords); err != nil {
		return "", &Error{Op: "encode", Err: err}
	}

	if records == nil {
		return "", &Error{Op: "encode", Err: fmt.Errorf("expected a list")}
	}

	count, err := records.Length(ctx)
	if err != nil {
		return "", &Error{Op: "encode", Err: err}
	}

	if count < 0 || count > runtime.Int(opts.MaxRecords) {
		return "", &Error{Op: "encode", Err: fmt.Errorf("maxRecords: %w", ErrLimit)}
	}

	var output strings.Builder
	writer := boundedWriter{ctx: ctx}
	var compact bytes.Buffer
	for i := runtime.Int(0); i < count; i++ {
		if err := ctx.Err(); err != nil {
			return "", &Error{Op: "encode", Line: int(i) + 1, Err: err}
		}

		value, err := records.At(ctx, i)
		if err != nil {
			return "", &Error{Op: "encode", Line: int(i) + 1, Err: err}
		}

		separator := 0
		if i < count-1 || opts.FinalNewline {
			separator = 1
		}

		writer.buffer.Reset()
		writer.limit = min(opts.MaxLineBytes, opts.MaxBytes-output.Len()-separator)
		if err := ferretjson.Default.Encode(ctx, &writer, value); err != nil {
			return "", &Error{Op: "encode", Line: int(i) + 1, Err: err}
		}

		// Custom runtime marshalers may emit whitespace or invalid JSON. Compact
		// validates framing without changing Core's value mapping.
		compact.Reset()
		if err := json.Compact(&compact, writer.buffer.Bytes()); err != nil {
			return "", &Error{Op: "encode", Line: int(i) + 1, Err: err}
		}

		if !utf8.Valid(compact.Bytes()) {
			return "", &Error{Op: "encode", Line: int(i) + 1, Err: fmt.Errorf("invalid UTF-8")}
		}

		output.Write(compact.Bytes())
		if separator != 0 {
			output.WriteByte('\n')
		}
	}

	if err := ctx.Err(); err != nil {
		return "", &Error{Op: "encode", Err: err}
	}

	return output.String(), nil
}
