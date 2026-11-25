# Database SQL go-goth

Sempre `database/sql`, anche con Postgres (driver `pgx` stdlib): `*sql.DB` funziona uguale con sqlc, scs, goose e golang-migrate.

| | SQLite | PostgreSQL | MySQL / MariaDB |
|---|---|---|---|
| `go get` | `modernc.org/sqlite` | `github.com/jackc/pgx/v5` | `github.com/go-sql-driver/mysql` |
| import driver | `_ "modernc.org/sqlite"` | `_ "github.com/jackc/pgx/v5/stdlib"` | `_ "github.com/go-sql-driver/mysql"` |
| nome driver | `"sqlite"` | `"pgx"` | `"mysql"` |
| DSN default | `file:{{NAME}}.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)` | `postgres://app:app@localhost:5432/{{NAME}}?sslmode=disable` | `app:app@tcp(localhost:3306)/{{NAME}}?parseTime=true&multiStatements=true` |
| placeholder | `?` | `$1`, `$2` | `?` |
| id | `INTEGER PRIMARY KEY` | `BIGSERIAL PRIMARY KEY` | `BIGINT AUTO_INCREMENT PRIMARY KEY` |
| timestamp | `TIMESTAMP ... DEFAULT CURRENT_TIMESTAMP` | `TIMESTAMPTZ ... DEFAULT now()` | `TIMESTAMP ... DEFAULT CURRENT_TIMESTAMP` |
| blob | `BLOB` | `BYTEA` | `VARBINARY(255)` (hash) / `BLOB` |
| stringa indicizzata | `TEXT` | `TEXT` | `VARCHAR(255)` (TEXT non può essere UNIQUE/PK) |
| id dopo INSERT | `RETURNING id` | `RETURNING id` | niente RETURNING: `res.LastInsertId()` |
| goose dialect | `goose.DialectSQLite3` | `goose.DialectPostgres` | `goose.DialectMySQL` |
| golang-migrate driver | `database/sqlite` (`sqlite.WithInstance`, nome `"sqlite"`) | `database/pgx/v5` (nome `"pgx5"`) | `database/mysql` (`mysql.WithInstance`, nome `"mysql"`) |
| sqlc engine | `sqlite` | `postgresql` | `mysql` |
| compose | — (volume) | `postgres:17` | `mysql:8.4` (MariaDB: `mariadb:11`, stesso driver) |

`parseTime=true` serve per scansionare TIMESTAMP in `time.Time`; `multiStatements=true` per le migrazioni con più statement. golang-migrate SQLite: **non** `database/sqlite3` (mattn, CGO).

Il DSN arriva da `DATABASE_URL` (con default locale). SQLite resta pure Go: `CGO_ENABLED=0` funziona.

## Indice
1. Schema iniziale
2. Migrazioni: goose / golang-migrate / nessuna
3. sqlc
4. Wiring in main, hello senza sqlc
5. docker-compose

---

## 1. Schema iniziale

Nessuna tabella demo: la demo usa una query letterale (§3). La migrazione iniziale contiene solo le tabelle delle scelte: `sessions` con sessioni su DB (`sessions.md` §1), `users` e `identities` con auth esterna (`oauth.md` §1).
Se non serve nessuna tabella, la migrazione iniziale contiene solo un commento (verificato con goose e golang-migrate): prova che il runner delle migrazioni gira e serve a sqlc come schema. Senza migrazioni, `schema.sql` contiene solo un commento.
```sql
-- nessuna tabella ancora: aggiungi qui lo schema del progetto
```

---

## 2. Migrazioni

### [variante goose] (verificato con SQLite)
`go get github.com/pressly/goose/v3`.

