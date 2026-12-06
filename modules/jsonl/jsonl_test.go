package jsonl

import (
	"context"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestFQL(t *testing.T) {
	for _, tc := range []struct{ query, want, errorText string }{
		{`return jsonl::decode("1\nnull\n")`, `[1,null]`, ""},
		{`return jsonl::encode([1, none], {finalNewline: false})`, `"1\nnull"`, ""},
		{`let rows = jsonl::decode("1\n2") let active = (for row in rows filter row > 1 return row) return jsonl::encode(active)`, `"2\n"`, ""},
		{`return JSONL::DECODE("true")`, `[true]`, ""},
		{`return jsonl::decode("true\n{bad}")`, "", "line 2"},
		{`return jsonl::decode("1\n\n")`, "", "blank line"},
		{`return jsonl::encode([1], {maxBytes: 1})`, "", "limit exceeded"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			harness := sdktest.New(t, ferret.WithModules(New()))

			output, err := harness.Run(context.Background(), tc.query)
			var data []byte
			if err == nil {
				defer output.Close()

				result, collectErr := output.Collect(context.Background())
				err = collectErr
				if result != nil {
					data = result.Data
				}
			}

			if tc.errorText != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorText) {
					t.Fatalf("expected %q, got %v", tc.errorText, err)
				}
			} else if err != nil || string(data) != tc.want {
				t.Fatalf("got %s, %v; want %s", data, err, tc.want)
			}
		})
	}
}

func TestDuplicateRegistration(t *testing.T) {
	engine, err := ferret.New(ferret.WithModules(New(), New()))
	if engine != nil {
		defer engine.Close()
	}

	if err == nil || !strings.Contains(err.Error(), `module "jsonl": register`) {
		t.Fatalf("got %v", err)
	}
}
