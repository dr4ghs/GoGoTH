# go-goth

Plugin per [Claude Code](https://claude.com/claude-code) che crea un nuovo progetto Go web con lo stack **GoTTH** (Go + templ + HTMX + Alpine.js + Tailwind) o un'API JSON, e verifica che compili, passi i test e risponda.

## Installazione

```
/plugin marketplace add dr4ghs/go-goth
/plugin install go-goth@go-goth
```

## Uso

```
/go-goth                                  # questionario completo
/go-goth app github.com/me/app db=sqlite  # risposte come argomenti, il resto viene chiesto
/go-goth app preset=standard -y           # preset, nessuna domanda
/go-goth:standard app                     # = /go-goth app preset=standard
/go-goth:minimal app -y
/go-goth:api app -y
```

Un preset fissa il core (tipo, database, accesso al DB, migrazioni, sessioni, CSS, linguaggio, bundler) e chiede il resto; con `-y` usa i valori del preset.

| Preset | Core |
|---|---|
| `standard` | PostgreSQL + sqlc + golang-migrate, sessioni, Tailwind, TypeScript + webpack |
| `minimal` | niente DB né sessioni, Tailwind, TypeScript + esbuild (senza Node) |
| `api` | API JSON, PostgreSQL + sqlc + golang-migrate |

La skill genera solo il bootstrap: wiring delle scelte e una demo minima che prova che funzionano, non un'applicazione.

## Scelte disponibili

- **Router**: sempre `net/http` stdlib (`ServeMux`); un altro router si adotta dopo, fuori dalla skill
- **Logger**: slog, zerolog, zap, charm; schermo + file con rotazione (`LOG_FILE`)
- **Database**: PostgreSQL, SQLite, MySQL/MariaDB, MongoDB, Redis; sqlc o database/sql; goose, golang-migrate o schema all'avvio
- **Sessioni e login**: scs, login demo (un utente da env), auth esterna con DB (Google, GitHub, Microsoft, Auth0, Keycloak, Clerk, Supabase, OIDC generico)
- **Frontend**: Tailwind (standalone o npm), daisyUI, shadcn-templ, SCSS, CSS puro; TypeScript o JavaScript; esbuild, webpack o niente
- **Asset statici**: embed nel binario, da disco, ibrido
- **Tooling**: air, Makefile / Taskfile / justfile, Dockerfile e compose

## Struttura generata

```
cmd/server/      main
internal/        backend: handlers, logger, db, store (sqlc), auth, cache
web/             frontend: views (templ), components, src (TS/JS), scss, static (CSS/JS serviti)
deploy/          Dockerfile, Dockerfile.dockerignore, docker-compose.yml
```

## Requisiti

Go ≥ 1.25 (≥ 1.26 con il logger charm), `curl`, `tar`. Node solo per Tailwind npm, webpack o librerie JS via npm. Docker solo per provare compose.

## Licenza

MIT, vedi [LICENSE](LICENSE).
