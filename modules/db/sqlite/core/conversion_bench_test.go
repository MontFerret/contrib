package core

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func BenchmarkValueConversions(b *testing.B) {
	b.Run("result", func(b *testing.B) {
		values := []any{int64(42), "Ada", float64(3.5), nil, []byte("data")}
		b.ReportAllocs()

		for b.Loop() {
			for _, value := range values {
				if _, err := sqlValueToRuntime(value); err != nil {
					b.Fatal(err)
				}
			}
		}
	})

	b.Run("parameter", func(b *testing.B) {
		values := []runtime.Value{runtime.Int(42), runtime.String("Ada"), runtime.Float(3.5), runtime.None, runtime.Binary("data")}
		b.ReportAllocs()

		for b.Loop() {
			for _, value := range values {
				if _, err := runtimeValueToSQLParam(value); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}
