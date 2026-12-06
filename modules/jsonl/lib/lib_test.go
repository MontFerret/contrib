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

	opts := runtime.NewObjectWith(map[string]runtime.Value{"finalNewline": runtime.False})

	got, err := Encode(ctx, rows, opts)
	if err != nil || got != runtime.NewString("null") {
		t.Fatalf("got %v, %v", got, err)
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