`internal/db/migrations/00001_init.sql`:
```sql
-- +goose Up
-- tabelle delle scelte (§1), oppure solo questo commento

-- +goose Down
-- DROP delle stesse tabelle, in ordine inverso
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
	_ "modernc.org/sqlite" // [PostgreSQL] _ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open apre il DB e applica le migrazioni pendenti.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn) // [PostgreSQL] "pgx"
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		conn.Close()
		return nil, err
	}
	if err := migrate(ctx, conn); err != nil { // niente timeout: il DDL MySQL non è transazionale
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
	p, err := goose.NewProvider(goose.DialectSQLite3, conn, dir) // [PostgreSQL] goose.DialectPostgres
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}
```
Nuove migrazioni: `go run github.com/pressly/goose/v3/cmd/goose@latest -dir internal/db/migrations create <nome> sql`.
MySQL (verificato): il DDL non è transazionale, una migrazione interrotta a metà resta parziale (`Error 1050 ... already exists` al riavvio). Niente timeout corti sulla migrazione; poche istruzioni per file. sqlc engine `mysql` legge i file goose ignorando le sezioni Down.

### [variante golang-migrate] (verificato con PostgreSQL)
`go get github.com/golang-migrate/migrate/v4`.

`internal/db/migrations/000001_init.up.sql` (CREATE …) e `000001_init.down.sql` (DROP …).

`internal/db/db.go`:
```go
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"time"

	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open applica le migrazioni pendenti e apre il DB.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if err := migrateUp(dsn); err != nil {
		return nil, err
	}
	conn, err := sql.Open("pgx", dsn)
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

// migrateUp usa una connessione dedicata: m.Close() chiude anche il *sql.DB passato al driver.
func migrateUp(dsn string) error {
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		conn.Close()
		return err
	}
	drv, err := pgxmigrate.WithInstance(conn, &pgxmigrate.Config{})
	if err != nil {
		conn.Close()
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx5", drv)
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
**SQLite** (verificato, anche in Docker con volume): stesso `db.go` con queste sostituzioni: import `"github.com/golang-migrate/migrate/v4/database/sqlite"` e `_ "modernc.org/sqlite"` al posto di pgxmigrate e pgx stdlib (**non** `database/sqlite3`, che è mattn/CGO); `sql.Open("sqlite", dsn)` in `Open` e in `migrateUp`; `sqlite.WithInstance(conn, &sqlite.Config{})`; `migrate.NewWithInstance("iofs", src, "sqlite", drv)`. Anche qui serve la connessione dedicata: `m.Close()` chiude il DB passato.
Nuove migrazioni: `go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest create -ext sql -dir internal/db/migrations -seq <nome>`.

### [variante nessuna]
`internal/db/schema.sql` con `CREATE TABLE IF NOT EXISTS ...` ed embed in `db.go`:
```go
//go:embed schema.sql
var schema string

// shortcut: schema idempotente all'avvio, niente migrazioni; passare a goose/golang-migrate quando lo schema cambia.
```
e in `Open`, dopo il ping: `conn.ExecContext(ctx, schema)`. Per il resto `Open` è come nella variante goose senza `migrate`.

---

## 3. sqlc

### internal/db/queries.sql (verificato con i tre motori)
Query di prova della demo: verifica connessione, driver e codice sqlc senza bisogno di tabelle.
```sql
-- name: Hello :one
SELECT 'Hello, world!' AS message;
```
PostgreSQL: `SELECT 'Hello, world!'::text AS message;` (senza cast sqlc non sa il tipo). sqlc genera `func (q *Queries) Hello(ctx context.Context) (string, error)`, che è già un `handlers.Hello`: in main `hello := store.New(conn).Hello`.

### sqlc.yaml
```yaml
version: "2"
sql:
  - engine: "sqlite"        # [PostgreSQL] "postgresql" · [MySQL] "mysql"
    schema: "internal/db/migrations"   # [nessuna migrazione] "internal/db/schema.sql"
    queries: "internal/db/queries.sql"
    gen:
      go:
        package: "store"
        out: "internal/store"
