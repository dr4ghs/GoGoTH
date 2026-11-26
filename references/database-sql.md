# go-goth SQL databases

Always `database/sql`, even with Postgres (stdlib `pgx` driver): `*sql.DB` works the same with sqlc, scs, goose and golang-migrate.

| | SQLite | PostgreSQL | MySQL / MariaDB |
|---|---|---|---|
| `go get` | `modernc.org/sqlite` | `github.com/jackc/pgx/v5` | `github.com/go-sql-driver/mysql` |
| driver import | `_ "modernc.org/sqlite"` | `_ "github.com/jackc/pgx/v5/stdlib"` | `_ "github.com/go-sql-driver/mysql"` |
| driver name | `"sqlite"` | `"pgx"` | `"mysql"` |
| default DSN | `file:{{DB_NAME}}.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)` | `postgres://{{DB_USER}}:{{DB_PASSWORD}}@localhost:5432/{{DB_NAME}}?sslmode=disable` | `{{DB_USER}}:{{DB_PASSWORD}}@tcp(localhost:3306)/{{DB_NAME}}?parseTime=true&multiStatements=true` |
| placeholder | `?` | `$1`, `$2` | `?` |
| id | `INTEGER PRIMARY KEY` | `BIGSERIAL PRIMARY KEY` | `BIGINT AUTO_INCREMENT PRIMARY KEY` |
| timestamp | `TIMESTAMP ... DEFAULT CURRENT_TIMESTAMP` | `TIMESTAMPTZ ... DEFAULT now()` | `TIMESTAMP ... DEFAULT CURRENT_TIMESTAMP` |
| blob | `BLOB` | `BYTEA` | `VARBINARY(255)` (hash) / `BLOB` |
| indexed string | `TEXT` | `TEXT` | `VARCHAR(255)` (TEXT can't be UNIQUE/PK) |
| id after INSERT | `RETURNING id` | `RETURNING id` | no RETURNING: `res.LastInsertId()` |
| goose dialect | `goose.DialectSQLite3` | `goose.DialectPostgres` | `goose.DialectMySQL` |
| golang-migrate driver | `database/sqlite` (`sqlite.WithInstance`, name `"sqlite"`) | `database/pgx/v5` (name `"pgx5"`) | `database/mysql` (`mysql.WithInstance`, name `"mysql"`) |
| sqlc engine | `sqlite` | `postgresql` | `mysql` |
| compose | — (volume) | `postgres:17` | `mysql:8.4` (MariaDB: `mariadb:11`, same driver) |

`parseTime=true` is needed to scan TIMESTAMP into `time.Time`; `multiStatements=true` for migrations with several statements. golang-migrate SQLite: **not** `database/sqlite3` (mattn, CGO).

The DSN comes from `DATABASE_URL` (with a local default). SQLite stays pure Go: `CGO_ENABLED=0` works.

## Index
1. Credentials and initial schema
2. Migrations: golang-migrate / goose / none
3. sqlc
4. Wiring in main, hello without sqlc
5. docker-compose
6. Engines not in the list

---

## 1. Credentials and initial schema

No demo table: the demo uses a literal query (§3). The initial migration only holds the tables of the choices: `sessions` with DB sessions (`sessions.md` §1), `users` and `identities` with external auth (`oauth.md` §1).
If no table is needed, the initial migration holds only a comment: it proves the migration runner works and serves as the schema for sqlc. Without migrations, `schema.sql` holds only a comment.
```sql
-- no tables yet: add the project schema here
```

---

## 2. Migrations

### [golang-migrate variant] (default)
`go get github.com/golang-migrate/migrate/v4`.

`internal/db/migrations/000001_init.up.sql` (CREATE …, tables of §1) and `000001_init.down.sql` (DROP of the same tables, in reverse order).

`internal/db/db.go` (markers `[postgres]`, `[sqlite]`, `[mysql]`: keep the engine's lines):
```go
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"time"

	_ "github.com/go-sql-driver/mysql" // [mysql]
	"github.com/golang-migrate/migrate/v4"
	dbdrv "github.com/golang-migrate/migrate/v4/database/mysql"  // [mysql]
	dbdrv "github.com/golang-migrate/migrate/v4/database/pgx/v5" // [postgres]
	dbdrv "github.com/golang-migrate/migrate/v4/database/sqlite" // [sqlite]
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // [postgres]
	_ "modernc.org/sqlite"             // [sqlite]
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open applies pending migrations and opens the DB.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if err := migrateUp(dsn); err != nil {
		return nil, err
	}
	conn, err := sql.Open("pgx", dsn) // [postgres]
	conn, err := sql.Open("sqlite", dsn) // [sqlite]
	conn, err := sql.Open("mysql", dsn) // [mysql]
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := conn.PingContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// migrateUp uses a dedicated connection: m.Close() also closes the *sql.DB passed to the driver.
func migrateUp(dsn string) error {
	conn, err := sql.Open("pgx", dsn) // [postgres]
	conn, err := sql.Open("sqlite", dsn) // [sqlite]
	conn, err := sql.Open("mysql", dsn) // [mysql]
	if err != nil {
		return err
	}
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		conn.Close()
		return err
	}
	drv, err := dbdrv.WithInstance(conn, &dbdrv.Config{})
	if err != nil {
		conn.Close()
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx5", drv) // [postgres]
	m, err := migrate.NewWithInstance("iofs", src, "sqlite", drv) // [sqlite]
	m, err := migrate.NewWithInstance("iofs", src, "mysql", drv) // [mysql]
	if err != nil {
		conn.Close()
		return err
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}
```
SQLite: `database/sqlite` (modernc), **not** `database/sqlite3` (mattn, CGO). MySQL: DDL is not transactional (see goose below), `multiStatements=true` in the DSN.
New migrations: `go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest create -ext sql -dir internal/db/migrations -seq <name>` (tag `sqlite` / `mysql` for the other engines).

### [goose variant]
`go get github.com/pressly/goose/v3`.

`internal/db/migrations/00001_init.sql`:
```sql
-- +goose Up
-- tables of the choices (§1), or just this comment

-- +goose Down
-- DROP of the same tables, in reverse order
```

`internal/db/db.go`:
```go
package db

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"
	"time"

	"github.com/pressly/goose/v3"
	_ "github.com/go-sql-driver/mysql" // [mysql]
	_ "github.com/jackc/pgx/v5/stdlib"  // [postgres]
	_ "modernc.org/sqlite"              // [sqlite]
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open opens the DB and applies pending migrations.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	conn, err := sql.Open("pgx", dsn) // [postgres]
	conn, err := sql.Open("sqlite", dsn) // [sqlite]
	conn, err := sql.Open("mysql", dsn) // [mysql]
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		conn.Close()
		return nil, err
	}
	if err := migrate(ctx, conn); err != nil { // no timeout: MySQL DDL is not transactional
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func migrate(ctx context.Context, conn *sql.DB) error {
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, conn, dir) // [postgres]
	p, err := goose.NewProvider(goose.DialectSQLite3, conn, dir) // [sqlite]
	p, err := goose.NewProvider(goose.DialectMySQL, conn, dir) // [mysql]
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}
```
New migrations: `go run github.com/pressly/goose/v3/cmd/goose@latest -dir internal/db/migrations create <name> sql`.
MySQL: DDL is not transactional, a migration interrupted halfway stays partial (`Error 1050 ... already exists` on restart). No short timeouts on the migration; few statements per file. sqlc engine `mysql` reads goose files ignoring the Down sections.

### [none variant]
`internal/db/schema.sql` with `CREATE TABLE IF NOT EXISTS ...` and embedded in `db.go`:
```go
//go:embed schema.sql
var schema string

// shortcut: idempotent schema at startup, no migrations; switch to goose/golang-migrate when the schema changes.
```
and in `Open`, after the ping: `conn.ExecContext(ctx, schema)`. Otherwise `Open` is as in the goose variant without `migrate`.

---

## 3. sqlc

### internal/db/queries.sql
The demo's test query: checks connection, driver and sqlc code without needing any table.
```sql
-- name: Hello :one
SELECT 'Hello, world!' AS message;
```
PostgreSQL: `SELECT 'Hello, world!'::text AS message;` (without the cast sqlc doesn't know the type). sqlc generates `func (q *Queries) Hello(ctx context.Context) (string, error)`, which is already a `handlers.Hello`: in main `hello := store.New(conn).Hello`.

### sqlc.yaml
```yaml
version: "2"
sql:
  - engine: "sqlite"        # [postgres] "postgresql" · [mysql] "mysql"
    schema: "internal/db/migrations"   # [no migrations] "internal/db/schema.sql"
    queries: "internal/db/queries.sql"
    gen:
      go:
        package: "store"
        out: "internal/store"
```
sqlc reads goose migrations (ignoring the Down sections) and golang-migrate ones (ignoring the `.down.sql` files).
Stay on `database/sql` (no `sql_package`): `store.New(conn)` accepts the `*sql.DB`.

---

## 4. Wiring

The `[sql]` block of the single `main.go` (`templates.md` §3): `db.Open`, `ping = conn.PingContext` for `/healthz`, `hello` from sqlc. `Handler` doesn't receive the DB.

With `access=sql` (no sqlc), in `internal/db/db.go`:
```go
// Hello is the demo's test query (handlers.Hello).
func Hello(conn *sql.DB) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		var msg string
		err := conn.QueryRowContext(ctx, `SELECT 'Hello, world!'`).Scan(&msg) // [postgres] 'Hello, world!'::text
		return msg, err
	}
}
```

Tests: the handlers get a fake `hello` (`templates.md` §4), no DB. If a test needs the DB: SQLite → `db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "test.db"))`; Postgres → `DATABASE_URL` from env and `t.Skip` if missing.

---

## 5. deploy/docker-compose.yml

Start from the base file (`templates.md` §7) and add, per engine, the `app` variables and the `db` service. `depends_on` with `condition: service_healthy` waits for the healthcheck.

SQLite (no service, a volume):
```yaml
  app:
    environment:
      DATABASE_URL: "file:/data/{{DB_NAME}}.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
    volumes: [data:/data]
volumes:
  data:
```
PostgreSQL:
```yaml
  app:
    environment:
      DATABASE_URL: "postgres://{{DB_USER}}:{{DB_PASSWORD}}@db:5432/{{DB_NAME}}?sslmode=disable"
    depends_on:
      db: { condition: service_healthy }
  db:
    image: postgres:17
    environment:
      POSTGRES_USER: {{DB_USER}}
      POSTGRES_PASSWORD: {{DB_PASSWORD}} # local development only
      POSTGRES_DB: {{DB_NAME}}
    ports: ["5432:5432"]
    volumes: [pgdata:/var/lib/postgresql/data]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U {{DB_USER}} -d {{DB_NAME}}"] # without -d it checks the DB named like the user and logs "database ... does not exist"
      interval: 2s
      retries: 15
volumes:
  pgdata:
```
MySQL / MariaDB:
```yaml
  app:
    environment:
      DATABASE_URL: "{{DB_USER}}:{{DB_PASSWORD}}@tcp(db:3306)/{{DB_NAME}}?parseTime=true&multiStatements=true"
    depends_on:
      db: { condition: service_healthy }
  db:
    image: mysql:8.4 # MariaDB: mariadb:11 (MARIADB_* instead of MYSQL_*, healthcheck "healthcheck.sh --connect")
    environment:
      MYSQL_DATABASE: {{DB_NAME}}
      MYSQL_USER: {{DB_USER}}
      MYSQL_PASSWORD: {{DB_PASSWORD}} # local development only
      MYSQL_ROOT_PASSWORD: root
    ports: ["3306:3306"]
    volumes: [mysqldata:/var/lib/mysql]
    healthcheck:
      # 127.0.0.1 (TCP), not localhost: the temporary init server only answers on the socket
      test: ["CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "-u{{DB_USER}}", "-p{{DB_PASSWORD}}"]
      interval: 2s
      retries: 30
volumes:
  mysqldata:
```
With Redis add the service from `database-nosql.md` §3.
Host ports (`5432`, `3306`, `8080`) taken by a local DB (`ss -ltn`): change only the host side (e.g. `"15432:5432"`) and the DSN in `.env.example`.
With a DB server but no compose, the README gives the equivalent `docker run`.

---

## 6. Engines not in the list

`db=<engine>` or a free-text answer to the database question:
- Wire-compatible with a supported engine → that engine's references (`db=` becomes it); change only the compose image, port and default DSN:

  | Engine | Use | Notes |
  |---|---|---|
  | CockroachDB | `postgres` | image `cockroachdb/cockroach`, port 26257, `start-single-node --insecure`: user without password |
  | TimescaleDB, Neon, Supabase Postgres | `postgres` | Timescale: image `timescale/timescaledb`; hosted (Neon, Supabase): no compose service, DSN from the provider in `.env` |
  | MariaDB, TiDB | `mysql` | MariaDB: §5; TiDB: image `pingcap/tidb`, port 4000 |
  | FerretDB | `mongo` | image `ghcr.io/ferretdb/ferretdb` with its Postgres backend (`database-nosql.md`) |
- Otherwise: follow the checklist in `database-nosql.md` §4 and write the code on the existing patterns. Before generating, tell the user that this part has no reference and is not verified by the skill.
