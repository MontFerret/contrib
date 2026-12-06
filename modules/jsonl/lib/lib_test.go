package lib

import (
	"context"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestBindings(t *testing.T) {
	ctx := context.Background()

	rows := runtime.NewArrayWith(runtime.None)
	for _, fn := range []runtime.Function{Decode, Encode} {
		if _, err := fn(ctx); err == nil {
			t.Fatal("missing argument accepted")
		}

		if _, err := fn(ctx, rows, runtime.NewObject(), rows); err == nil {
			t.Fatal("extra argument accepted")
		}

		if _, err := fn(ctx, runtime.NewInt(1)); err == nil {
			t.Fatal("wrong input type accepted")
		}
	}

	for _, input := range []runtime.Value{runtime.NewString("null"), runtime.NewBinary([]byte("null"))} {
		if _, err := Decode(ctx, input); err != nil {
			t.Fatal(err)
		}
	}

	for _, option := range []runtime.Value{
		runtime.None,
		runtime.NewString("bad"),
		runtime.NewObjectWith(map[string]runtime.Value{"unknown": runtime.True}),
		runtime.NewObjectWith(map[string]runtime.Value{"maxBytes": runtime.NewInt(0)}),
		runtime.NewObjectWith(map[string]runtime.Value{"maxBytes": runtime.NewFloat(1.5)}),
		runtime.NewObjectWith(map[string]runtime.Value{"maxBytes": runtime.NewString("5")}),
	} {
		if _, err := Decode(ctx, runtime.NewString("1"), option); err == nil {
			t.Fatalf("decode accepted %v", option)
		}

		if _, err := Encode(ctx, rows, option); err == nil {
			t.Fatalf("encode accepted %v", option)
		}
	}

	for _, tc := range []struct {
		name string
		fn   runtime.Function
		args []runtime.Value
	}{
		{
			name: "decode option field",
			fn:   Decode,
			args: []runtime.Value{
				runtime.NewString("1"),
				runtime.NewObjectWith(map[string]runtime.Value{"skipEmpty": runtime.None}),
			},
		},
		{
			name: "encode option field",
			fn:   Encode,
			args: []runtime.Value{
				rows,
				runtime.NewObjectWith(map[string]runtime.Value{"finalNewline": runtime.None}),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.fn(ctx, tc.args...); err == nil {
				t.Fatal("explicit none option was accepted")
			}
		})
	}

	opts := runtime.NewObjectWith(map[string]runtime.Value{"finalNewline": runtime.False})

	got, err := Encode(ctx, rows, opts)
	if err != nil || got != runtime.NewString("null") {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestOptionDefaultsAndNoneRecords(t *testing.T) {
	ctx := context.Background()

	decoded, err := Decode(ctx, runtime.NewString("1"))
	if err != nil {
		t.Fatal(err)
	}

	rows, ok := decoded.(runtime.List)
	if !ok {
		t.Fatalf("decode returned %T, want a list", decoded)
	}

	length, err := rows.Length(ctx)
	if err != nil || length != 1 {
		t.Fatalf("decoded list length = %d, %v", length, err)
	}

	records := runtime.NewArrayWith(runtime.NewInt(1))
	encoded, err := Encode(ctx, records)
	if err != nil || encoded != runtime.NewString("1\n") {
		t.Fatalf("default encode = %v, %v", encoded, err)
	}

	decodeOptions := runtime.NewObjectWith(map[string]runtime.Value{"skipEmpty": runtime.False})
	if _, err := Decode(ctx, runtime.NewString("1"), decodeOptions); err != nil {
		t.Fatalf("explicit false decode option: %v", err)
	}

	encodeOptions := runtime.NewObjectWith(map[string]runtime.Value{"finalNewline": runtime.False})
	encoded, err = Encode(ctx, records, encodeOptions)
	if err != nil || encoded != runtime.NewString("1") {
		t.Fatalf("explicit false encode option = %v, %v", encoded, err)
	}

	encoded, err = Encode(ctx, runtime.NewArrayWith(runtime.None))
	if err != nil || encoded != runtime.NewString("null\n") {
		t.Fatalf("none record encode = %v, %v", encoded, err)
	}
}

func TestRegistration(t *testing.T) {
	library := runtime.NewLibrary()
	if err := RegisterLib(library.Namespace("jsonl")); err != nil {
		t.Fatal(err)
	}

	funcs, err := library.Build()
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(funcs.List(), []string{"jsonl::decode", "jsonl::encode"}) {
		t.Fatalf("unexpected exports: %v", funcs.List())
	}
}
