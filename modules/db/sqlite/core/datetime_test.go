package core

import (
	"context"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestDateTimeConversions(t *testing.T) {
	want := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.FixedZone("offset", 19800))

	t.Run("result", func(t *testing.T) {
		got, err := sqlValueToRuntime(want)
		if err != nil {
			t.Fatal(err)
		}

		assertDateTime(t, got, want)
	})

	t.Run("parameter", func(t *testing.T) {
		got, err := runtimeValueToSQLParam(runtime.NewDateTime(want))
		if err != nil {
			t.Fatal(err)
		}

		if got != want {
			t.Fatalf("expected original time.Time %v, got %T %v", want, got, got)
		}
	})
}

func TestDateTimeDriverRead(t *testing.T) {
	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, "CREATE TABLE dates (d DATE, dt DATETIME, ts TIMESTAMP, txt TEXT, absent DATETIME)")
	queryExecForTest(t, ctx, db, "INSERT INTO dates VALUES ('2026-01-02', '2026-01-02 03:04:05', '2026-01-02 03:04:05', '2026-01-02', NULL)")
	rows := queryRowsForTest(t, ctx, db, "SELECT * FROM dates")
	assertArrayLen(t, ctx, rows, 1)
	row := mustObjectAt(t, ctx, rows, 0)
	assertDateTime(t, objectField(t, ctx, row, "d"), time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))

	for _, column := range []string{"dt", "ts"} {
		assertDateTime(t, objectField(t, ctx, row, column), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	}

	if got := objectField(t, ctx, row, "txt"); got != runtime.NewString("2026-01-02") {
		t.Fatalf("TEXT must remain a string, got %T %v", got, got)
	}

	if got := objectField(t, ctx, row, "absent"); got != runtime.None {
		t.Fatalf("NULL must remain NONE, got %v", got)
	}
}

func TestDateTimeDriverRoundTrip(t *testing.T) {
	for _, zone := range []*time.Location{time.UTC, time.FixedZone("", 19800), time.FixedZone("", -25200)} {
		t.Run(time.Date(2026, 1, 2, 0, 0, 0, 0, zone).Format("Z07:00"), func(t *testing.T) {
			ctx := context.Background()
			db, err := Open(ctx, OpenOptions{URI: stringPtr("file:dates?mode=memory&_time_format=sqlite")})
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() {
				if err := db.Close(); err != nil {
					t.Error(err)
				}
			})

			want := time.Date(2026, 1, 2, 3, 4, 5, 123456789, zone)
			date := runtime.NewDateTime(want)
			queryExecForTest(t, ctx, db, "CREATE TABLE dates (d DATE, dt DATETIME, ts TIMESTAMP)")
			queryExecForTest(t, ctx, db, "INSERT INTO dates VALUES (?, ?, ?)", date, date, date)
			rows := queryRowsForTest(t, ctx, db, "SELECT * FROM dates WHERE ts = ?", date)
			assertArrayLen(t, ctx, rows, 1)
			row := mustObjectAt(t, ctx, rows, 0)

			for _, column := range []string{"d", "dt", "ts"} {
				assertDateTime(t, objectField(t, ctx, row, column), want)
			}
		})
	}
}

func TestDefaultDateTimeDriverRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, "CREATE TABLE dates (d DATETIME)")

	want := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	date := runtime.NewDateTime(want)
	queryExecForTest(t, ctx, db, "INSERT INTO dates VALUES (?)", date)
	rows := queryRowsForTest(t, ctx, db, "SELECT d FROM dates WHERE d = ?", date)
	assertArrayLen(t, ctx, rows, 1)

	row := mustObjectAt(t, ctx, rows, 0)
	assertDateTime(t, objectField(t, ctx, row, "d"), want)
}

func TestDefaultDateTimeDriverStringFallback(t *testing.T) {
	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, "CREATE TABLE dates (d DATETIME)")

	want := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.FixedZone("Custom Zone", 19800))
	queryExecForTest(t, ctx, db, "INSERT INTO dates VALUES (?)", runtime.NewDateTime(want))
	rows := queryRowsForTest(t, ctx, db, "SELECT d FROM dates")
	assertArrayLen(t, ctx, rows, 1)

	row := mustObjectAt(t, ctx, rows, 0)
	if got := objectField(t, ctx, row, "d"); got != runtime.NewString(want.String()) {
		t.Fatalf("expected unparsed default time string %q, got %T %v", want.String(), got, got)
	}
}

func TestDefaultDateTimeDriverStoresTimeNowString(t *testing.T) {
	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, "CREATE TABLE dates (d DATETIME, raw TEXT)")

	now := time.Now()
	queryExecForTest(t, ctx, db, "INSERT INTO dates VALUES (?, ?)", runtime.NewDateTime(now), runtime.NewDateTime(now))
	rows := queryRowsForTest(t, ctx, db, "SELECT d, raw FROM dates")
	assertArrayLen(t, ctx, rows, 1)

	row := mustObjectAt(t, ctx, rows, 0)
	assertDateTime(t, objectField(t, ctx, row, "d"), now)
	if got := objectField(t, ctx, row, "raw"); got != runtime.NewString(now.String()) {
		t.Fatalf("expected stored time.Time.String() %q, got %T %v", now.String(), got, got)
	}
}

func TestDefaultDateTimeDriverMonotonicSuffixEquality(t *testing.T) {
	ctx := context.Background()
	db := openMemoryDB(t, ctx)
	queryExecForTest(t, ctx, db, "CREATE TABLE dates (d DATETIME, raw TEXT)")

	// This fixed UTC value isolates monotonic-suffix parsing from the machine's local timezone.
	const stored = "2026-01-02 03:04:05.123456789 +0000 UTC m=+123.456789012"
	queryExecForTest(t, ctx, db, "INSERT INTO dates VALUES (?, ?)", runtime.String(stored), runtime.String(stored))
	rows := queryRowsForTest(t, ctx, db, "SELECT d, raw FROM dates")
	assertArrayLen(t, ctx, rows, 1)

	row := mustObjectAt(t, ctx, rows, 0)
	decoded := objectField(t, ctx, row, "d")
	assertDateTime(t, decoded, time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC))
	if got := objectField(t, ctx, row, "raw"); got != runtime.NewString(stored) {
		t.Fatalf("expected original stored text %q, got %T %v", stored, got, got)
	}

	matches := queryRowsForTest(t, ctx, db, "SELECT d FROM dates WHERE d = ?", decoded)
	assertArrayLen(t, ctx, matches, 0)
}

func assertDateTime(t *testing.T, value runtime.Value, want time.Time) {
	t.Helper()

	date, ok := value.(runtime.DateTime)
	if !ok {
		t.Fatalf("expected DateTime, got %T %v", value, value)
	}

	got, ok := date.Unwrap().(time.Time)
	if !ok {
		t.Fatalf("expected time.Time, got %T", date.Unwrap())
	}

	_, gotOffset := got.Zone()
	_, wantOffset := want.Zone()
	if !got.Equal(want) || gotOffset != wantOffset {
		t.Fatalf("expected %s (offset %d), got %s (offset %d)", want.Format(time.RFC3339Nano), wantOffset, got.Format(time.RFC3339Nano), gotOffset)
	}
}
