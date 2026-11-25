# Progetto API JSON go-goth (`type=api`)

Niente templ, HTMX, Alpine, CSS, `web/`. Restano: `net/http` ServeMux, logger, DB, sqlc, migrazioni, Redis, CSRF (`CrossOriginProtection` protegge anche le API chiamate da browser con cookie), `VERSION`/`/healthz`, `.env` con godotenv, test, task runner, air, Docker in `deploy/`.

Demo: `GET /` → `{"message":"Hello, world!"}`, letto dal DB con la query di prova (`database-sql.md` §3, `database-nosql.md` §1) o fisso senza DB.

## Struttura
```
<nome>/
├── VERSION
├── cmd/server/main.go
├── internal/handlers/handlers.go, handlers_test.go
├── internal/logger/logger.go
├── internal/db/ (+ internal/store/ con sqlc)
├── deploy/Dockerfile, deploy/Dockerfile.dockerignore, deploy/docker-compose.yml
├── justfile | Makefile | Taskfile.yml, .air.toml, sqlc.yaml
├── .env.example, .gitignore, README.md
```
Handler in `internal/handlers`; `api/` solo se si aggiunge una spec OpenAPI (es. `api/openapi.yaml`).
`main.go`, `handlers.go` e `handlers_test.go`: le versioni uniche di `templates.md` §3-§4 con i blocchi `[api]` (niente `[web]`, sessioni, login).
Setup (SKILL.md §8): niente templ (`go get -tool` solo air), niente passi frontend né target `tools`/`css`/`js`.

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
Senza sqlc togli `pre_cmd`. In `Dockerfile.dockerignore` e `.gitignore` le righe di `web/static/...` non servono.

`deploy/Dockerfile`: lo stesso di `templates.md` §7 (stesso `Dockerfile.dockerignore` e compose con `name:` e `context: ..`) senza download di Tailwind, senza `templ generate` né build CSS; resta `CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=$(cat VERSION)"`. Il codice sqlc è committato.

## Test
`handlers_test.go` unico (`templates.md` §4) con i blocchi `[api]`: `GET /` con `hello` finta → 200 con `"message":"Hello, world!"`; `hello` in errore → 503.

## Smoke test
- `GET /` → 200 `{"message":"Hello, world!"}` (dal DB)
- `GET /healthz` → 200 con la versione e `"db":"ok"`; con il DB fermo (`docker compose -f deploy/docker-compose.yml stop db`) → 503
- `POST /` con `Sec-Fetch-Site: cross-site` → 403 (CSRF prima del routing)
- `.env`: `PORT` messo solo in `.env` viene letto
