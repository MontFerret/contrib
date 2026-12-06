package core

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestExactLimits(t *testing.T) {
	ctx := context.Background()
	opts := DefaultDecodeOptions()
	opts.MaxBytes, opts.MaxLineBytes, opts.MaxRecords = 3, 1, 1
	if _, err := Decode(ctx, "1\r\n", opts); err != nil {
		t.Fatal(err)
	}

	if _, err := Decode(ctx, "1\r", opts); !errors.Is(err, ErrLimit) {
		t.Fatalf("bare trailing CR must count toward line bytes: %v", err)
	}

	enc := DefaultEncodeOptions()
	enc.MaxBytes, enc.MaxLineBytes, enc.MaxRecords = 4, 1, 2

	rows := runtime.NewArrayWith(runtime.NewInt(1), runtime.NewInt(2))
	if got, err := Encode(ctx, rows, enc); err != nil || got != "1\n2\n" {
		t.Fatalf("%q %v", got, err)
	}

	enc.MaxBytes = 3
	if got, err := Encode(ctx, rows, enc); got != "" || !errors.Is(err, ErrLimit) {
		t.Fatalf("partial output or missing limit: %q %v", got, err)
	}

	enc.MaxBytes = 4
	enc.MaxRecords = 1
	if _, err := Encode(ctx, rows, enc); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}

	enc.MaxRecords = 2
	if _, err := Encode(ctx, runtime.NewArrayWith(runtime.NewInt(12)), enc); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}

func TestInvalidLimits(t *testing.T) {
	ctx := context.Background()
	for _, bad := range []int{-1, 0, maxBytes + 1} {
		for field := 0; field < 3; field++ {
			dec := DefaultDecodeOptions()
			enc := DefaultEncodeOptions()
			switch field {
			case 0:
				dec.MaxBytes, enc.MaxBytes = bad, bad
			case 1:
				dec.MaxLineBytes, enc.MaxLineBytes = bad, bad
			case 2:
				dec.MaxRecords, enc.MaxRecords = bad, bad
			}

			if _, err := Decode(ctx, "", dec); err == nil {
				t.Fatalf("decode accepted invalid limit %d", bad)
			}

			if _, err := Encode(ctx, runtime.NewArray(0), enc); err == nil {
				t.Fatalf("encode accepted invalid limit %d", bad)
			}
		}
	}
}

func TestLongLinesAndWhitespace(t *testing.T) {
	ctx := context.Background()
	text := `"` + strings.Repeat("a", 70<<10) + `"`
	if _, err := Decode(ctx, text, DefaultDecodeOptions()); err != nil {
		t.Fatalf("scanner-sized line: %v", err)
	}

	for _, input := range []string{"\n", " \t", "\ufeff1", "\u00a0", "1\r2", "1\n[\n2\n]"} {
		if rows, err := Decode(ctx, input, DefaultDecodeOptions()); err == nil || rows != nil {
			t.Fatalf("accepted %q: %v", input, err)
		}
	}

	opts := DefaultDecodeOptions()
	opts.SkipEmpty = true
	if _, err := Decode(ctx, "\u00a0", opts); err == nil {
		t.Fatal("non-JSON whitespace was skipped")
	}

	opts.MaxBytes = 1
	if _, err := Decode(ctx, "\n\n", opts); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}

func TestCustomEncodingAndCancellation(t *testing.T) {
	ctx := context.Background()
	opts := DefaultEncodeOptions()
	value := &marshaler{Value: runtime.None, data: []byte("{\n\"x\": 1\n}")}
	if got, err := Encode(ctx, runtime.NewArrayWith(value), opts); err != nil || got != "{\"x\":1}\n" {
		t.Fatalf("compact: %q %v", got, err)
	}

	for _, data := range [][]byte{[]byte("1 2"), []byte("{bad}"), {'"', 0xff, '"'}} {
		value.data = data
		if got, err := Encode(ctx, runtime.NewArrayWith(value), opts); err == nil || got != "" {
			t.Fatalf("invalid output accepted: %q %v", got, err)
		}
	}

	for _, n := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		if _, err := Encode(ctx, runtime.NewArrayWith(runtime.NewFloat(n)), opts); err == nil {
			t.Fatal("non-finite JSON accepted")
		}
	}

	canceled, cancel := context.WithCancel(ctx)
	value.data, value.cancel = []byte("1"), cancel
	if got, err := Encode(canceled, runtime.NewArrayWith(value), opts); got != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-encode cancellation: %q %v", got, err)
	}

	deadline, stop := context.WithDeadline(ctx, time.Unix(0, 0))
	defer stop()
	if _, err := Decode(deadline, "1", DefaultDecodeOptions()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}

	if _, err := Encode(deadline, runtime.NewArray(0), opts); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
