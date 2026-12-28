package core

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestDecodeJSONBody(t *testing.T) {
	t.Parallel()

	value, err := decodeJSONBody([]byte(`{"id":1,"ratio":1.5,"items":[2,"two"]}`))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}

	if got := field(t, value, "id"); got != runtime.NewInt(1) {
		t.Fatalf("expected integer id, got %s", got.String())
	}
	if got := field(t, value, "ratio"); got != runtime.NewFloat(1.5) {
		t.Fatalf("expected float ratio, got %s", got.String())
	}

	items := field(t, value, "items")
	list, ok := items.(runtime.List)
	if !ok {
		t.Fatalf("expected items list, got %T", items)
	}
	length, err := list.Length(t.Context())
	if err != nil {
		t.Fatalf("unexpected length error: %v", err)
	}
	if length != 2 {
		t.Fatalf("expected 2 items, got %d", length)
	}
}

func TestDecodeJSONBodyEmpty(t *testing.T) {
	t.Parallel()

	value, err := decodeJSONBody([]byte(" \n\t "))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	if value != runtime.None {
		t.Fatalf("expected NONE, got %s", value.String())
	}
}

func TestDecodeJSONBodyTrailingData(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		"404 page not found\n",
		`{"id":1} <!-- debug -->`,
		"true\nfalse",
		"{}{}",
		"[]]",
		"null}",
		"1\u00a0",
	} {
		if _, err := decodeJSONBody([]byte(body)); err == nil {
			t.Errorf("expected a decode error for %q", body)
		}
	}
}

func TestDecodeJSONBodyTrailingWhitespace(t *testing.T) {
	t.Parallel()

	value, err := decodeJSONBody([]byte(" 9007199254740993 \t\r\n"))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}

	if value != runtime.NewInt(9007199254740993) {
		t.Fatalf("expected the exact integer, got %v", value)
	}
}

func BenchmarkDecodeJSONBody(b *testing.B) {
	body := []byte("{\"id\":1,\"ratio\":1.5,\"items\":[2,\"two\"]}\r\n")
	b.ReportAllocs()

	for b.Loop() {
		if _, err := decodeJSONBody(body); err != nil {
			b.Fatal(err)
		}
	}
}
