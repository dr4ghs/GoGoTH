# Changelog

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions: [SemVer](https://semver.org/).

## [0.1.0] - 2026-11-26

First release.

### Added
- **Command** `/go-goth`: questionnaire in calls of up to 4 independent questions (dependent questions in a later call), answers as arguments (`name`, `module`, one `key=value` per choice), presets `preset=standard|minimal|api` (fixed core, questions for the rest) and `-y` for no questions. `-y` stops and asks only on invalid combinations, missing Node with webpack/npm, hybrid without `static_embed`.
- **GoTTH bootstrap** on stdlib `net/http`: templ, HTMX and Alpine.js, with a hello world demo (from the DB through a test query, no demo tables). `/healthz` reports the version and, with a DB, the ping result (503 if the DB is down).
- **JSON API type**: `GET /` → `{"message":"Hello, world!"}`.
- **Database**:
  - PostgreSQL, SQLite, MySQL/MariaDB, MongoDB, plus Redis; wire-compatible engines (CockroachDB, TimescaleDB, TiDB, FerretDB…) on the same references, others written by hand with a warning;
  - sqlc or `database/sql`; golang-migrate (default), goose or schema at startup;
  - credentials `db_name`, `db_user`, `db_password` (default: the project name) in DSN, compose and `.env.example`; PostgreSQL healthcheck with `pg_isready -d`; MongoDB with a root user.
- **Sessions** with scs (store matching the DB or Redis), demo login with one user from env, external auth with a DB: Google, GitHub, Microsoft, Auth0, Keycloak, generic OIDC, Clerk and Supabase; `state` + PKCE, OIDC `nonce`, account linking only with a verified email.
- **Logger**: slog, zerolog, zap or charm; on screen and, with `LOG_FILE`, to a rotating file; `LOG_LEVEL`, `LOG_FORMAT`.
- **Frontend**, rooted in `web/src/` (sources, npm configs, `node_modules`): Tailwind standalone or npm, daisyUI, shadcn-templ, SCSS, plain CSS; TypeScript or JavaScript with webpack (default), esbuild or no bundler; HTMX/Alpine vendored, from a CDN or from npm.
- **Static files**: from disk (default), embedded, or hybrid (chosen file types embedded, the rest from disk; `-tags dev` reads everything from disk); extra folders under `web/static`, each embedded or from disk.
- **Task runners**: justfile (default), Makefile, Taskfile, one or more with the same targets: `generate`, `build`, `build-linux`, `run`, `test`, `dev`, `clean`, plus `db` (starts the DB for `dev`), `docker`, `up`, `down`. The app version is a variable in each runner file.
- **Docker** in `deploy/`: everything is built on the host (`build-linux` → `bin/app-linux`), single-stage distroless Dockerfile with a whitelist `Dockerfile.dockerignore`, compose with the DB services. air is for local hot reload only.
- **Configuration**: `.env` loaded with godotenv, `.env.example` generated.
- **Security**: CSRF protection with `http.CrossOriginProtection`.
- **End-of-generation checks**: build, tests, `scripts/smoke.sh` locally (and with the DB down) and on the container.
- **Installation from GitHub**: `marketplace.json`.

[0.1.0]: https://github.com/dr4ghs/go-goth/releases/tag/v0.1.0
