# Template core go-goth

Placeholder (in tutti i reference):
- progetto: `{{MODULE}}` module path, `{{NAME}}` nome, `{{VERSION}}` versione app;
- `{{GO_VERSION}}`: la versione Go scelta, major.minor (locale da `go version`, oppure quella richiesta);
- versioni asset (SKILL.md §6): `{{HTMX_VERSION}}`, `{{ALPINE_VERSION}}`, `{{TAILWIND_VERSION}}` e `{{DAISYUI_VERSION}}` con la `v` (es. `v4.3.5`), `{{SASS_VERSION}}` senza `v`;
- npm (webpack): `{{TS_LOADER_VERSION}}`, `{{TYPESCRIPT_VERSION}}`, `{{WEBPACK_VERSION}}`, `{{WEBPACK_CLI_VERSION}}`.
Le sezioni marcate **[variante]** vanno scelte in base al questionario. DB, sessioni e UI estendono questi file: vedi `database-sql.md` (o `database-nosql.md`), `sessions.md`, `oauth.md`, `ui.md`.

Layout: frontend in `web/` (`web/views`, `web/static`, `web/src`, `web/scss`, `web/components`), backend in `internal/`, Docker in `deploy/`. Import Go: `{{MODULE}}/web/views`, `{{MODULE}}/web/static`.

## Indice
0. VERSION e /healthz
0.1 Logger (`internal/logger`)
1. web/static/ — embed / disk / hybrid, CSS, JS
2. web/views/ — templ
3. Handlers, main, CSRF
4. Test
5. Task runner (Makefile, Taskfile, justfile)
6. air
7. Docker (`deploy/`)
8. .gitignore, .env.example

---

## 0. VERSION e /healthz

File `VERSION` in radice, una riga: `{{VERSION}}`. È l'unica fonte: task runner, air e Dockerfile la leggono e la iniettano con `-ldflags "-X main.version=..."`.

In `cmd/server/main.go` (§3): `var version = "dev"`, loggata all'avvio (`listening`) ed esposta su `GET /healthz`. Con un DB `/healthz` fa anche il ping (timeout 2s): `{"status":"ok","version":"…","db":"ok"}`, oppure 503 con `"status":"degraded","db":"error"`. Senza DB: `{"status":"ok","version":"…"}`.

---

## 0.1 Logger (`internal/logger/logger.go`)

Sempre log a schermo; con `LOG_FILE` anche su file con rotazione (`go get gopkg.in/natefinch/lumberjack.v2`). Env: `LOG_LEVEL` (`debug` · `info` · `warn` · `error`, default `info`), `LOG_FORMAT` (`text` · `json`, default `text`), `LOG_FILE` (vuoto = solo schermo).
Con ogni variante `slog` resta il logger globale: il resto del codice (handlers, db, auth) usa `slog.Info/Error` e non cambia. zerolog, zap e charm restituiscono anche il logger nativo per chi lo vuole usare.

In main, come prima istruzione:
```go
	closeLog := logger.Setup() // zerolog/zap/charm: _, closeLog := logger.Setup()
	defer closeLog()
```
import `{{MODULE}}/internal/logger`. `os.Exit` salta il `defer`: va bene, lumberjack scrive senza buffer.

### [variante slog] (verificato)
```go
package logger

import (
	"io"
	"log/slog"
	"os"

	"gopkg.in/natefinch/lumberjack.v2"
)

// Setup configura slog come logger globale. Schermo sempre; con LOG_FILE anche file con rotazione.
// LOG_LEVEL: debug|info|warn|error (default info). LOG_FORMAT: text|json (default text).
func Setup() (close func() error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(os.Getenv("LOG_LEVEL"))); err != nil {
		level = slog.LevelInfo
	}
	var w io.Writer = os.Stdout
	close = func() error { return nil }
	if path := os.Getenv("LOG_FILE"); path != "" {
		f := &lumberjack.Logger{Filename: path, MaxSize: 100, MaxBackups: 5, MaxAge: 30, Compress: true} // MB, file, giorni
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
Schermo e file hanno lo stesso formato (`LOG_FORMAT`).

### [variante zerolog] (verificato)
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

// Setup crea il logger zerolog e lo collega a slog, così il resto del codice usa slog.
// Schermo sempre (leggibile con LOG_FORMAT=text, default); con LOG_FILE anche file JSON con rotazione.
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
`NoTimestamp: true` evita il campo `time` doppio (lo mette già `zl`). Il livello lo filtra zerolog.

### [variante zap] (verificato)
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

// Setup crea il logger zap e lo collega a slog, così il resto del codice usa slog.
// Schermo sempre (console con LOG_FORMAT=text, default); con LOG_FILE anche file JSON con rotazione.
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

### [variante charm] (verificato)
`go get github.com/charmbracelet/log`. Richiede Go ≥ 1.26 (`slog.NewMultiHandler`): con `go=` < 1.26 dillo e proponi un'altra variante.
```go
package logger

