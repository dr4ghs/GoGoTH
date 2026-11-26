# GoGoTH

A [Claude Code](https://claude.com/claude-code) plugin that creates a new Go web project on the **GoTTH** stack (Go + templ + HTMX + Alpine.js + Tailwind) or a JSON API, and checks that it builds, passes its tests and responds.

## Installation

```
/plugin marketplace add dr4ghs/go-goth
/plugin install go-goth@go-goth
```

## Usage

```
/go-goth                                  # full questionnaire
/go-goth app github.com/me/app db=sqlite  # answers as arguments, the rest is asked
/go-goth app preset=standard -y           # preset, no questions
```

Presets `standard`, `minimal` and `api` fix the project core and ask for the rest; their values are in [SKILL.md](SKILL.md) §1.1.

The skill generates only the bootstrap: the wiring for the choices and a minimal demo proving they work, not an application.

## Available choices

- **Router**: always stdlib `net/http` (`ServeMux`); another router can be adopted later, outside the skill
- **Logger**: slog, zerolog, zap, charm; screen + rotating file (`LOG_FILE`)
- **Database**: PostgreSQL, SQLite, MySQL/MariaDB, MongoDB, Redis; wire-compatible engines (CockroachDB, TiDB, FerretDB…) on the same templates; sqlc or database/sql; golang-migrate (default), goose or schema at startup; name, user and password (`db_name=`, `db_user=`, `db_password=`, default the project name)
- **Sessions and login**: scs, demo login (one user from env), external auth with a DB (Google, GitHub, Microsoft, Auth0, Keycloak, Clerk, Supabase, generic OIDC)
- **Frontend**: Tailwind (standalone or npm), daisyUI, shadcn-templ, SCSS, plain CSS; TypeScript or JavaScript; webpack (default), esbuild or none
- **Static assets**: from disk (default), embedded in the binary, or hybrid (chosen file types embedded: CSS + JS, images, fonts, documents; the rest from disk); extra folders under `web/static`, each embedded or from disk
- **Tooling**: air (local hot reload only), one or more task runners (justfile by default, Makefile, Taskfile) with generate, build, `build-linux`, `docker`, `up`/`down`, `clean`; Dockerfile and compose that only receive the artifacts built on the host

## Generated layout

```
cmd/server/      main
internal/        backend: handlers, logger, db, store (sqlc), auth, cache
web/             frontend: views (templ), components, src (frontend root: TS/JS, CSS/SCSS sources, package.json, tsconfig.json, webpack.config.js, node_modules), static (served files)
deploy/          Dockerfile, Dockerfile.dockerignore, docker-compose.yml
```

## Requirements

Go ≥ 1.25 (≥ 1.26 with the charm logger), `curl`, `tar`. `just` (or `make` / `task`, depending on the chosen runners). Node only for Tailwind npm, webpack or JS libraries via npm. Docker for the `docker`/`up` targets.

## License

MIT, see [LICENSE](LICENSE).
