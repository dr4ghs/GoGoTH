# go-goth core templates

Placeholders (in all references):
- project: `{{MODULE}}` module path, `{{NAME}}` name, `{{VERSION}}` app version;
- database: `{{DB_NAME}}`, `{{DB_USER}}`, `{{DB_PASSWORD}}` (`database-sql.md` §1);
- `{{GO_VERSION}}`: the chosen Go version, major.minor (local from `go version`, or the requested one);
- asset versions (§9): `{{HTMX_VERSION}}`, `{{ALPINE_VERSION}}`, `{{TAILWIND_VERSION}}` and `{{DAISYUI_VERSION}}` with the `v` (e.g. `v4.3.5`), `{{SASS_VERSION}}` without `v`;
- npm (webpack): `{{TS_LOADER_VERSION}}`, `{{TYPESCRIPT_VERSION}}`, `{{WEBPACK_VERSION}}`, `{{WEBPACK_CLI_VERSION}}`.
Sections marked **[variant]** are picked based on the questionnaire. DB, sessions and UI extend these files: see `database-sql.md` (or `database-nosql.md`), `sessions.md`, `oauth.md`, `ui.md`.

Layout: frontend in `web/` (`web/views`, `web/static`, `web/src` (frontend root: TS/JS, CSS/SCSS sources, npm configs, `node_modules`), `web/components`), backend in `internal/`, Docker in `deploy/`. Go imports: `{{MODULE}}/web/views`, and `{{MODULE}}/web/static` with `static=embed|hybrid`.

## Index
0. Version and /healthz
0.1 Logger (`internal/logger`)
1. Static files (disk / embed / hybrid, extra folders), CSS source, vendored JS
2. web/views/ — templ
3. Handlers, main, CSRF
4. Tests
5. Task runner (Makefile, Taskfile, justfile)
6. air
7. Docker (`deploy/`)
8. .gitignore, .env.example
9. Versions

---

## 0. Version and /healthz

No `VERSION` file: the version is a variable at the top of each task runner file (`version := "{{VERSION}}"` in the justfile, `VERSION := {{VERSION}}` in the Makefile, `vars.VERSION` in the Taskfile, §5), injected by `build`/`build-linux` with `-ldflags "-X main.version=..."`. air builds with `dev`. shortcut: with several runners the value is repeated in each file; bump them together.

In `cmd/server/main.go` (§3): `var version = "dev"`, logged at startup (`listening`) and exposed on `GET /healthz`. With a DB `/healthz` also pings (2s timeout): `{"status":"ok","version":"…","db":"ok"}`, or 503 with `"status":"degraded","db":"error"`. Without a DB: `{"status":"ok","version":"…"}`.

---

## 0.1 Logger (`internal/logger/logger.go`)

Always logs to screen; with `LOG_FILE` also to a rotating file (`go get gopkg.in/natefinch/lumberjack.v2`). Env: `LOG_LEVEL` (`debug` · `info` · `warn` · `error`, default `info`), `LOG_FORMAT` (`text` · `json`, default `text`), `LOG_FILE` (empty = screen only).
With every variant `slog` stays the global logger: the rest of the code (handlers, db, auth) uses `slog.Info/Error` and doesn't change. zerolog, zap and charm also return the native logger for whoever wants it.

In main, as the first statement:
```go
	closeLog := logger.Setup() // zerolog/zap/charm: _, closeLog := logger.Setup()
	defer closeLog()
```
import `{{MODULE}}/internal/logger`. `os.Exit` skips the `defer`: that's fine, lumberjack writes unbuffered.

### [slog variant]
```go
package logger

import (
	"io"
	"log/slog"
	"os"

	"gopkg.in/natefinch/lumberjack.v2"
)

// Setup configures slog as the global logger. Always to screen; with LOG_FILE also to a rotating file.
// LOG_LEVEL: debug|info|warn|error (default info). LOG_FORMAT: text|json (default text).
func Setup() (close func() error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(os.Getenv("LOG_LEVEL"))); err != nil {
		level = slog.LevelInfo
	}
	var w io.Writer = os.Stdout
	close = func() error { return nil }
	if path := os.Getenv("LOG_FILE"); path != "" {
		f := &lumberjack.Logger{Filename: path, MaxSize: 100, MaxBackups: 5, MaxAge: 30, Compress: true} // MB, files, days
		w, close = io.MultiWriter(os.Stdout, f), f.Close
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewTextHandler(w, opts)
	if os.Getenv("LOG_FORMAT") == "json" {
		h = slog.NewJSONHandler(w, opts)
	}
	slog.SetDefault(slog.New(h))
	return close
}
```
Screen and file share the same format (`LOG_FORMAT`).

### [zerolog variant]
`go get github.com/rs/zerolog github.com/samber/slog-zerolog/v2`.
```go
package logger

import (
	"io"
	"log/slog"
	"os"

	"github.com/rs/zerolog"
	slogzerolog "github.com/samber/slog-zerolog/v2"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Setup creates the zerolog logger and bridges slog to it, so the rest of the code uses slog.
// Always to screen (human-readable with LOG_FORMAT=text, the default); with LOG_FILE also to a rotating JSON file.
func Setup() (zerolog.Logger, func() error) {
	level, err := zerolog.ParseLevel(os.Getenv("LOG_LEVEL"))
	if err != nil || level == zerolog.NoLevel {
		level = zerolog.InfoLevel
	}
	var screen io.Writer = os.Stdout
	if os.Getenv("LOG_FORMAT") != "json" {
		screen = zerolog.ConsoleWriter{Out: os.Stdout}
	}
	writers := []io.Writer{screen}
	close := func() error { return nil }
	if path := os.Getenv("LOG_FILE"); path != "" {
		f := &lumberjack.Logger{Filename: path, MaxSize: 100, MaxBackups: 5, MaxAge: 30, Compress: true}
		writers, close = append(writers, f), f.Close
	}
	zl := zerolog.New(zerolog.MultiLevelWriter(writers...)).Level(level).With().Timestamp().Logger()
	slog.SetDefault(slog.New(slogzerolog.Option{Level: slog.LevelDebug, Logger: &zl, NoTimestamp: true}.NewZerologHandler()))
	return zl, close
}
```
`NoTimestamp: true` avoids a duplicate `time` field (`zl` already adds it). zerolog does the level filtering.