import (
	"log/slog"
	"os"
	"time"

	"github.com/charmbracelet/log"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Setup crea il logger charm e lo collega a slog, così il resto del codice usa slog.
// Schermo sempre (colorato con LOG_FORMAT=text, default); con LOG_FILE anche file JSON con rotazione.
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
`*log.Logger` di charm è già uno `slog.Handler`: niente bridge. I colori compaiono solo su terminale (in Docker e nei file no).

### [variante Other] logger scelto dall'utente
Stessa forma: `Setup()` legge le tre env, scrive su stdout + lumberjack con `LOG_FILE`, e collega slog con l'handler slog del logger se esiste (cercalo su pkg.go.dev). Se non esiste, dillo all'utente: o il codice generato usa il logger nativo al posto di `slog.*`, o si scrive un piccolo `slog.Handler`.

---

## 1. web/static/

### [variante static=embed] web/static/static.go
Vendored:
```go
package static

import "embed"

//go:embed css/output.css js
var FS embed.FS
```
CDN senza bundler: `//go:embed css/output.css`. CDN con TS/JS: `//go:embed css/output.css js` (`js` contiene `app.js` generato). CSS puro: `css` al posto di `css/output.css`.
Gli asset generati non esistono in un clone pulito: `go build` fallisce con `pattern ...: no matching files` finché non gira `generate`. Scrivilo nel README.

### [variante static=disk]
Niente `static.go`: il server legge `STATIC_DIR` (default `web/static`, relativo alla cartella da cui parte). Nelle route di §3 usa il file server di disco al posto di `static.FS`:
`http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static"))))`
e togli l'import di `{{MODULE}}/web/static`. Nel Dockerfile copia gli asset accanto al binario (§7). Viene servita tutta la cartella, sorgenti come `input.css` compresi: niente segreti in `web/static`.

### [variante static=hybrid] (verificato)
Embed nella build normale; con `-tags dev` (air) legge da disco, così le modifiche a CSS/JS non richiedono di ricompilare Go.
`web/static/static.go`:
```go
//go:build !dev

package static

import (
	"embed"
	"io/fs"
)

//go:embed css/output.css js
var embedded embed.FS

// FS: asset embedded nel binario (build normale).
var FS fs.FS = embedded
```
`web/static/static_dev.go`:
```go
//go:build dev

package static

import "os"

// FS: asset letti da disco con -tags dev (air), senza ricompilare per CSS/JS.
var FS = os.DirFS("web/static")
```
Pattern `//go:embed` come nella variante embed. Le route di §3 non cambiano (`http.FileServerFS` accetta `fs.FS`). air: §6.

### web/static/css/input.css
```css
@import "tailwindcss";
@source "../../views";
```
(`@source` è relativo al file CSS: `web/static/css` → `web/views`.)

### JS vendored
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
	<html lang="it">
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
Con TS/JS aggiungi dopo i due script `<script src="/static/js/app.js" defer></script>` (`frontend.md` §3; con JS libs npm è l'unico script).
**[variante CDN]** sostituisci i due `<script>` con:
```templ
			<script src="https://cdn.jsdelivr.net/npm/htmx.org@{{HTMX_VERSION}}/dist/htmx.min.js" defer></script>
			<script src="https://cdn.jsdelivr.net/npm/alpinejs@{{ALPINE_VERSION}}/dist/cdn.min.js" defer></script>
```

### web/views/home.templ
`HomeData` raccoglie tutto ciò che la home mostra, così la firma di `Home` non cambia con le scelte. Tieni i campi delle scelte fatte e togli le righe marcate delle altre.
```templ
package views

import "strconv" // [sessions]

type HomeData struct {
	Message  string // "Hello, world!": dal DB se c'è, altrimenti fisso
	Visits   int    // [sessions]
	LoggedIn bool   // [login]
}

templ Home(d HomeData) {
	@Layout("{{NAME}}") { // [!login]
	@Layout("{{NAME}}", d.LoggedIn) { // [login]
		<main class="mx-auto max-w-xl space-y-6 p-8">
			<h1 class="text-3xl font-bold">{ d.Message }</h1>
			<p>Visite in questa sessione: { strconv.Itoa(d.Visits) }</p> <!-- [sessions] -->
			<button hx-post="/clicked" hx-swap="outerHTML" class="rounded bg-blue-600 px-4 py-2 text-white hover:bg-blue-700">
				Prova HTMX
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
	<p class="font-medium text-blue-700">{ message } (risposta del server via HTMX)</p>
}
```
I marcatori `// [x]` e `<!-- [x] -->` servono solo a chi genera: non restano nei file. `[!x]` = solo se `x` **non** è scelto.
Usa `x-on:click`, non `@click`: in templ `@` introduce una chiamata a componente.
Con login `Layout` riceve anche `loggedIn` (navbar, `sessions.md` §4). Con daisyUI/shadcn-templ cambiano le classi/componenti: vedi `ui.md`.

---

## 3. Handlers, main, CSRF

`http.NewCrossOriginProtection()` (Go 1.25) è sempre incluso, come handler più esterno: rifiuta con 403 le richieste non-safe (POST, PUT, DELETE…) cross-origin in base a `Sec-Fetch-Site`/`Origin`. Le GET passano.

Questa è l'**unica** versione di `handlers.go` e `main.go`, per tutti i tipi e le scelte. Tieni le righe e i blocchi delle scelte fatte e togli quelli marcati per le altre. Marcatori:
- `[web]` / `[api]`: tipo di progetto;
- `[db]`: qualsiasi DB; `[sql]`: DB SQL; `[sqlc]` / `[database/sql]`: accesso SQL; `[mongo]`, `[redis]`;
- `[sessions]` (anche con login), `[login]`, `[oauth]`;
- `[embed]`: static embed o hybrid; `[disk]`: static da disco.

I blocchi propri di ogni scelta (`auth.go`, `oauth.go`, `db.go`, store) stanno nei rispettivi reference. Gli handler di login e OAuth si aggiungono in fondo a `handlers.go` (`sessions.md` §4, `oauth.md` §6).

`Handler` non conosce il DB: riceve `hello`, la funzione che produce il messaggio della demo. Così test e handler non cambiano con il motore scelto.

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

// Hello produce il messaggio della demo: query di prova sul DB, oppure testo fisso senza DB (main.go).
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
		http.Error(w, "database non raggiungibile", http.StatusServiceUnavailable)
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

### cmd/server/main.go (verificato)
`go get github.com/joho/godotenv`. `godotenv.Load()` legge `.env` se c'è e non sovrascrive le variabili già nell'ambiente (in Docker valgono `environment:` ed `env_file`). Un `.env` assente non è un errore; uno malformato sì.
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

	"github.com/alexedwards/scs/v2" // [sessions] (+ import dello store, sessions.md §2)
	"github.com/joho/godotenv"

	"{{MODULE}}/internal/auth"  // [login]
	"{{MODULE}}/internal/cache" // [redis]
	"{{MODULE}}/internal/db"    // [db]
	"{{MODULE}}/internal/handlers"
	"{{MODULE}}/internal/logger"
	"{{MODULE}}/internal/store" // [sqlc]
	"{{MODULE}}/web/static"     // [embed]
)

var version = "dev" // sovrascritta da -ldflags "-X main.version=..."

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("env", "err", err)
		os.Exit(1)
	}
	closeLog := logger.Setup() // zerolog/zap/charm: _, closeLog := logger.Setup()
	defer closeLog()
	ctx := context.Background() // [db]
	addr := ":" + getenv("PORT", "8080")

	// senza DB: messaggio fisso e /healthz senza ping
	hello := func(context.Context) (string, error) { return "Hello, world!", nil }
	var ping func(context.Context) error

	// [sql] DSN default: database-sql.md
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "<DSN default>"))
	if err != nil {
		slog.Error("db", "err", err)
		os.Exit(1)
	}
	defer conn.Close()
	ping = conn.PingContext
	hello = store.New(conn).Hello // [sqlc]
	hello = db.Hello(conn)        // [database/sql]

	// [mongo]
	client, mdb, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://localhost:27017"), "{{NAME}}")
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
	sm.Store = postgresstore.New(conn) // store secondo DB/Redis: sessions.md §2 (memstore: nessuna riga)
	sm.Lifetime = 24 * time.Hour
	sm.Cookie.Secure = os.Getenv("COOKIE_SECURE") == "true" // true in produzione (HTTPS)

	a := auth.New(sm) // [login]
	// [oauth] Mongo: auth.MongoUsers{Users: mdb.Collection("users"), Identities: mdb.Collection("identities")}
	users := auth.SQLUsers{DB: conn}
	a.WithOAuth(users, users, auth.LoadProviders(ctx, sm, getenv("OAUTH_REDIRECT_BASE", "http://localhost:8080")))

	h := handlers.New(hello, sm, a) // [login]
	h := handlers.New(hello, sm) // [sessions][!login]
	h := handlers.New(hello) // [!sessions]

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(ping))
	mux.HandleFunc("GET /{$}", h.Home)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.FS)))                     // [web][embed]
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static"))))) // [web][disk]
	mux.HandleFunc("POST /clicked", h.Clicked)                                                                  // [web]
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
	// CrossOriginProtection, sempre il più esterno: blocca POST/PUT/DELETE cross-origin (CSRF) via Sec-Fetch-Site/Origin.
	handler = http.NewCrossOriginProtection().Handler(handler)

	slog.Info("listening", "addr", addr, "version", version)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

