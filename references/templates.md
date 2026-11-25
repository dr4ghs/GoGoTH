# Template core go-goth

Placeholder: `{{MODULE}}` module path, `{{NAME}}` nome progetto, `{{HTMX_VERSION}}`, `{{ALPINE_VERSION}}`, `{{TAILWIND_VERSION}}` (con la `v`, es. `v4.3.5`), `{{GO_VERSION}}` (major.minor da `go version`).
Le sezioni marcate **[variante]** vanno scelte in base al questionario. DB, sessioni e UI estendono questi file: vedi `database-sql.md` (o `database-nosql.md`), `sessions.md`, `oauth.md`, `ui.md`.

Layout: frontend in `web/` (`web/views`, `web/static`, `web/src`, `web/scss`, `web/components`), backend in `internal/`, Docker in `deploy/`. Import Go: `{{MODULE}}/web/views`, `{{MODULE}}/web/static`.

## Indice
0. VERSION e /healthz
0.1 Logger (`internal/logger`)
1. web/static/ — embed / disk / hybrid, CSS, JS
2. web/views/ — templ
3. Handlers, main (per router), CSRF
4. Test
5. Task runner (Makefile, Taskfile, justfile)
6. air
7. Docker (`deploy/`)
8. .gitignore, .env.example

---

## 0. VERSION e /healthz

File `VERSION` in radice, una riga: `{{VERSION}}`. È l'unica fonte: task runner, air e Dockerfile la leggono e la iniettano con `-ldflags "-X main.version=..."`.

In `cmd/server/main.go`, per ogni router:
```go
var version = "dev" // sovrascritta da -ldflags "-X main.version=..."
```
e all'avvio `slog.Info("listening", "addr", addr, "version", version)`.

Route `/healthz`: funzione `healthz` definita in `main.go` accanto a `getenv` (non serve altro stato):
Registrala nello stesso router, prima delle altre route.
- stdlib: `mux.HandleFunc("GET /healthz", healthz)`; chi: `r.Get("/healthz", healthz)`; echo: `e.GET("/healthz", echo.WrapHandler(http.HandlerFunc(healthz)))`
```go
func healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": version})
}
```
(import `encoding/json`.)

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

echo: `middleware.Logger()` scrive con il suo formato su stdout, non passa da `internal/logger`.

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
- stdlib / chi: `http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static"))))`
- echo: `e.Static("/static", getenv("STATIC_DIR", "web/static"))`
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
Pattern `//go:embed` come nella variante embed. Le route di §3 non cambiano (`http.FileServerFS` ed `e.StaticFS` accettano `fs.FS`). air: §6.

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
**[variante CDN]** sostituisci i due `<script>` con:
```templ
			<script src="https://cdn.jsdelivr.net/npm/htmx.org@{{HTMX_VERSION}}/dist/htmx.min.js" defer></script>
			<script src="https://cdn.jsdelivr.net/npm/alpinejs@{{ALPINE_VERSION}}/dist/cdn.min.js" defer></script>
```

### web/views/home.templ
```templ
package views

templ Home() {
	@Layout("{{NAME}}") {
		<main class="mx-auto max-w-xl space-y-6 p-8">
			<h1 class="text-3xl font-bold">{{NAME}}</h1>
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

templ Clicked() {
	<p class="font-medium text-blue-700">Risposta dal server via HTMX.</p>
}
```
Usa `x-on:click`, non `@click`: in templ `@` introduce una chiamata a componente.
Con sessioni `Home` riceve le visite, con login anche `Layout` cambia: vedi `sessions.md`. Con daisyUI/shadcn-templ cambiano le classi/componenti: vedi `ui.md`.

---

## 3. Handlers, main, CSRF

`http.NewCrossOriginProtection()` (Go 1.25) è sempre incluso, come handler più esterno: rifiuta con 403 le richieste non-safe (POST, PUT, DELETE…) cross-origin in base a `Sec-Fetch-Site`/`Origin`. Le GET passano.

Con DB `Handler` riceve `*sql.DB` (`database-sql.md` (o `database-nosql.md`)), con sessioni anche `*scs.SessionManager` (`sessions.md`).

### [variante stdlib / chi] internal/handlers/handlers.go
```go
package handlers

import (
	"log/slog"
	"net/http"

	"github.com/a-h/templ"

	"{{MODULE}}/web/views"
)

type Handler struct{}

func New() *Handler { return &Handler{} }

func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	render(w, r, views.Home())
}

func (h *Handler) Clicked(w http.ResponseWriter, r *http.Request) {
	render(w, r, views.Clicked())
}

func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("render", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
```