```
sqlc legge le migrazioni goose (ignora le sezioni Down) e quelle golang-migrate (ignora i `.down.sql`).
Resta su `database/sql` (nessun `sql_package`): `store.New(conn)` accetta il `*sql.DB`.

---

## 4. Wiring

Blocco `[sql]` del `main.go` unico (`templates.md` §3): `db.Open`, `ping = conn.PingContext` per `/healthz`, `hello` da sqlc. `Handler` non riceve il DB.

Con `access=sql` (niente sqlc), in `internal/db/db.go`:
```go
// Hello è la query di prova della demo (handlers.Hello).
func Hello(conn *sql.DB) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		var msg string
		err := conn.QueryRowContext(ctx, `SELECT 'Hello, world!'`).Scan(&msg) // [PostgreSQL] 'Hello, world!'::text
		return msg, err
	}
}
```

Test: gli handler ricevono una `hello` finta (`templates.md` §4), nessun DB. Se un test serve il DB: SQLite → `db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "test.db"))`; Postgres → `DATABASE_URL` da env e `t.Skip` se assente.

---

## 5. deploy/docker-compose.yml

Path e `name:` come in `templates.md` §7; comandi con `docker compose -f deploy/docker-compose.yml`.

SQLite:
```yaml
name: {{NAME}}
services:
  app:
    build: { context: .., dockerfile: deploy/Dockerfile }
    ports: ["8080:8080"]
    env_file: [{ path: ../.env, required: false }]
    environment:
      PORT: "8080" # vince sul PORT della .env locale
      DATABASE_URL: "file:/data/{{NAME}}.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
    volumes: [data:/data]
volumes:
  data:
```
PostgreSQL:
```yaml
name: {{NAME}}
services:
  app:
    build: { context: .., dockerfile: deploy/Dockerfile }
    ports: ["8080:8080"]
    env_file: [{ path: ../.env, required: false }]
    environment:
      PORT: "8080" # vince sul PORT della .env locale
      DATABASE_URL: "postgres://app:app@db:5432/{{NAME}}?sslmode=disable"
    depends_on:
      db: { condition: service_healthy }
  db:
    image: postgres:17
    environment:
      POSTGRES_USER: app
      POSTGRES_PASSWORD: app   # solo sviluppo locale
      POSTGRES_DB: {{NAME}}
    ports: ["5432:5432"]
    volumes: [pgdata:/var/lib/postgresql/data]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U app"]
      interval: 2s
      retries: 15
volumes:
  pgdata:
```
MySQL / MariaDB:
```yaml
name: {{NAME}}
services:
  app:
    build: { context: .., dockerfile: deploy/Dockerfile }
    ports: ["8080:8080"]
    env_file: [{ path: ../.env, required: false }]
    environment:
      PORT: "8080" # vince sul PORT della .env locale
      DATABASE_URL: "app:app@tcp(db:3306)/{{NAME}}?parseTime=true&multiStatements=true"
    depends_on:
      db: { condition: service_healthy }
  db:
    image: mysql:8.4          # MariaDB: mariadb:11 (MARIADB_* al posto di MYSQL_*, healthcheck "healthcheck.sh --connect")
    environment:
      MYSQL_DATABASE: {{NAME}}
      MYSQL_USER: app
      MYSQL_PASSWORD: app      # solo sviluppo locale
      MYSQL_ROOT_PASSWORD: root
    ports: ["3306:3306"]
    volumes: [mysqldata:/var/lib/mysql]
    healthcheck:
      # 127.0.0.1 (TCP), non localhost: il server temporaneo di init risponde solo sul socket
      test: ["CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "-uapp", "-papp"]
      interval: 2s
      retries: 30
volumes:
  mysqldata:
```
Con Redis aggiungi il servizio da `database-nosql.md`.
Le porte host (`5432`, `3306`, `8080`) collidono con un DB già installato in locale: se una è occupata (`ss -ltn`), cambia solo il lato host (es. `"15432:5432"`) e aggiorna il DSN di `.env.example`.
Con un DB server ma senza compose, il README indica come avviarlo in locale (`docker run` equivalente).