// healthz riporta versione e, con un DB, l'esito del ping (503 se fallisce).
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
- Le due righe "senza DB" restano sempre: sono il default che il blocco del DB sovrascrive (`ping` nil → `/healthz` senza `db`). Con un DB puoi anche fonderle (`hello := store.New(conn).Hello`).
- Lo store delle sessioni ha bisogno del suo import (`github.com/alexedwards/scs/postgresstore`, `sqlite3store`, `mysqlstore`, `goredisstore`: tabella di `sessions.md`).
- Lancia `gofmt -w .` dopo aver tolto i marcatori (allineamento dei commenti).
- Con Redis e un DB, lo store delle sessioni è Redis (`goredisstore.New(rdb)`).
- `mdb` serve solo a OAuth con Mongo o a un `MongoStore` (sessions.md §2): altrimenti `client, _, err :=`.
- Route protette: `mux.Handle("GET /x", a.RequireAuth(http.HandlerFunc(h.X)))`.

---

## 4. Test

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

// serve costruisce l'Handler con la hello data ed esegue una richiesta, dietro le sessioni se ci sono.
func serve(hello handlers.Hello, fn route, method, path string) *httptest.ResponseRecorder {
	sm := scs.New() // [sessions] memstore: basta per i test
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

// Un DB irraggiungibile non deve dare 200.
func TestHelloError(t *testing.T) {
	down := func(context.Context) (string, error) { return "", errors.New("down") }
	if rec := serve(down, (*handlers.Handler).Home, "GET", "/"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET / con DB giù = %d, want 503", rec.Code)
	}
}
```
Con sessioni gli handler passano da `sm.LoadAndSave` (senza, `GetInt` va in panic: "no session data in context"). Il test del login demo è in `sessions.md` §5.

---

## 5. Task runner

Comando CSS:
- Standalone: `bin/tailwindcss -i web/static/css/input.css -o web/static/css/output.css --minify`
- npm: `npx @tailwindcss/cli -i web/static/css/input.css -o web/static/css/output.css --minify`

Ogni variante ha: `tools`, `templ`, `css`, `generate`, `build`, `run`, `test`, `dev`.
- `build` passa sempre `-ldflags "-X main.version=<contenuto di VERSION>"`.
- Con TS/JS: target `js` in `generate` (comando in `frontend.md`). SCSS / CSS puro: `css` cambia o sparisce (`frontend.md`).
- Senza air: `dev` = `run` (con `static=hybrid`: `go run -tags dev ...`).
- Con sqlc: target `sqlc` (`sqlc generate`) in testa a `generate`.
- npm: `tools` = `test -d node_modules || npm install` (Taskfile: `sources: [package.json]`), niente download del binario. `package.json` per Tailwind npm senza webpack (verificato):
  ```json
  { "private": true, "devDependencies": { "tailwindcss": "{{TAILWIND_VERSION senza v}}", "@tailwindcss/cli": "{{TAILWIND_VERSION senza v}}" } }
  ```
  Con webpack unisci queste devDependencies a quelle di `frontend.md` §5. Il comando CSS (`npx @tailwindcss/cli ...`) va anche nel `pre_cmd` di air.
- Senza nessun tool da scaricare (CSS puro + esbuild/nessun bundler): niente target `tools`; `dev:` senza dipendenze (`go tool air`, o senza air `dev: run`).
- daisyUI standalone: `tools` scarica anche i file `.mjs` (vedi `ui.md`).
- Con compose: target `up` (`docker compose -f deploy/docker-compose.yml up -d --build`) e `down` (`docker compose -f deploy/docker-compose.yml down`). Solo Dockerfile: target `docker` (`docker build -f deploy/Dockerfile -t {{NAME}} .`).

### [variante Makefile] (verificato)
```make
VERSION := $(shell cat VERSION)
TAILWIND_VERSION := {{TAILWIND_VERSION}}
TAILWIND := bin/tailwindcss
TW_OS := $(if $(filter Darwin,$(shell uname -s)),macos,linux)
TW_ARCH := $(if $(filter arm64 aarch64,$(shell uname -m)),arm64,x64)
COMPOSE := docker compose -f deploy/docker-compose.yml

.PHONY: tools generate templ css build run test dev up down

tools: $(TAILWIND)

$(TAILWIND):
	mkdir -p bin
	curl -sSfLo $@ https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-$(TW_OS)-$(TW_ARCH)
	chmod +x $@

generate: templ css

templ:
	go tool templ generate

css: $(TAILWIND)
	$(TAILWIND) -i web/static/css/input.css -o web/static/css/output.css --minify

build: generate
	go build -ldflags "-X main.version=$(VERSION)" -o bin/app ./cmd/server

run: build
	./bin/app

test: generate
	go test ./...

dev: tools
	go tool air

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down
```

### [variante Taskfile.yml] (verificato con npm)
```yaml
version: "3"

vars:
  VERSION:
    sh: cat VERSION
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
    cmd: bin/tailwindcss -i web/static/css/input.css -o web/static/css/output.css --minify
  generate:
    cmds:
      - task: templ
      - task: css
  build:
    deps: [generate]
    cmd: go build -ldflags "-X main.version={{.VERSION}}" -o bin/app ./cmd/server
  run:
    deps: [build]
    cmd: ./bin/app
  test:
    deps: [generate]
    cmd: go test ./...
  dev:
    deps: [tools]
    cmd: go tool air
  up: "{{.COMPOSE}} up -d --build"
  down: "{{.COMPOSE}} down"
```
Qui `{{...}}` è sintassi Go template di Task, non un placeholder della skill (tranne `{{TAILWIND_VERSION}}` in `vars`).
npm: togli le variabili Tailwind, `tools` diventa `sources: [package.json]` + `cmd: npm install`, `css` usa il comando npm.
`generate` usa `cmds` in sequenza, non `deps`: con sqlc l'ordine conta.

### [variante justfile] (verificato)
```just
version := trim(read("VERSION"))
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
    {{tailwind}} -i web/static/css/input.css -o web/static/css/output.css --minify

generate: templ css

build: generate
    go build -ldflags "-X main.version={{version}}" -o bin/app ./cmd/server

run: build
    ./bin/app

test: generate
    go test ./...

dev: tools
    go tool air

up:
    {{compose}} up -d --build

down:
    {{compose}} down
```
Anche qui `{{...}}` è interpolazione di just, tranne `{{TAILWIND_VERSION}}`.
Ricette da aggiungere secondo le scelte (verificato; stesso schema in Makefile e Taskfile):
```just
tools:   # con npm (webpack, Tailwind npm, JS libs npm), in aggiunta alla riga Tailwind
    @test -d node_modules || npm install

sqlc:    # con sqlc
    sqlc generate

js: tools    # con TS/JS: comando di frontend.md §3-§5
    npx webpack --mode production

generate: sqlc templ css js    # solo i target presenti, in quest'ordine
```
Senza compose togli `compose`/`up`/`down` da tutte le varianti.

---

## 6. .air.toml
```toml
root = "."
tmp_dir = "tmp"

[build]
  pre_cmd = ["go tool templ generate", "<comando CSS>"]
  cmd = "go build -ldflags \"-X main.version=$(cat VERSION)-dev\" -o ./tmp/main ./cmd/server"
  bin = "./tmp/main"
  include_ext = ["go", "templ", "css", "sql"]
  exclude_dir = ["tmp", "bin", "node_modules", "internal/store"]
  exclude_regex = ["_templ\\.go$", "output\\.css$"]
  delay = 200

[misc]
  clean_on_exit = true
```
`<comando CSS>` è quello di §5: con Tailwind standalone `bin/tailwindcss -i web/static/css/input.css -o web/static/css/output.css --minify` (SCSS: `frontend.md` §7; CSS puro: niente). Con sqlc aggiungi `"sqlc generate"` in testa a `pre_cmd`. Con TS/JS aggiungi il comando `js` a `pre_cmd` e `"ts"`, `"js"`, `"scss"` a `include_ext`; escludi `web/static/js/app.js` con `exclude_regex` (`"web/static/js/app\\.js$"`).
Con `static=hybrid`: `cmd = "go build -tags dev ..."`; gli asset si leggono da disco, quindi dopo un cambio CSS/JS basta rigenerarli (es. `tailwindcss --watch` in un secondo terminale) senza riavviare.
Con `static=disk` nessun cambio: il server legge sempre da disco.
Nota: air come `go tool` aggiunge ~20 dipendenze indirette a go.mod (hugo incluso). Se all'utente dà fastidio: `go install github.com/air-verse/air@latest` e `air` al posto di `go tool air`.

---

## 7. Docker (`deploy/`)

Verificato in compose con i preset minimal (hybrid), standard (webpack + PostgreSQL) e api, e con `static=disk` via `docker build`.

Il contesto di build è sempre la radice del progetto: `docker build -f deploy/Dockerfile .`. I `COPY` sono quindi relativi alla radice.

### deploy/Dockerfile [Tailwind standalone]
```dockerfile
FROM golang:{{GO_VERSION}}-bookworm AS build
WORKDIR /src
ARG TAILWIND_VERSION={{TAILWIND_VERSION}}
ARG TARGETARCH
RUN curl -sSfLo /usr/local/bin/tailwindcss \
      "https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND_VERSION}/tailwindcss-linux-$([ "$TARGETARCH" = arm64 ] && echo arm64 || echo x64)" \
    && chmod +x /usr/local/bin/tailwindcss
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go tool templ generate \
    && tailwindcss -i web/static/css/input.css -o web/static/css/output.css --minify \
    && CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=$(cat VERSION)" -o /app ./cmd/server

FROM gcr.io/distroless/static-debian12
COPY --from=build /app /app
EXPOSE 8080
ENTRYPOINT ["/app"]
```
Immagine bookworm (glibc) perché il binario Tailwind `linux-x64` non gira su Alpine/musl.
Con esbuild aggiungi `&& go tool esbuild ...` (comando `js` di `frontend.md`) nello stesso `RUN`, prima di `go build`.
`static=disk`: nello stage finale aggiungi
```dockerfile
COPY --from=build /src/web/static /static
ENV STATIC_DIR=/static
```
`static=hybrid`: niente da cambiare (la build senza `-tags dev` usa embed).
distroless gira come root: il volume SQLite `/data` è scrivibile. Con `:nonroot` va pre-creata `/data` con owner 65532 (es. `COPY --chown=65532:65532` di una dir vuota dallo stage build).
daisyUI standalone: i `.mjs` sono in `.gitignore`, quindi scaricali nel Dockerfile prima della build CSS (stessi URL di `ui.md`).

### deploy/Dockerfile [Tailwind npm]
Aggiungi uno stage prima di `build` e togli il download del binario:
```dockerfile
FROM node:lts-slim AS css
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY web/views ./web/views
COPY web/static/css ./web/static/css
# shadcn-templ: anche COPY web/components ./web/components
RUN npx @tailwindcss/cli -i web/static/css/input.css -o web/static/css/output.css --minify
```
e nello stage `build`, dopo `COPY . .`: `COPY --from=css /src/web/static/css/output.css web/static/css/output.css`.

sqlc: il codice in `internal/store` è committato, Docker non deve rigenerarlo.

### deploy/Dockerfile.dockerignore
Con BuildKit (default di `docker build` e compose) il file ignore accanto al Dockerfile, chiamato `<Dockerfile>.dockerignore`, sostituisce `.dockerignore` della radice. I pattern restano relativi al contesto (la radice).
```
bin/
tmp/
node_modules/
*.db
logs/
.git
.env
web/static/css/output.css
web/static/js/app.js
```
Gli asset generati vanno esclusi: altrimenti `COPY . .` copia quelli locali e nasconde uno stage Docker mancante (in un clone pulito `/static/js/app.js` darebbe 404).

### deploy/docker-compose.yml
Senza DB:
```yaml
name: {{NAME}}
services:
  app:
    build:
      context: ..
      dockerfile: deploy/Dockerfile
    ports: ["8080:8080"]
    env_file: [{ path: ../.env, required: false }] # LOGIN_*, OAuth, LOG_*: dalla .env della radice se c'è
    environment:
      PORT: "8080" # vince sul PORT della .env locale
```
- `env_file` con `required: false` (Compose ≥ 2.24): senza `.env` il servizio parte lo stesso. Va messo in ogni compose (anche quelli con DB di `database-sql.md` / `database-nosql.md`); le variabili in `environment:` hanno la precedenza.
- `PORT: "8080"` in `environment:` è obbligatorio (verificato): senza, il `PORT` della `.env` locale entra nel container e non corrisponde più alla mappatura `ports:`.
- `name:` è obbligatorio: senza, il nome del progetto compose è quello della cartella (`deploy`), uguale per tutti i progetti, e container e volumi collidono.
- I path relativi (`context`, `env_file`, bind mount) partono da `deploy/`: `context: ..`; `dockerfile` è relativo al contesto. Un `env_file` della radice è `../.env`.
- Comandi: `docker compose -f deploy/docker-compose.yml ...` (target `up`/`down` del task runner). Non aggiungere `--project-directory .`: sposterebbe la base dei path relativi e `context: ..` uscirebbe dal progetto.

Con DB: vedi `database-sql.md` (o `database-nosql.md`); il blocco `build` di `app` è sempre quello sopra.

---

## 8. .gitignore e .env.example

### .gitignore
```
bin/
tmp/
node_modules/
web/static/css/output.css
.env
logs/
```
(`logs/` copre anche i file ruotati da lumberjack, es. `app-2026-11-25T10-00-00.000.log.gz`.)
Con SQLite aggiungi `*.db`, `*.db-shm`, `*.db-wal`. Con daisyUI standalone `web/static/css/daisyui*.mjs`. Con TS/JS `web/static/js/app.js`. SCSS standalone: il binario sta già in `bin/`.
I file `*_templ.go`, `internal/store/`, `web/components/`, `web/utils/` si committano: dopo un clone basta il target `generate` (CSS e, con TS/JS, `app.js`).

### .env.example
```
PORT=8080
LOG_LEVEL=info
LOG_FORMAT=text
# LOG_FILE=logs/app.log
```
Più `DATABASE_URL` con DB, `COOKIE_SECURE=false` con sessioni, `LOGIN_EMAIL`/`LOGIN_PASSWORD` con login, `STATIC_DIR=web/static` con `static=disk`, variabili OAuth (`oauth.md`).
Il server la usa così: `cp .env.example .env` (letta da godotenv all'avvio, §3). `.env` è in `.gitignore` e in `Dockerfile.dockerignore`; in compose arriva con l'`env_file` opzionale (§7). In `.env` i DSN puntano a `localhost`; nel container valgono quelli di `environment:` in compose, che hanno la precedenza.
