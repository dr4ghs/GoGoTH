# go-goth JSON API project (`type=api`)

No templ, HTMX, Alpine, CSS, `web/`. What stays: `net/http` ServeMux, logger, DB, sqlc, migrations, Redis, CSRF (`CrossOriginProtection` also protects APIs called from a browser with cookies), version/`/healthz`, `.env` with godotenv, tests, task runner, air, Docker in `deploy/`.

Demo: `GET /` → `{"message":"Hello, world!"}`, read from the DB with the test query (`database-sql.md` §3, `database-nosql.md` §1) or fixed without a DB.

## Layout
```
<name>/
├── cmd/server/main.go
├── internal/handlers/handlers.go, handlers_test.go
├── internal/logger/logger.go
├── internal/db/ (+ internal/store/ with sqlc)
├── deploy/Dockerfile, deploy/Dockerfile.dockerignore, deploy/docker-compose.yml
├── justfile | Makefile | Taskfile.yml, .air.toml, sqlc.yaml
├── .env.example, .gitignore, README.md
```
Handlers in `internal/handlers`; `api/` only if an OpenAPI spec is added (e.g. `api/openapi.yaml`).
`main.go`, `handlers.go` and `handlers_test.go`: the single versions in `templates.md` §3-§4 with the `[api]` blocks (no `[web]`, sessions, login).
Setup (SKILL.md §8): no templ (`go get -tool` only for air), no frontend steps.

Task runners: `templates.md` §5 (all three syntaxes) with these differences:
- no `tools`, `templ`, `css`, `js` and no Tailwind variables;
- `generate` = `sqlc generate` only; without sqlc there is no `generate` and `build`, `build-linux`, `test` have no prerequisite;
- `clean` = `rm -rf bin tmp`;
- `dev` = `go tool air` (with compose and a DB server or Redis: `dev` depends on `db`, `templates.md` §5.1).

`.air.toml`: `templates.md` §6 with `pre_cmd = ["sqlc generate"]` (without sqlc: no `pre_cmd`), `include_ext = ["go", "sql"]`, `exclude_dir = ["tmp", "bin", "internal/store"]`, no `exclude_regex`. `.gitignore`: no `web/...` lines.

Docker: `templates.md` §7, binary only (`COPY bin/app-linux /app`, whitelist without `web/static`).

## Tests
Single `handlers_test.go` (`templates.md` §4) with the `[api]` blocks: `GET /` with a fake `hello` → 200 with `"message":"Hello, world!"`; `hello` failing → 503.

Smoke test: `scripts/smoke.sh <url> --api` (+ `--db`, `--version`, `--log-file`, `--db-down` as in SKILL.md §8).
