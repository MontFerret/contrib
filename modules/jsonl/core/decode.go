package core

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	ferretjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Decode parses one Core JSON value per physical line, without returning partial
// results. Input must be UTF-8; a terminating LF does not create an empty record.
func Decode(ctx context.Context, input string, opts DecodeOptions) (*runtime.Array, error) {
	if err := ctx.Err(); err != nil {
		return nil, &Error{Op: "decode", Err: err}
	}

	if err := validateLimits(opts.MaxBytes, opts.MaxLineBytes, opts.MaxRecords); err != nil {
		return nil, &Error{Op: "decode", Err: err}
	}

	if len(input) > opts.MaxBytes {
		return nil, &Error{Op: "decode", Err: fmt.Errorf("maxBytes: %w", ErrLimit)}
	}

	result := runtime.NewArray(0)
	records := 0
	for line := 1; len(input) > 0; line++ {
		if err := ctx.Err(); err != nil {
			return nil, &Error{Op: "decode", Line: line, Err: err}
		}

		text, rest, terminated := strings.Cut(input, "\n")
		input = rest
		if terminated {
			text = strings.TrimSuffix(text, "\r")
		}

		if len(text) > opts.MaxLineBytes {
			return nil, &Error{Op: "decode", Line: line, Err: fmt.Errorf("maxLineBytes: %w", ErrLimit)}
		}

		if !utf8.ValidString(text) {
			return nil, &Error{Op: "decode", Line: line, Err: fmt.Errorf("invalid UTF-8")}
		}

		if strings.Trim(text, " \t\r") == "" {
			if opts.SkipEmpty {
				continue
			}

			return nil, &Error{Op: "decode", Line: line, Err: fmt.Errorf("blank line")}
		}

		if records >= opts.MaxRecords {
			return nil, &Error{Op: "decode", Line: line, Err: fmt.Errorf("maxRecords: %w", ErrLimit)}
		}

		value, err := ferretjson.Default.Decode(ctx, strings.NewReader(text))
		if err != nil {
			return nil, &Error{Op: "decode", Line: line, Err: err}
		}

		if err := result.Append(ctx, value); err != nil {
			return nil, &Error{Op: "decode", Line: line, Err: err}
		}

		records++
	}

	if err := ctx.Err(); err != nil {
		return nil, &Error{Op: "decode", Err: err}
	}

	return result, nil
}