### [variante stdlib] cmd/server/main.go
```go
package main

import (
	"log/slog"
	"net/http"
	"os"

	"{{MODULE}}/internal/handlers"
	"{{MODULE}}/internal/logger"
	"{{MODULE}}/web/static"
)

func main() {
	closeLog := logger.Setup() // zerolog/zap/charm: _, closeLog := logger.Setup()
	defer closeLog()

	addr := ":" + getenv("PORT", "8080")
	h := handlers.New()

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.FS))) // static=disk: §1
	mux.HandleFunc("GET /{$}", h.Home)
	mux.HandleFunc("POST /clicked", h.Clicked)

	// CrossOriginProtection: blocca POST/PUT/DELETE cross-origin (CSRF) via Sec-Fetch-Site/Origin.
	handler := http.NewCrossOriginProtection().Handler(mux)

	slog.Info("listening", "addr", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
```

### [variante chi] cmd/server/main.go
`go get github.com/go-chi/chi/v5`. Come stdlib, ma:
```go
	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServerFS(static.FS)))
	r.Get("/", h.Home)
	r.Post("/clicked", h.Clicked)

	handler := http.NewCrossOriginProtection().Handler(r)
	// ... http.ListenAndServe(addr, handler)
```
import `github.com/go-chi/chi/v5` e `github.com/go-chi/chi/v5/middleware`. Route protette: `r.With(mw).Get(...)`.

### [variante echo] internal/handlers/handlers.go
`go get github.com/labstack/echo/v4`.
```go
package handlers

import (
	"github.com/a-h/templ"
	"github.com/labstack/echo/v4"

	"{{MODULE}}/web/views"
)

type Handler struct{}

func New() *Handler { return &Handler{} }

func (h *Handler) Home(c echo.Context) error    { return render(c, views.Home()) }
func (h *Handler) Clicked(c echo.Context) error { return render(c, views.Clicked()) }

func render(c echo.Context, cmp templ.Component) error {
	c.Response().Header().Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
	return cmp.Render(c.Request().Context(), c.Response())
}
```

### [variante echo] cmd/server/main.go
```go
package main

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"{{MODULE}}/internal/handlers"
	"{{MODULE}}/internal/logger"
	"{{MODULE}}/web/static"
)

func main() {
	closeLog := logger.Setup() // zerolog/zap/charm: _, closeLog := logger.Setup()
	defer closeLog()

	addr := ":" + getenv("PORT", "8080")
	h := handlers.New()

	e := echo.New()
	e.HideBanner = true
	// CrossOriginProtection: blocca POST/PUT/DELETE cross-origin (CSRF) via Sec-Fetch-Site/Origin.
	e.Use(echo.WrapMiddleware(http.NewCrossOriginProtection().Handler))
	e.Use(middleware.Logger(), middleware.Recover())
	e.StaticFS("/static", static.FS) // static=disk: §1
	e.GET("/", h.Home)
	e.POST("/clicked", h.Clicked)

	e.Logger.Fatal(e.Start(addr))
}

// getenv come nella variante stdlib
```

---

## 4. Test

### [variante stdlib / chi] internal/handlers/handlers_test.go
```go
package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"{{MODULE}}/internal/handlers"
)

func TestRoutes(t *testing.T) {
	h := handlers.New()
	for _, tc := range []struct {
		method, path, want string
		fn                 http.HandlerFunc
	}{
		{"GET", "/", "hx-post=\"/clicked\"", h.Home},
		{"POST", "/clicked", "HTMX", h.Clicked},
	} {
		rec := httptest.NewRecorder()
		tc.fn(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s %s = %d, body: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}
```

### [variante echo] internal/handlers/handlers_test.go
```go
package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"{{MODULE}}/internal/handlers"
)

func TestRoutes(t *testing.T) {
	h := handlers.New()
	e := echo.New()
	e.GET("/", h.Home)
	e.POST("/clicked", h.Clicked)

	for _, tc := range []struct{ method, path, want string }{
		{"GET", "/", "hx-post=\"/clicked\""},
		{"POST", "/clicked", "HTMX"},
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s %s = %d, body: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}
```
Con sessioni ogni handler va avvolto in `sm.LoadAndSave(tc.fn).ServeHTTP(...)` (senza, `GetInt` va in panic: "no session data in context"); costruzione: `handlers.New(nil, sm)` con sessioni, `handlers.New(nil, sm, a)` con login (vedi `sessions.md` §5).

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
- npm: `tools` = `npm install`, niente download del binario.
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
Con sqlc aggiungi `"sqlc generate"` in testa a `pre_cmd`. Con TS/JS aggiungi il comando `js` a `pre_cmd` e `"ts"`, `"js"`, `"scss"` a `include_ext`; escludi `web/static/js/app.js` con `exclude_regex` (`"web/static/js/app\\.js$"`).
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
```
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
I file `*_templ.go`, `internal/store/`, `web/components/`, `web/utils/` si committano: dopo un clone basta generare il CSS.

### .env.example
```
PORT=8080
LOG_LEVEL=info
LOG_FORMAT=text
# LOG_FILE=logs/app.log
```
Più `DATABASE_URL` con DB, `COOKIE_SECURE=false` con sessioni, `STATIC_DIR=web/static` con `static=disk`, variabili OAuth (`oauth.md`).
