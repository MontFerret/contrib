package core

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func BenchmarkPrivateMemoryParallelQueries(b *testing.B) {
	ctx := context.Background()
	db, err := Open(ctx, OpenOptions{Memory: boolPtr(true)})
	if err != nil {
		b.Fatalf("open private-memory database: %v", err)
	}

	defer db.Close()

	query := runtime.Query{
		Kind:       runtime.NewString("sql"),
		Expression: runtime.NewString(`SELECT 1`),
	}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := db.Query(ctx, query); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