### [zap variant]
`go get go.uber.org/zap go.uber.org/zap/exp`.
```go
package logger

import (
	"log/slog"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Setup creates the zap logger and bridges slog to it, so the rest of the code uses slog.
// Always to screen (console with LOG_FORMAT=text, the default); with LOG_FILE also to a rotating JSON file.
func Setup() (*zap.Logger, func() error) {
	level, err := zapcore.ParseLevel(os.Getenv("LOG_LEVEL"))
	if err != nil {
		level = zapcore.InfoLevel
	}
	enc := zap.NewProductionEncoderConfig()
	enc.EncodeTime = zapcore.ISO8601TimeEncoder
	screen := zapcore.NewJSONEncoder(enc)
	if os.Getenv("LOG_FORMAT") != "json" {
		screen = zapcore.NewConsoleEncoder(enc)
	}
	cores := []zapcore.Core{zapcore.NewCore(screen, zapcore.Lock(os.Stdout), level)}
	close := func() error { return nil }
	if path := os.Getenv("LOG_FILE"); path != "" {
		f := &lumberjack.Logger{Filename: path, MaxSize: 100, MaxBackups: 5, MaxAge: 30, Compress: true}
		cores = append(cores, zapcore.NewCore(zapcore.NewJSONEncoder(enc), zapcore.AddSync(f), level))
		close = f.Close
	}
	core := zapcore.NewTee(cores...)
	slog.SetDefault(slog.New(zapslog.NewHandler(core)))
	return zap.New(core), close
}
```

### [charm variant]
`go get github.com/charmbracelet/log`. Requires Go ≥ 1.26 (`slog.NewMultiHandler`): with `go=` < 1.26 say so and propose another variant.
```go
package logger

import (
	"log/slog"
	"os"
	"time"

	"github.com/charmbracelet/log"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Setup creates the charm logger and bridges slog to it, so the rest of the code uses slog.
// Always to screen (colored with LOG_FORMAT=text, the default); with LOG_FILE also to a rotating JSON file.
func Setup() (*log.Logger, func() error) {
	level, err := log.ParseLevel(os.Getenv("LOG_LEVEL"))
	if err != nil {
		level = log.InfoLevel
	}
	opts := log.Options{Level: level, ReportTimestamp: true, TimeFormat: time.Kitchen}
	if os.Getenv("LOG_FORMAT") == "json" {
		opts.Formatter, opts.TimeFormat = log.JSONFormatter, time.RFC3339
	}
	screen := log.NewWithOptions(os.Stdout, opts)
	handlers := []slog.Handler{screen}
	close := func() error { return nil }
	if path := os.Getenv("LOG_FILE"); path != "" {
		f := &lumberjack.Logger{Filename: path, MaxSize: 100, MaxBackups: 5, MaxAge: 30, Compress: true}
		handlers = append(handlers, log.NewWithOptions(f, log.Options{Level: level, ReportTimestamp: true, TimeFormat: time.RFC3339, Formatter: log.JSONFormatter}))
		close = f.Close
	}
	slog.SetDefault(slog.New(slog.NewMultiHandler(handlers...))) // Go ≥ 1.26
	return screen, close
}
```
charm's `*log.Logger` is already an `slog.Handler`: no bridge. Colors appear only on a terminal (not in Docker nor in files).

### [Other variant] logger chosen by the user
Same shape: `Setup()` reads the three env vars, writes to stdout + lumberjack with `LOG_FILE`, and bridges slog through the logger's slog handler if one exists (look it up on pkg.go.dev). If none exists, tell the user: either the generated code uses the native logger instead of `slog.*`, or a small `slog.Handler` gets written.

---

## 1. Static files

Modes (`static=`):
- `disk` (default): the server reads `STATIC_DIR` (default `web/static`) for everything;
- `embed`: everything in the binary;
- `hybrid`: the types in `static_embed` are in the binary, everything else from `STATIC_DIR`, in production too; with air (`-tags dev`) everything from disk.

Extra folders (`static_dirs`) can change the mode: all folders embedded → `embed`, none → `disk`, a mix → `hybrid`. Every folder of a chosen type (`img/`, `fonts/`, `docs/`) and every extra folder is created with an empty `.gitkeep`.

### [static=embed variant] web/static/static.go
Vendored:
```go
package static

import "embed"

//go:embed css/output.css js
var FS embed.FS
```
CDN without a bundler: `//go:embed css/output.css`. CDN with TS/JS: `//go:embed css/output.css js` (`js` holds the generated `app.js`). Plain CSS: `css` instead of `css/output.css`.
Generated assets don't exist in a clean clone: `go build` fails with `pattern ...: no matching files` until `generate` runs. Say so in the README.

### [static=disk variant]
No `static.go`: the server reads `STATIC_DIR` (default `web/static`, relative to the folder it starts from). In the §3 routes use the disk file server instead of `static.FS`:
`http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static"))))`
and remove the `{{MODULE}}/web/static` import. In the Dockerfile copy the assets next to the binary (§7). The whole folder is served: no secrets or sources in `web/static` (sources live in `web/src`).

