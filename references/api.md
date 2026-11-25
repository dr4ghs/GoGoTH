# Progetto API JSON go-goth (`type=api`)

Niente templ, HTMX, Alpine, CSS, `web/`. Restano: `net/http` ServeMux, logger, DB, sqlc, migrazioni, Redis, CSRF (`CrossOriginProtection` protegge anche le API chiamate da browser con cookie), `VERSION`/`/healthz`, test, task runner, air, Docker in `deploy/`.

## Struttura
```
<nome>/
├── VERSION
├── cmd/server/main.go
├── internal/handlers/handlers.go, json.go, handlers_test.go
├── internal/logger/logger.go
├── internal/db/ (+ internal/store/ con sqlc)
├── deploy/Dockerfile, deploy/Dockerfile.dockerignore, deploy/docker-compose.yml
├── justfile | Makefile | Taskfile.yml, .air.toml, sqlc.yaml
├── .env.example, .gitignore, README.md
```
Handler in `internal/handlers`; `api/` solo se si aggiunge una spec OpenAPI (es. `api/openapi.yaml`).
Logger: `templates.md` §0.1, `logger.Setup()` come prima istruzione di main.
Setup (SKILL.md §8): niente templ (`go get -tool` solo air), niente passi frontend né target `tools`/`css`/`js`. (Verificato: preset `api` con PostgreSQL + sqlc + golang-migrate + compose.)

justfile (Makefile/Taskfile: stessi target):
```just
version := trim(read("VERSION"))

default: dev

generate:
    sqlc generate

build: generate
    go build -ldflags "-X main.version={{version}}" -o bin/app ./cmd/server

run: build
    ./bin/app

test: generate
    go test ./...

dev:
    go tool air

up:
    docker compose -f deploy/docker-compose.yml up -d --build

down:
    docker compose -f deploy/docker-compose.yml down
```
Senza sqlc `generate` sparisce. Senza compose spariscono `up`/`down`. `.air.toml` (verificato):
```toml
root = "."
tmp_dir = "tmp"

[build]
  pre_cmd = ["sqlc generate"]
  cmd = "go build -ldflags \"-X main.version=$(cat VERSION)-dev\" -o ./tmp/main ./cmd/server"
  bin = "./tmp/main"
  include_ext = ["go", "sql"]
  exclude_dir = ["tmp", "bin", "internal/store"]
  delay = 200

[misc]
  clean_on_exit = true
```
Senza sqlc togli `pre_cmd`. In `Dockerfile.dockerignore` le righe di `web/static/...` non servono.

`deploy/Dockerfile`: lo stesso di `templates.md` §7 (stesso `Dockerfile.dockerignore` e compose con `name:` e `context: ..`) senza download di Tailwind, senza `templ generate` né build CSS; resta `CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=$(cat VERSION)"`. Il codice sqlc è committato.

## internal/handlers/json.go
```go
package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("encode", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeJSON limita il body a 1 MiB e rifiuta campi sconosciuti.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
```

## internal/handlers/handlers.go (stdlib, PostgreSQL + sqlc)
```go
package handlers

import (
	"log/slog"
	"net/http"
	"strings"

	"{{MODULE}}/internal/store"
)

type Handler struct{ q *store.Queries }

func New(q *store.Queries) *Handler { return &Handler{q: q} }

func (h *Handler) ListNotes(w http.ResponseWriter, r *http.Request) {
	notes, err := h.q.ListNotes(r.Context())
	if err != nil {
		slog.Error("list notes", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if notes == nil {
		notes = []store.Note{} // [] e non null
	}
	writeJSON(w, http.StatusOK, notes)
}

func (h *Handler) CreateNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(in.Body) == "" {
		writeError(w, http.StatusUnprocessableEntity, "body is required")
		return
	}
	note, err := h.q.CreateNote(r.Context(), in.Body)
	if err != nil {
		slog.Error("create note", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusCreated, note)
}
```
Per avere JSON in snake_case dai modelli sqlc, in `sqlc.yaml` sotto `go:` aggiungi `emit_json_tags: true` e `json_tags_case_style: "snake"`.
MySQL: `CreateNote` è `:execlastid`, poi `GetNote` per rispondere col record. Senza sqlc: query `database/sql` dirette.

## Route (stdlib)
```go
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /api/notes", h.ListNotes)
	mux.HandleFunc("POST /api/notes", h.CreateNote)
	handler := http.NewCrossOriginProtection().Handler(mux)
```
In main: `h := handlers.New(store.New(conn))`. `healthz` e `version` come in `templates.md` §0.
Rotte sconosciute: il 404 testuale di `ServeMux` va bene per partire.

## Test
`internal/handlers/handlers_test.go`: senza DB, prova la validazione:
```go
func TestCreateNoteValidation(t *testing.T) {
	h := handlers.New(nil) // non arriva al DB
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{`, http.StatusBadRequest},
		{`{"body":"  "}`, http.StatusUnprocessableEntity},
		{`{"extra":1}`, http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		h.CreateNote(rec, httptest.NewRequest("POST", "/api/notes", strings.NewReader(tc.body)))
		if rec.Code != tc.want {
			t.Errorf("body %s = %d, want %d", tc.body, rec.Code, tc.want)
		}
	}
}
```
Con un DB disponibile (`DATABASE_URL` in env), aggiungi un test di integrazione con `t.Skip` se manca.

## Smoke test
- `GET /healthz` → 200 con la versione
- `GET /api/notes` → 200 `[]`
- `POST /api/notes` con `{"body":"ciao"}` e `Content-Type: application/json` → 201, poi `GET` la include
- `POST /api/notes` con `Sec-Fetch-Site: cross-site` → 403
