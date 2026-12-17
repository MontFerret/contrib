# db::sqlite Module

`github.com/MontFerret/contrib/modules/db/sqlite` registers SQLite lifecycle helpers under the `db::sqlite` namespace for Ferret hosts.

The namespace exposes only lifecycle functions:

- `db::sqlite::open`
- `db::sqlite::close`
- `db::sqlite::begin`
- `db::sqlite::commit`
- `db::sqlite::rollback`

Database and transaction handles are opaque host values that support:

- `Queryable`
- runtime cleanup through `Close`

## Install

```sh
go get github.com/MontFerret/contrib/modules/db/sqlite
```

## Register The Module

```go
package main

import (
	"github.com/MontFerret/ferret/v2"

	sqlitemodule "github.com/MontFerret/contrib/modules/db/sqlite"
)

func main() {
	engine, err := ferret.New(
		ferret.WithModules(sqlitemodule.New()),
	)
	if err != nil {
		panic(err)
	}

	_ = engine
}
```

Sandboxed hosts can disable file-backed databases while keeping private and shared in-memory databases:

```go
engine, err := ferret.New(
	ferret.WithModules(sqlitemodule.New(sqlitemodule.WithMemoryOnly())),
)
if err != nil {
	panic(err)
}
```

## Function Reference

| Function | Signature | Returns | Notes |
| --- | --- | --- | --- |
| `db::sqlite::open` | `open(options)` | SQLite DB handle | Opens a private memory DB, file DB, or caller-supplied SQLite URI. |
| `db::sqlite::close` | `close(db)` | `Boolean` | Closes a DB handle. Repeated close is idempotent. |
| `db::sqlite::begin` | `begin(db)` | SQLite transaction handle | Starts an explicit transaction. |
| `db::sqlite::commit` | `commit(tx)` | `Boolean` | Commits a transaction and finishes the handle. |
| `db::sqlite::rollback` | `rollback(tx)` | `Boolean` | Rolls back a transaction and finishes the handle. |

## Opening Databases

Exactly one of `memory`, `path`, or `uri` must be provided.

```fql
let db = db::sqlite::open({ memory: true })
```

```fql
let db = db::sqlite::open({ path: "./data.db" })
```

```fql
let db = db::sqlite::open({
  uri: "file:example?mode=memory&cache=shared"
})
```

`memory: true` uses SQLite's private `:memory:` database behavior, so separate opens are isolated. Use `uri` for shared in-memory databases; at least one connection must remain open while other connections use the shared database.

When the module is registered with `WithMemoryOnly()`, `OPEN` accepts `memory: true` and `uri` values with `mode=memory`, and rejects file paths or file-backed URIs.

`create` defaults to `true`, and `readOnly` defaults to `false`. `readOnly: true` and `create: true` together are rejected.

## Querying

Use `QUERY` when SQL returns rows.

```fql
let rows = query `
  SELECT id, name
  FROM users
` in db using sql
```

Parameterized queries use SQLite `?` placeholders:

```fql
let rows = query `
  SELECT id, name
  FROM users
  WHERE id = ?
` in db using sql with {
  params: [1]
}
```

`QUERY ONE`, `QUERY EXISTS`, and `QUERY COUNT` are supported. `QUERY COUNT` counts rows produced by the caller's SQL; it does not rewrite the query.

## Executing Commands

Use `QUERY ONE ... USING sql_exec` when SQL should execute as a command and return execution metadata. The `sql_exec` dialect always uses SQLite's exec path and does not scan rows, even if the SQL includes `RETURNING`.

```fql
let result = query one `
  INSERT INTO users(name)
  VALUES (?)
` in db using sql_exec with {
  params: ["Ada"]
}

return result
```

Result shape:

```json
{
  "rowsAffected": 1,
  "lastInsertId": 1
}
```

For non-insert statements, `lastInsertId` is `NONE`.

The base `QUERY` form returns the same metadata object in a single-item array. `QUERY COUNT ... USING sql_exec` returns `1` after a successful execution, and `QUERY EXISTS ... USING sql_exec` returns `true`.

## Example

```fql
use db::sqlite as sqlite

let db = sqlite::open({ memory: true })

let create = query one `
  CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL
  )
` in db using sql_exec

let insert = query one `
  INSERT INTO users(name)
  VALUES (?)
` in db using sql_exec with {
  params: ["Ada"]
}

return query `
  SELECT id, name
  FROM users
` in db using sql
```

## Transactions

```fql
let db = db::sqlite::open({ memory: true })
let tx = db::sqlite::begin(db)

let insert = query one `
  INSERT INTO users(name)
  VALUES (?)
` in tx using sql_exec with {
  params: ["Ada"]
}

db::sqlite::commit(tx)
```

Active transactions roll back during cleanup if they are not committed or rolled back explicitly. Using a finished transaction returns a runtime error.

For `memory: true`, one database handle owns one dedicated SQLite connection for its lifetime. Separate opens remain isolated. While a transaction is active, use `tx` for operations that belong to it: queries through `db` and another `begin(db)` return an error immediately. If SQL `BEGIN` or `SAVEPOINT` has already opened a transaction through the parent handle, `begin(db)` is rejected without changing that transaction or its pending writes. Commit, rollback, or close the transaction before using the parent handle again. The parent is usable after transaction completion only while its dedicated connection remains valid; connection loss is reported as an error and never opens a replacement empty database. If completion or cleanup leaves the transaction state uncertain, the handle fails closed rather than risk reusing it.

The pinned SQLite driver exposes no public transaction-state inspection API. If the private-memory state probe cannot confirm an idle connection, `begin(db)` returns a state-unknown error rather than claiming a transaction is active, and it does not roll back a caller-owned transaction. If a probe transaction starts but its rollback fails, the handle becomes unusable.

## Behavior Notes

- SQL is never rewritten and `LIMIT` is never appended automatically.
- A private in-memory database exists only while its dedicated SQLite connection remains alive. The handle does not replace a lost connection with a new, empty database.
- SQL `NULL` maps to Ferret `NONE`.
- Driver `time.Time` results from `DATE`, `DATETIME`, and `TIMESTAMP` columns map to Ferret `DateTime`. `DateTime` query parameters are passed to the driver as `time.Time`, without changing their time zone or fractional seconds.
- By default, the SQLite driver stores `time.Time` values using Go's `Time.String()` format. Date-like text in a `TEXT` column remains a `String`; the module does not parse strings as dates. The driver returns a `DateTime` only when it recognizes the stored format. A fixed-offset value with an unrecognized timezone label can fall back to a `String`.
- `Time.String()` may include a process-local monotonic suffix such as `m=+...` when given a `time.Now()` value. The driver can parse that suffix to recover the wall-clock instant, but the parsed `DateTime` has no monotonic reading. Rebinding it therefore omits the suffix, so a SQLite `=` predicate comparing the rebound text with the original stored text may not match, even though both represent the same instant.
- A SQLite URI can opt in to the driver's `_time_format=sqlite` format, for example `file:dates?mode=memory&_time_format=sqlite`. It writes a numeric offset and fractional seconds without a monotonic suffix, but does not normalize equivalent instants to the same stored text; SQLite equality remains text-based.
- SQLite integer, float, string, boolean, and blob driver values map to Ferret `Int`, `Float`, `String`, `Boolean`, and `Binary`.
- SQLite has no dedicated boolean storage class; integer results are returned as `Int` and are not guessed as booleans.
- Handles are opaque host resources and serialize as debug strings such as `<db.sqlite.connection>`.
- Errors include `db::sqlite`, the operation, and the underlying SQLite or validation cause.
