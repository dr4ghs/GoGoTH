# Changelog

Formato: [Keep a Changelog](https://keepachangelog.com/it/1.1.0/). Versioni: [SemVer](https://semver.org/lang/it/).

## [0.1.0] - 2026-11-25

Prima release.

### Added
- **Comandi**:
  - `/go-goth` con questionario;
  - preset `/go-goth:standard`, `/go-goth:minimal`, `/go-goth:api`, equivalenti a `/go-goth preset=<x>`. Un preset fissa il core e chiede il resto; con `-y` nessuna domanda.
- **Argomenti**:
  - nome e module posizionali o come `name=` / `module=`;
  - una chiave `chiave=valore` per ogni scelta, più `-y`.
  - Il module proposto è `github.com/<username>/<nome>`, con lo username preso da `gh`, poi `git config github.user`, poi `user.name`.
- **Bootstrap GoTTH** su `net/http` stdlib: templ, HTMX e Alpine.js, con una demo hello world.
  - Il messaggio arriva dal DB con una query di prova, senza tabelle demo.
  - `/healthz` riporta la versione e, con un DB, l'esito del ping (503 se il DB è giù).
- **Tipo API JSON**: `GET /` → `{"message":"Hello, world!"}`.
- **Database**:
  - PostgreSQL, SQLite, MySQL/MariaDB, MongoDB, più Redis come extra;
  - accesso con sqlc o `database/sql`;
  - migrazioni con goose, golang-migrate o schema all'avvio.
- **Sessioni** con scs (store adatto al DB o a Redis), login demo con un utente da env, auth esterna (`oauth=`) con un DB:
  - Google, GitHub, Microsoft, Auth0, Keycloak, OIDC generico, Clerk e Supabase;
  - `state` + PKCE, `nonce` OIDC, collegamento degli account solo con email verificata.
- **Logger**: slog, zerolog, zap o charm. A schermo sempre; su file con rotazione se c'è `LOG_FILE`. Si regola con `LOG_LEVEL` e `LOG_FORMAT`.
- **Frontend**:
  - CSS: Tailwind standalone o npm, daisyUI, shadcn-templ, SCSS (Dart Sass), CSS puro;
  - TypeScript o JavaScript, con esbuild, webpack o nessun bundler;
  - HTMX/Alpine vendored, da CDN o da npm;
  - asset statici embedded, da disco o ibridi.
- **Configurazione**: `.env` caricato con godotenv, `.env.example` generato.
- **Struttura** del progetto generato: `web/` frontend, `internal/` backend, `deploy/` Docker (`Dockerfile`, `Dockerfile.dockerignore`, `docker-compose.yml`).
- **Tooling e sicurezza**: air, Makefile, Taskfile o justfile (con `up`/`down` per compose), protezione CSRF con `http.CrossOriginProtection`, versione da `VERSION`.
- **Verifica a fine generazione**: build, test, smoke test locale e in container.
- **Installazione da GitHub**: `marketplace.json`.

[0.1.0]: https://github.com/dr4ghs/go-goth/releases/tag/v0.1.0
