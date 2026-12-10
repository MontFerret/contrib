package sqlite

import "testing"

func TestDateTimeDefaultFQLRoundTrip(t *testing.T) {
	content, err := runFQL(t, New(WithMemoryOnly()), `
		let db = db::sqlite::open({ memory: true })
		let create = query one "CREATE TABLE dates (d DATETIME)" in db using sql_exec
		let date = datetime::parse("2026-01-02T03:04:05.123456789Z")
		let insert = query one "INSERT INTO dates VALUES (?)" in db using sql_exec with { params: [date] }
		let row = query one "SELECT d FROM dates WHERE d = ?" in db using sql with { params: [date] }
		return row.d == date && datetime::hour(row.d) == 3
	`)
	if err != nil {
		t.Fatal(err)
	}

	if got := string(content.Data); got != "true" {
		t.Fatalf("expected default date round trip to compare equal, got %s", got)
	}
}

func TestDateTimeFQLRoundTrip(t *testing.T) {
	content, err := runFQL(t, New(WithMemoryOnly()), `
		let db = db::sqlite::open({ uri: "file:dates?mode=memory&_time_format=sqlite" })
		let create = query one "CREATE TABLE dates (d DATETIME)" in db using sql_exec
		let date = datetime::parse("2026-01-02T03:04:05.123456789+05:30")
		let insert = query one "INSERT INTO dates VALUES (?)" in db using sql_exec with { params: [date] }
		let row = query one "SELECT d FROM dates WHERE d = ?" in db using sql with { params: [date] }
		return row.d == date && datetime::hour(row.d) == 3
	`)
	if err != nil {
		t.Fatal(err)
	}

	if got := string(content.Data); got != "true" {
		t.Fatalf("expected date equality after SQL round trip, got %s", got)
	}
}