### [static=hybrid variant]
With `-tags dev` (air) everything is read from disk, so CSS/JS changes don't require recompiling Go.
`web/static/static.go` (example: CSS + JS and images embedded):
```go
//go:build !dev

package static

import (
	"embed"
	"io/fs"
)

//go:embed css/output.css js all:img
var embedded embed.FS

// FS: the embedded types, served from the binary (normal build).
var FS fs.FS = embedded

// EmbeddedDirs: the folders served from FS; everything else comes from STATIC_DIR.
var EmbeddedDirs = []string{"css", "js", "img"}
```
`web/static/static_dev.go`:
```go
//go:build dev

package static

import "os"

// FS: assets read from disk with -tags dev (air), no recompiling for CSS/JS.
var FS = os.DirFS("web/static")

// EmbeddedDirs: same list as static.go, so the routes don't change in dev.
var EmbeddedDirs = []string{"css", "js", "img"}
```
`//go:embed` patterns, one per embedded type:
- CSS + JS: as in the embed variant (`css/output.css js`; plain CSS `css`; CDN without a bundler only the CSS). `EmbeddedDirs`: `"css"` and, if embedded, `"js"`.
- images, fonts, documents: `all:img`, `all:fonts`, `all:docs`; extra folders `all:<path>`. `all:` because a folder with only `.gitkeep` has no embeddable files without it (`.gitkeep` is then served too: harmless).
Routes: §3, `[hybrid]` block. Dockerfile: §7. air: §6.

### Extra folders
Asked as `<path> embed|disk`, one per line. `<path>` is relative to `web/static` (e.g. `uploads`, `media/video`), characters `[A-Za-z0-9_/-]`, no `..`, no leading `/`; the URL mirrors the path (`web/static/<path>` → `/static/<path>/`).
`mkdir -p web/static/<path>` + empty `.gitkeep`. `disk`: nothing else, `/static/<path>/` is served from `STATIC_DIR`. `embed` with `static=embed`: add `all:<path>` to the `//go:embed` line. `embed` with `static=hybrid`: `all:<path>` in `//go:embed` and `"<path>"` in `EmbeddedDirs` (both files).

### web/src/css/input.css
```css
@import "tailwindcss";
@source "../../views";
```
(`@source` is relative to the CSS file: `web/src/css` → `web/views`.) Sources stay out of `web/static`, so they are not served.

### Vendored JS
```bash
mkdir -p web/static/js
curl -sSfLo web/static/js/htmx.min.js https://cdn.jsdelivr.net/npm/htmx.org@{{HTMX_VERSION}}/dist/htmx.min.js
curl -sSfLo web/static/js/alpine.min.js https://cdn.jsdelivr.net/npm/alpinejs@{{ALPINE_VERSION}}/dist/cdn.min.js
```

---

## 2. web/views/

