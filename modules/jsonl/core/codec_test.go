package core

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	ferretjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestDecodeRecords(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"empty", "", ""},
		{"unicode and CRLF", "\"雪☃\"\r\ntrue\r\n", "\"雪☃\"\ntrue\n"},
		{"missing final newline", "1\nnull", "1\nnull\n"},
		{"nested", "{\"a\":[1,true,null]}\n", "{\"a\":[1,true,null]}\n"},
		{"numbers", "-9223372036854775808\n9223372036854775807\n1.25", "-9223372036854775808\n9223372036854775807\n1.25\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := Decode(context.Background(), tc.input, DefaultDecodeOptions())
			if err != nil {
				t.Fatal(err)
			}

			got, err := Encode(context.Background(), rows, DefaultEncodeOptions())
			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDecodeErrors(t *testing.T) {
	for _, input := range []string{"true\n\n", "true\n \t\r\n", "true\n{", "true\n1 2", "true\n\"\xff\"", "true\n\ufeff1", "true\n1e999"} {
		_, err := Decode(context.Background(), input, DefaultDecodeOptions())
		var lineErr *Error
		if !errors.As(err, &lineErr) || lineErr.Line != 2 {
			t.Fatalf("input %q: expected line 2 error, got %v", input, err)
		}
	}
}

func TestBlankLineOptions(t *testing.T) {
	opts := DefaultDecodeOptions()
	opts.SkipEmpty = true

	rows, err := Decode(context.Background(), "\n \t\r\nnull\n", opts)
	if err != nil {
		t.Fatal(err)
	}

	n, _ := rows.Length(context.Background())
	if n != 1 {
		t.Fatalf("got %d records", n)
	}

	_, err = Decode(context.Background(), "\n\ninvalid", opts)
	var lineErr *Error
	if !errors.As(err, &lineErr) || lineErr.Line != 3 {
		t.Fatalf("got %v", err)
	}
}

func TestLimitsAndCancellation(t *testing.T) {
	ctx := context.Background()
	opts := DefaultDecodeOptions()
	opts.MaxBytes = 1
	if _, err := Decode(ctx, "12", opts); !errors.Is(err, ErrLimit) {
		t.Fatalf("byte limit: %v", err)
	}

	opts = DefaultDecodeOptions()
	opts.MaxLineBytes = 1
	if _, err := Decode(ctx, "12", opts); !errors.Is(err, ErrLimit) {
		t.Fatalf("line limit: %v", err)
	}

	opts = DefaultDecodeOptions()
	opts.MaxRecords = 1
	if _, err := Decode(ctx, "1\n2", opts); !errors.Is(err, ErrLimit) {
		t.Fatalf("record limit: %v", err)
	}

	rows := runtime.NewArrayWith(runtime.NewInt(1))
	enc := DefaultEncodeOptions()
	enc.MaxBytes = 1
	if _, err := Encode(ctx, rows, enc); !errors.Is(err, ErrLimit) {
		t.Fatalf("output limit: %v", err)
	}

	enc.FinalNewline = false
	if got, err := Encode(ctx, rows, enc); err != nil || got != "1" {
		t.Fatalf("exact output limit: %q %v", got, err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Decode(canceled, "", opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("decode cancellation: %v", err)
	}

	if _, err := Encode(canceled, rows, enc); !errors.Is(err, context.Canceled) {
		t.Fatalf("encode cancellation: %v", err)
	}
}

func BenchmarkDecode(b *testing.B) {
	input := strings.Repeat("{\"id\":123,\"active\":true,\"name\":\"雪\"}\n", 100)
	b.ReportAllocs()
	b.SetBytes(int64(len(input)))
	for b.Loop() {
		if _, err := Decode(context.Background(), input, DefaultDecodeOptions()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncode(b *testing.B) {
	rows, err := Decode(context.Background(), strings.Repeat("[123,true,\"雪\"]\n", 100), DefaultDecodeOptions())
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if _, err := Encode(context.Background(), rows, DefaultEncodeOptions()); err != nil {
			b.Fatal(err)
		}
	}
}

func TestNumericSemanticsMatchCore(t *testing.T) {
	ctx := context.Background()
	for _, input := range []string{"9223372036854775807", "-9223372036854775808", "9223372036854775808", "-9223372036854775809", "1e3", "-0", "null"} {
		want, err := ferretjson.Default.Decode(ctx, strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}

		rows, err := Decode(ctx, input, DefaultDecodeOptions())
		if err != nil {
			t.Fatal(err)
		}

		got, err := rows.At(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %T %v, want %T %v", input, got, got, want, want)
		}
	}
}