### web/views/layout.templ
```templ
package views

templ Layout(title string) {
	<!DOCTYPE html>
	<html lang="en">
		<head>
			<meta charset="utf-8"/>
			<meta name="viewport" content="width=device-width, initial-scale=1"/>
			<title>{ title }</title>
			<link rel="stylesheet" href="/static/css/output.css"/>
			<script src="/static/js/htmx.min.js" defer></script>
			<script src="/static/js/alpine.min.js" defer></script>
		</head>
		<body class="min-h-screen bg-slate-50 text-slate-900">
			{ children... }
		</body>
	</html>
}
```
With TS/JS add `<script src="/static/js/app.js" defer></script>` after the two scripts (`frontend.md` §3; with npm JS libs it's the only script).
**[CDN variant]** replace the two `<script>`s with:
```templ
			<script src="https://cdn.jsdelivr.net/npm/htmx.org@{{HTMX_VERSION}}/dist/htmx.min.js" defer></script>
			<script src="https://cdn.jsdelivr.net/npm/alpinejs@{{ALPINE_VERSION}}/dist/cdn.min.js" defer></script>
```

### web/views/home.templ
`HomeData` gathers everything the home page shows, so `Home`'s signature doesn't change with the choices. Keep the fields of the choices made and remove the lines marked for the others.
```templ
package views

import "strconv" // [sessions]

type HomeData struct {
	Message  string // "Hello, world!": from the DB if there is one, fixed otherwise
	Visits   int    // [sessions]
	LoggedIn bool   // [login]
}

templ Home(d HomeData) {
	@Layout("{{NAME}}") { // [!login]
	@Layout("{{NAME}}", d.LoggedIn) { // [login]
		<main class="mx-auto max-w-xl space-y-6 p-8">
			<h1 class="text-3xl font-bold">{ d.Message }</h1>
			<p>Visits in this session: { strconv.Itoa(d.Visits) }</p> <!-- [sessions] -->
			<button hx-post="/clicked" hx-swap="outerHTML" class="rounded bg-blue-600 px-4 py-2 text-white hover:bg-blue-700">
				Try HTMX
			</button>
			<div x-data="{ count: 0 }">
				<button x-on:click="count++" class="rounded bg-emerald-600 px-4 py-2 text-white hover:bg-emerald-700">
					Alpine: <span x-text="count"></span>
				</button>
			</div>
		</main>
	}
}

templ Clicked(message string) {
	<p class="font-medium text-blue-700">{ message } (server response via HTMX)</p>
}
```
The `// [x]` and `<!-- [x] -->` markers are only for the generator: they don't stay in the files. `[!x]` = only if `x` is **not** chosen.
Use `x-on:click`, not `@click`: in templ `@` introduces a component call.
With login `Layout` also receives `loggedIn` (navbar, `sessions.md` §4). With daisyUI/shadcn-templ the classes/components change: see `ui.md`.

---

## 3. Handlers, main, CSRF

`http.NewCrossOriginProtection()` (Go 1.25) is always included, as the outermost handler: it rejects with 403 cross-origin non-safe requests (POST, PUT, DELETE…) based on `Sec-Fetch-Site`/`Origin`. GETs pass.

This is the **single** version of `handlers.go` and `main.go`, for all types and choices. Keep the lines and blocks of the choices made and remove those marked for the others. Markers:
- `[web]` / `[api]`: project type;
- `[db]`: any DB; `[sql]`: SQL DB; `[postgres]`, `[sqlite]`, `[mysql]`: SQL engine; `[sqlc]` / `[database/sql]`: SQL access; `[mongo]`, `[redis]`;
- `[slog]`: slog logger (`[!slog]`: the others);
- `[!x]`: the line stays when `x` was NOT chosen; several markers on one line must all hold.
- `[sessions]` (also with login), `[login]`, `[oauth]`;
- `[embed]`: embed or hybrid static; `[hybrid]`: hybrid static; `[disk]`: static from disk.

The blocks specific to each choice (`auth.go`, `oauth.go`, `db.go`, stores) live in their references. The login and OAuth handlers are appended at the bottom of `handlers.go` (`sessions.md` §4, `oauth.md` §6).

`Handler` doesn't know about the DB: it receives `hello`, the function that produces the demo message. This way tests and handlers don't change with the chosen engine.

### internal/handlers/handlers.go
```go
package handlers

import (
	"context"
	"encoding/json" // [api]
	"log/slog"
	"net/http"

	"github.com/a-h/templ"          // [web]
	"github.com/alexedwards/scs/v2" // [sessions]

	"{{MODULE}}/internal/auth" // [login]
	"{{MODULE}}/web/views"     // [web]
)

// Hello produces the demo message: a test query on the DB, or fixed text without a DB (main.go).
type Hello func(ctx context.Context) (string, error)

type Handler struct {
	hello Hello
	sm    *scs.SessionManager // [sessions]
	auth  *auth.Auth          // [login]
}

func New(hello Hello, sm *scs.SessionManager, a *auth.Auth) *Handler { // [login]
func New(hello Hello, sm *scs.SessionManager) *Handler { // [sessions][!login]
func New(hello Hello) *Handler { // [!sessions]
	return &Handler{hello: hello, sm: sm, auth: a} // [login]
	return &Handler{hello: hello, sm: sm} // [sessions][!login]
	return &Handler{hello: hello} // [!sessions]
}

// [web]
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	msg, ok := h.message(w, r)
	if !ok {
		return
	}
	d := views.HomeData{Message: msg}
	d.Visits = h.sm.GetInt(r.Context(), "visits") + 1 // [sessions]
	h.sm.Put(r.Context(), "visits", d.Visits)         // [sessions]
	d.LoggedIn = h.auth.UserID(r) != ""               // [login]
	render(w, r, http.StatusOK, views.Home(d))
}

// [web]
func (h *Handler) Clicked(w http.ResponseWriter, r *http.Request) {
	if msg, ok := h.message(w, r); ok {
		render(w, r, http.StatusOK, views.Clicked(msg))
	}
}

// [api]
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	msg, ok := h.message(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"message": msg}); err != nil {
		slog.Error("encode", "err", err)
	}
}

func (h *Handler) message(w http.ResponseWriter, r *http.Request) (string, bool) {
	msg, err := h.hello(r.Context())
	if err != nil {
		slog.Error("hello", "err", err)
		http.Error(w, "database unreachable", http.StatusServiceUnavailable)
		return "", false
	}
	return msg, true
}

// [web]
func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("render", "err", err)
	}
}
```

### cmd/server/main.go
`go get github.com/joho/godotenv`. `godotenv.Load()` reads `.env` if present and doesn't override variables already in the environment (in Docker `environment:` and `env_file` apply). A missing `.env` is not an error; a malformed one is.
```go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/alexedwards/scs/goredisstore" // [sessions][redis]
	"github.com/alexedwards/scs/mysqlstore"   // [sessions][mysql][!redis]
	"github.com/alexedwards/scs/postgresstore" // [sessions][postgres][!redis]
	"github.com/alexedwards/scs/sqlite3store" // [sessions][sqlite][!redis]
	"github.com/alexedwards/scs/v2" // [sessions]
	"github.com/joho/godotenv"

	"{{MODULE}}/internal/auth" // [login]
	"{{MODULE}}/internal/cache" // [redis]
	"{{MODULE}}/internal/db" // [db]
	"{{MODULE}}/internal/handlers"
	"{{MODULE}}/internal/logger"
	"{{MODULE}}/internal/store" // [sqlc]
	"{{MODULE}}/web/static" // [embed]
)

var version = "dev" // overridden by -ldflags "-X main.version=..."

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("env", "err", err)
		os.Exit(1)
	}
	closeLog := logger.Setup() // [slog]
	_, closeLog := logger.Setup() // [!slog]
	defer closeLog()
	ctx := context.Background() // [db]
	addr := ":" + getenv("PORT", "8080")

	// without a DB: fixed message and /healthz without ping
	hello := func(context.Context) (string, error) { return "Hello, world!", nil }
	var ping func(context.Context) error

	// [sql]
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "file:{{DB_NAME}}.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")) // [sqlite]
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "postgres://{{DB_USER}}:{{DB_PASSWORD}}@localhost:5432/{{DB_NAME}}?sslmode=disable")) // [postgres]
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "{{DB_USER}}:{{DB_PASSWORD}}@tcp(localhost:3306)/{{DB_NAME}}?parseTime=true&multiStatements=true")) // [mysql]
	if err != nil {
		slog.Error("db", "err", err)
		os.Exit(1)
	}
	defer conn.Close()
	ping = conn.PingContext
	hello = store.New(conn).Hello // [sqlc]
	hello = db.Hello(conn)        // [database/sql]

	// [mongo]
	client, _, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://{{DB_USER}}:{{DB_PASSWORD}}@localhost:27017/?authSource=admin"), "{{DB_NAME}}") // [!oauth][!sessions]
	client, _, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://{{DB_USER}}:{{DB_PASSWORD}}@localhost:27017/?authSource=admin"), "{{DB_NAME}}") // [!oauth][sessions][redis]
	client, mdb, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://{{DB_USER}}:{{DB_PASSWORD}}@localhost:27017/?authSource=admin"), "{{DB_NAME}}") // [oauth]
	client, mdb, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://{{DB_USER}}:{{DB_PASSWORD}}@localhost:27017/?authSource=admin"), "{{DB_NAME}}") // [!oauth][sessions][!redis]
	if err != nil {
		slog.Error("mongo", "err", err)
		os.Exit(1)
	}
	defer client.Disconnect(context.Background())
	ping = func(ctx context.Context) error { return client.Ping(ctx, nil) }
	hello = db.Hello(client)

	// [redis]
	rdb, err := cache.Open(context.Background(), getenv("REDIS_URL", "redis://localhost:6379/0"))
	if err != nil {
		slog.Error("redis", "err", err)
		os.Exit(1)
	}
	defer rdb.Close()

	// [sessions]
	sm := scs.New()
	sm.Store = postgresstore.New(conn) // [postgres][!redis]
	sm.Store = sqlite3store.New(conn)  // [sqlite][!redis]
	sm.Store = mysqlstore.New(conn)    // [mysql][!redis]
	sm.Store = goredisstore.New(rdb)   // [redis]
	// shortcut: in-memory sessions (memstore), lost on restart and not shared between instances; switch to a DB/Redis store in production. // [!db][!redis]
	sm.Lifetime = 24 * time.Hour
	sm.Cookie.Secure = os.Getenv("COOKIE_SECURE") == "true" // true in production (HTTPS)

	// [sessions][mongo][!redis]
	mongoStore, err := db.NewMongoStore(ctx, mdb)
	if err != nil {
		slog.Error("sessions", "err", err)
		os.Exit(1)
	}
	sm.Store = mongoStore

	a := auth.New(sm) // [login]

	// [oauth]
	users := auth.SQLUsers{DB: conn} // [sql]
	users := auth.MongoUsers{Users: mdb.Collection("users"), Identities: mdb.Collection("identities")} // [mongo]
	a.WithOAuth(users, users, auth.LoadProviders(ctx, sm, getenv("OAUTH_REDIRECT_BASE", "http://localhost:8080")))

	h := handlers.New(hello, sm, a) // [login]
	h := handlers.New(hello, sm)    // [sessions][!login]
	h := handlers.New(hello)        // [!sessions]

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(ping))
	mux.HandleFunc("GET /{$}", h.Home)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.FS))) // [web][embed][!hybrid]
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static"))))) // [web][disk]
	// [web][hybrid]
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static")))))
	for _, d := range static.EmbeddedDirs { // longer pattern wins: these folders come from the binary
		mux.Handle("GET /static/"+d+"/", http.StripPrefix("/static/", http.FileServerFS(static.FS)))
	}

	mux.HandleFunc("POST /clicked", h.Clicked) // [web]
	// [login]
	mux.HandleFunc("GET /login", h.LoginPage)
	mux.HandleFunc("POST /login", h.Login)
	mux.HandleFunc("POST /logout", h.Logout)
	mux.Handle("GET /account", a.RequireAuth(http.HandlerFunc(h.Account)))
	// [oauth]
	mux.HandleFunc("GET /auth/{provider}", h.OAuthBegin)
	mux.HandleFunc("GET /auth/{provider}/callback", h.OAuthCallback)

	var handler http.Handler = mux
	handler = sm.LoadAndSave(handler) // [sessions]
	// CrossOriginProtection, always outermost: blocks cross-origin POST/PUT/DELETE (CSRF) via Sec-Fetch-Site/Origin.
	handler = http.NewCrossOriginProtection().Handler(handler)

	slog.Info("listening", "addr", addr, "version", version)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

// healthz reports the version and, with a DB, the ping result (503 if it fails).
func healthz(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, status := map[string]string{"status": "ok", "version": version}, http.StatusOK
		if ping != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			res["db"] = "ok"
			if err := ping(ctx); err != nil {
				slog.Warn("healthz", "err", err)
				res["status"], res["db"], status = "degraded", "error", http.StatusServiceUnavailable
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(res)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
```
- The two "without a DB" lines always stay: they are the default the DB block overrides (`ping` nil → `/healthz` without `db`).
- Engine markers `[postgres]`, `[sqlite]`, `[mysql]` pick the default DSN (`database-sql.md` §1) and the session store (`sessions.md` §2). With Redis the session store is always Redis.
- `mdb` is only needed for OAuth with Mongo or the `MongoStore`: otherwise `client, _, err :=`.
- `[slog]` / `[!slog]`: slog's `Setup` returns only the close function, the others also return the logger.
- Run `gofmt -w .` after removing the markers (comment alignment).
- Protected routes: `mux.Handle("GET /x", a.RequireAuth(http.HandlerFunc(h.X)))`.

---

## 4. Tests

### internal/handlers/handlers_test.go
```go
package handlers_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2" // [sessions]

	"{{MODULE}}/internal/auth" // [login]
	"{{MODULE}}/internal/handlers"
)

func hello(context.Context) (string, error) { return "Hello, world!", nil }

type route func(*handlers.Handler, http.ResponseWriter, *http.Request)

// serve builds the Handler with the given hello and runs a request, behind sessions if there are any.
func serve(hello handlers.Hello, fn route, method, path string) *httptest.ResponseRecorder {
	sm := scs.New() // [sessions] memstore: enough for tests
	h := handlers.New(hello, sm, auth.New(sm)) // [login]
	h := handlers.New(hello, sm) // [sessions][!login]
	h := handlers.New(hello) // [!sessions]
	var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fn(h, w, r) })
	next = sm.LoadAndSave(next) // [sessions]
	rec := httptest.NewRecorder()
	next.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		fn           route
	}{
		{"GET", "/", (*handlers.Handler).Home},
		{"POST", "/clicked", (*handlers.Handler).Clicked}, // [web]
	} {
		rec := serve(hello, tc.fn, tc.method, tc.path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hello, world!") {
			t.Errorf("%s %s = %d, body: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

// An unreachable DB must not give 200.
func TestHelloError(t *testing.T) {
	down := func(context.Context) (string, error) { return "", errors.New("down") }
	if rec := serve(down, (*handlers.Handler).Home, "GET", "/"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET / with DB down = %d, want 503", rec.Code)
	}
}
```
With sessions the handlers go through `sm.LoadAndSave` (without it, `GetInt` panics: "no session data in context"). The demo login test is in `sessions.md` §5.

---

## 5. Task runner

CSS command:
- Standalone: `bin/tailwindcss -i web/src/css/input.css -o web/static/css/output.css --minify`
- npm: `cd web/src && npx @tailwindcss/cli -i css/input.css -o ../static/css/output.css --minify`

One file for each chosen runner (`runner=just,make,...`), all with the same targets; the README shows the commands of the main one (just if chosen, otherwise the first in the order just · make · task).
Each variant has: `tools`, `templ`, `css`, `generate`, `build`, `build-linux`, `run`, `test`, `dev`, `clean` (+ `docker`, `up`, `down` with Docker).
- The version is a variable at the top of each file (`{{VERSION}}`, §0); `build` and `build-linux` pass `-ldflags "-X main.version=<version>"`.
- `build-linux`: the binary for the container, built on the host after `generate`: `CGO_ENABLED=0 GOOS=linux GOARCH=$(go env GOARCH) go build -ldflags "-s -w -X main.version=<version>" -o bin/app-linux ./cmd/server`. Docker builds nothing (§7).
- `clean`: `rm -rf bin tmp web/static/css/output.css web/static/js/app.js` (generated code `*_templ.go` and `internal/store` stays: it's committed).
- With TS/JS: a `js` target at the end of `generate` (command in `frontend.md`). SCSS / plain CSS: `css` changes or goes away (`frontend.md`).
- Without air: `dev` = `run` (with `static=hybrid`: `go run -tags dev ./cmd/server`).
- With sqlc: an `sqlc` target at the start of `generate`.
- `tools` exists only if something is downloaded or installed (Tailwind/Dart Sass/daisyUI binaries, npm); otherwise no `tools` and no dependency on it.
- npm: the frontend root is `web/src` (`package.json`, `package-lock.json`, `node_modules/` there). `tools` = `test -d web/src/node_modules || npm --prefix web/src install` (Taskfile: `dir: web/src`, `sources: [package.json]`), no binary download. `web/src/package.json` for Tailwind npm without webpack:
  ```json
  { "private": true, "devDependencies": { "tailwindcss": "{{TAILWIND_VERSION without v}}", "@tailwindcss/cli": "{{TAILWIND_VERSION without v}}" } }
  ```
  With webpack merge these devDependencies with those in `frontend.md` §5. The CSS command (`npx @tailwindcss/cli ...`) also goes in air's `pre_cmd`.
- Standalone daisyUI: `tools` also downloads the `.mjs` files (`ui.md`). SCSS: `tools` downloads Dart Sass (`frontend.md` §2).
- With Docker: a `docker` target (`docker build -f deploy/Dockerfile -t {{NAME}} .`, depends on `build-linux`). With compose also `up` (depends on `build-linux`, then `docker compose -f deploy/docker-compose.yml up -d --build`) and `down` (`docker compose -f deploy/docker-compose.yml down`).
- With compose and a DB server (PostgreSQL, MySQL, MongoDB) or Redis: a `db` target that starts only those services and waits for their healthcheck, and `dev` depends on it (the app exits at startup without its DB). Services: `db` if there is a DB server, plus `redis` only with `redis=yes`. SQLite without Redis: no `db` target. Without compose: no target, the README gives the `docker run` command.
  Recipes in §5.1.

### [Makefile variant]
```make
VERSION := {{VERSION}}
TAILWIND_VERSION := {{TAILWIND_VERSION}}
TAILWIND := bin/tailwindcss
TW_OS := $(if $(filter Darwin,$(shell uname -s)),macos,linux)
TW_ARCH := $(if $(filter arm64 aarch64,$(shell uname -m)),arm64,x64)
COMPOSE := docker compose -f deploy/docker-compose.yml

.PHONY: tools generate templ css build build-linux run test dev clean docker up down

tools: $(TAILWIND)

$(TAILWIND):
	mkdir -p bin
	curl -sSfLo $@ https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-$(TW_OS)-$(TW_ARCH)
	chmod +x $@

generate: templ css

templ:
	go tool templ generate

css: $(TAILWIND)
	$(TAILWIND) -i web/src/css/input.css -o web/static/css/output.css --minify

build: generate
	go build -ldflags "-X main.version=$(VERSION)" -o bin/app ./cmd/server

build-linux: generate
	CGO_ENABLED=0 GOOS=linux GOARCH=$$(go env GOARCH) go build -ldflags "-s -w -X main.version=$(VERSION)" -o bin/app-linux ./cmd/server

run: build
	./bin/app

test: generate
	go test ./...

dev: tools
	go tool air

clean:
	rm -rf bin tmp web/static/css/output.css web/static/js/app.js

docker: build-linux
	docker build -f deploy/Dockerfile -t {{NAME}} .

up: build-linux
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down
```

### [Taskfile.yml variant]
```yaml
version: "3"

vars:
  VERSION: {{VERSION}}
  TAILWIND_VERSION: {{TAILWIND_VERSION}}
  TW_OS: '{{if eq OS "darwin"}}macos{{else}}linux{{end}}'
  TW_ARCH: '{{if eq ARCH "arm64"}}arm64{{else}}x64{{end}}'
  COMPOSE: docker compose -f deploy/docker-compose.yml

tasks:
  tools:
    status: [test -x bin/tailwindcss]
    cmds:
      - mkdir -p bin
      - curl -sSfLo bin/tailwindcss https://github.com/tailwindlabs/tailwindcss/releases/download/{{.TAILWIND_VERSION}}/tailwindcss-{{.TW_OS}}-{{.TW_ARCH}}
      - chmod +x bin/tailwindcss
  templ: go tool templ generate
  css:
    deps: [tools]
    cmd: bin/tailwindcss -i web/src/css/input.css -o web/static/css/output.css --minify
  generate:
    cmds:
      - task: templ
      - task: css
  build:
    deps: [generate]
    cmd: go build -ldflags "-X main.version={{.VERSION}}" -o bin/app ./cmd/server
  build-linux:
    deps: [generate]
    cmd: CGO_ENABLED=0 GOOS=linux GOARCH=$(go env GOARCH) go build -ldflags "-s -w -X main.version={{.VERSION}}" -o bin/app-linux ./cmd/server
  run:
    deps: [build]
    cmd: ./bin/app
  test:
    deps: [generate]
    cmd: go test ./...
  dev:
    deps: [tools]
    cmd: go tool air
  clean: rm -rf bin tmp web/static/css/output.css web/static/js/app.js
  docker:
    deps: [build-linux]
    cmd: docker build -f deploy/Dockerfile -t {{NAME}} .
  up:
    deps: [build-linux]
    cmd: "{{.COMPOSE}} up -d --build"
  down: "{{.COMPOSE}} down"
```
Here `{{...}}` is Task's Go template syntax, not a skill placeholder (except `{{VERSION}}`, `{{TAILWIND_VERSION}}` in `vars` and `{{NAME}}`).
npm: remove the Tailwind variables, `tools` becomes `dir: web/src` + `sources: [package.json]` + `cmd: npm install`, `css` uses the npm command (`dir: web/src`).
`generate` uses sequential `cmds`, not `deps`: with sqlc the order matters.

### [justfile variant]
```just
version := "{{VERSION}}"
tailwind_version := "{{TAILWIND_VERSION}}"
tailwind := "bin/tailwindcss"
tw_os := if os() == "macos" { "macos" } else { "linux" }
tw_arch := if arch() == "aarch64" { "arm64" } else { "x64" }
compose := "docker compose -f deploy/docker-compose.yml"

default: dev

tools:
    @test -x {{tailwind}} || (mkdir -p bin && curl -sSfLo {{tailwind}} https://github.com/tailwindlabs/tailwindcss/releases/download/{{tailwind_version}}/tailwindcss-{{tw_os}}-{{tw_arch}} && chmod +x {{tailwind}})

templ:
    go tool templ generate

css: tools
    {{tailwind}} -i web/src/css/input.css -o web/static/css/output.css --minify

generate: templ css

build: generate
    go build -ldflags "-X main.version={{version}}" -o bin/app ./cmd/server

build-linux: generate
    CGO_ENABLED=0 GOOS=linux GOARCH=$(go env GOARCH) go build -ldflags "-s -w -X main.version={{version}}" -o bin/app-linux ./cmd/server

run: build
    ./bin/app

test: generate
    go test ./...

dev: tools
    go tool air

clean:
    rm -rf bin tmp web/static/css/output.css web/static/js/app.js

docker: build-linux
    docker build -f deploy/Dockerfile -t {{NAME}} .

up: build-linux
    {{compose}} up -d --build

down:
    {{compose}} down
```
Here too `{{...}}` is just's interpolation, except `{{VERSION}}`, `{{TAILWIND_VERSION}}` and `{{NAME}}`.
### 5.1 Additions (same in every runner)

Order of `generate`: `sqlc`, `templ`, `css`, `js` (only the targets that exist). Make runs prerequisites left to right (no `-j`); Taskfile uses sequential `cmds`.

npm (webpack, Tailwind npm, npm JS libs), in `tools` next to the binary downloads:
```just
tools:
    @test -d web/src/node_modules || npm --prefix web/src install
```
```make
tools: web/src/node_modules

web/src/node_modules: web/src/package.json
	npm --prefix web/src install
	touch $@
```
```yaml
  tools:
    dir: web/src
    sources: [package.json]
    cmd: npm install
```
sqlc:
```just
sqlc:
    sqlc generate

generate: sqlc templ css
```
```make
sqlc:
	sqlc generate

generate: sqlc templ css
```
```yaml
  sqlc: sqlc generate
  generate:
    cmds:
      - task: sqlc
      - task: templ
      - task: css
```
js (webpack shown; esbuild / copy: `frontend.md` §3-§4):
```just
js: tools
    cd web/src && npx webpack --mode production

generate: templ css js
```
```make
js: tools
	cd web/src && npx webpack --mode production

generate: templ css js
```
```yaml
  js:
    deps: [tools]
    dir: web/src
    cmd: npx webpack --mode production
  generate:
    cmds:
      - task: templ
      - task: css
      - task: js
```
db (compose + DB server or Redis; services: `db` with a DB server, `redis` with `redis=yes`):
```just
db:
    {{compose}} up -d --wait db redis

dev: db tools
    go tool air
```
```make
db:
	$(COMPOSE) up -d --wait db redis

dev: db tools
	go tool air
```
```yaml
  db: "{{.COMPOSE}} up -d --wait db redis"
  dev:
    deps: [db, tools]
    cmd: go tool air
```
Make: add `sqlc`, `js`, `db` to `.PHONY`. With `static=hybrid` and air, `dev` stays `go tool air` (the `-tags dev` is in `.air.toml`).

Without compose remove `compose`/`up`/`down` from all variants; without Docker also `docker` (`build-linux` stays).

---

## 6. .air.toml
```toml
root = "."
tmp_dir = "tmp"

[build]
  pre_cmd = ["go tool templ generate", "<CSS command>"]
  cmd = "go build -ldflags \"-X main.version=dev\" -o ./tmp/main ./cmd/server"
  bin = "./tmp/main"
  include_ext = ["go", "templ", "css", "sql"]
  exclude_dir = ["tmp", "bin", "web/src/node_modules", "internal/store"]
  exclude_regex = ["_templ\\.go$", "output\\.css$"]
  delay = 200

[misc]
  clean_on_exit = true
```
`<CSS command>` is the one in §5: with standalone Tailwind `bin/tailwindcss -i web/src/css/input.css -o web/static/css/output.css --minify` (SCSS: `frontend.md` §2; plain CSS: nothing). With sqlc add `"sqlc generate"` at the start of `pre_cmd`. With TS/JS add the `js` command to `pre_cmd` and `"ts"`, `"js"`, `"scss"` to `include_ext`; exclude `web/static/js/app.js` with `exclude_regex` (`"web/static/js/app\\.js$"`).
With `static=hybrid`: `cmd = "go build -tags dev ..."`; all assets are read from disk, so after a CSS/JS change regenerating them is enough (e.g. `tailwindcss --watch` in a second terminal), no restart.
With `static=disk` no change: the server always reads from disk.
air is for local development only: the container runs the binary built by `build-linux` (§7).
Note: air as a `go tool` adds ~20 indirect dependencies to go.mod (hugo included). If the user minds: `go install github.com/air-verse/air@latest` and `air` instead of `go tool air`.

---

## 7. Docker (`deploy/`)

Docker builds nothing: generate (templ, sqlc, CSS, JS) and the Go build run on the host, then the image only receives the artifacts. The task runner's `docker` and `up` targets depend on `build-linux` (§5), so `just up` is enough. air is for local hot reload only, never in the container.

The build context is the project root: `docker build -f deploy/Dockerfile .`. `COPY`s are therefore relative to the root.

### deploy/Dockerfile
```dockerfile
FROM gcr.io/distroless/static-debian12
COPY bin/app-linux /app
EXPOSE 8080
ENTRYPOINT ["/app"]
```
`static=disk` and `static=hybrid` (assets read from disk) add before `EXPOSE`:
```dockerfile
COPY web/static /static
ENV STATIC_DIR=/static
```
`static=embed` and the API type: only the binary.
`bin/app-linux` is static (`CGO_ENABLED=0`, SQLite included: modernc is pure Go) for the host architecture (`GOARCH=$(go env GOARCH)`), the same as the local Docker daemon. For another architecture: `GOARCH=arm64` (or `amd64`) in `build-linux` and `docker build --platform linux/<arch>`.
distroless runs as root: the SQLite volume `/data` is writable. With `:nonroot`, `/data` must be pre-created owned by 65532.

### deploy/Dockerfile.dockerignore
With BuildKit (the default for `docker build` and compose) the ignore file next to the Dockerfile, named `<Dockerfile>.dockerignore`, replaces the root `.dockerignore`. Patterns stay relative to the context (the root). Whitelist: only what the Dockerfile copies gets into the context.
```
*
!bin/app-linux
!web/static
```
With `static=embed` and API: only `*` and `!bin/app-linux`. With `static=hybrid` exclude the embedded folders after `!web/static` (later lines win), e.g. `web/static/css`, `web/static/js`: they are already in the binary. Secrets (`.env`) stay out because of the `*`.

### deploy/docker-compose.yml
Without a DB:
```yaml
name: {{NAME}}
services:
  app:
    build:
      context: ..
      dockerfile: deploy/Dockerfile
    ports: ["8080:8080"]
    env_file: [{ path: ../.env, required: false }] # LOGIN_*, OAuth, LOG_*: from the root .env if present
    environment:
      PORT: "8080" # wins over the PORT in the local .env
```
- `env_file` with `required: false` (Compose ≥ 2.24): without `.env` the service starts anyway. It goes in every compose file (including those with a DB in `database-sql.md` / `database-nosql.md`); variables in `environment:` take precedence.
- `PORT: "8080"` in `environment:` is mandatory: without it, the `PORT` from the local `.env` gets into the container and no longer matches the `ports:` mapping.
- `name:` is mandatory: without it, the compose project name is the folder's (`deploy`), the same for every project, and containers and volumes collide.
- Relative paths (`context`, `env_file`, bind mounts) start from `deploy/`: `context: ..`; `dockerfile` is relative to the context. A root `env_file` is `../.env`.
- Commands: `docker compose -f deploy/docker-compose.yml ...` (the task runner's `up`/`down` targets). Don't add `--project-directory .`: it would move the base of relative paths and `context: ..` would leave the project.

With a DB: see `database-sql.md` (or `database-nosql.md`); the `build` block of `app` is always the one above.

---

## 8. .gitignore and .env.example

### .gitignore
```
bin/
tmp/
web/static/css/output.css
.env
logs/
```
(`logs/` also covers the files rotated by lumberjack, e.g. `app-2026-11-25T10-00-00.000.log.gz`.)
With npm add `web/src/node_modules/`. With SQLite add `*.db`, `*.db-shm`, `*.db-wal`. With standalone daisyUI `web/src/css/daisyui*.mjs`. With TS/JS `web/static/js/app.js`. Standalone SCSS: the binary is already in `bin/`.
The `*_templ.go` files, `internal/store/`, `web/components/`, `web/utils/` are committed: after a clone the `generate` target is enough (CSS and, with TS/JS, `app.js`).

### .env.example
```
PORT=8080
LOG_LEVEL=info
LOG_FORMAT=text
# LOG_FILE=logs/app.log
```
Plus `DATABASE_URL` (`MONGODB_URI` with MongoDB) with a DB, equal to the default DSN in main (same `{{DB_*}}` as compose), `COOKIE_SECURE=false` with sessions, `LOGIN_EMAIL`/`LOGIN_PASSWORD` with login, `STATIC_DIR=web/static` with `static=disk` or `hybrid`, OAuth variables (`oauth.md`).
The server uses it like this: `cp .env.example .env` (read by godotenv at startup, §3). `.env` is in `.gitignore` and outside the Docker context (whitelist, §7); in compose it arrives through the optional `env_file` (§7). In `.env` the DSNs point to `localhost`; in the container the ones in compose's `environment:` apply and take precedence.

---

## 9. Versions

Resolve them at generation time and pin them in the files:
```bash
curl -s https://registry.npmjs.org/htmx.org/latest | grep -o '"version":"[^"]*"'
curl -s https://registry.npmjs.org/alpinejs/latest | grep -o '"version":"[^"]*"'
curl -s https://api.github.com/repos/tailwindlabs/tailwindcss/releases/latest | grep -o '"tag_name": *"[^"]*"'
curl -s https://api.github.com/repos/saadeghi/daisyui/releases/latest | grep -o '"tag_name": *"[^"]*"'   # daisyUI
curl -s https://api.github.com/repos/sass/dart-sass/releases/latest | grep -o '"tag_name": *"[^"]*"'    # SCSS
curl -s 'https://go.dev/dl/?mode=json' | grep -o '"version": *"go[^"]*"' | head -1                     # go=latest
```
npm packages: `npm view <pkg> version`, except `typescript` with webpack: `npm view typescript@6 version` (TS 7 breaks ts-loader, `frontend.md` §5). HTMX: stay on major 2.x unless asked otherwise.
