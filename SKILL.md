---
name: go-goth
description: Bootstraps a new Go web project on the GoTTH stack (Go + templ + HTMX + Alpine.js + TailwindCSS), or a JSON API, on stdlib net/http. Runs a questionnaire (name, module, logger, SQL/NoSQL database, sqlc, migrations, sessions/demo login, external OAuth/OIDC auth, CSS/SCSS/Tailwind, TS/JS, bundler, static files from disk/embedded/hybrid, task runners, Docker), generates the layout (web/ frontend, internal/ backend, deploy/ Docker) and checks that it builds, passes its tests and responds. Accepts answers as arguments (name, module, key=value, preset=standard|minimal|api, -y for no questions). Use it with /go-goth or when the user asks to create/initialize/scaffold a Go project with templ, HTMX, Alpine or Tailwind, even if they don't say "GoTTH".
argument-hint: "[name] [module-path] [preset=...] [key=value...] [-y]"
---

# go-goth: bootstrap GoTTH projects

Arguments: `$ARGUMENTS`

Goal: a minimal project that builds, starts and serves a page where HTMX, Alpine and the CSS actually work (or, for an API, answers JSON). Each choice produces only the wiring and a minimal demo proving it works. No application features and no code "for later".

Talk to the user in their language.

Flow: arguments (§1) → name and folder (§2) → questionnaire (§3) → prerequisites (§5) → versions (§6) → files (§7) → setup and verification (§8) → report (§9).

## References

In `references/` next to this file. Read only the ones needed for the choices made:

| File | When |
|---|---|
| `templates.md` | always: placeholders, version, logger, static, views, handlers and main, tests, task runners, air, Docker, `.gitignore`, `.env.example`, versions |
| `frontend.md` | web: plain CSS / SCSS, TS/JS, esbuild, webpack, JS libs via npm |
| `ui.md` | daisyUI or shadcn-templ |
| `database-sql.md` | PostgreSQL, SQLite, MySQL/MariaDB, credentials, compatible engines |
| `database-nosql.md` | MongoDB, Redis, other engines |
| `sessions.md` | scs sessions and demo login |
| `oauth.md` | external auth (`oauth` ≠ `none`) |
| `api.md` | JSON API type |

## 1. Arguments

Format: `name [module-path] [key=value...] [-y]`. Name and module can also be `name=` and `module=` (the first argument without `=` is the name, the second the module). Keys already given are not asked. Invalid values: say so and ask only for those.

`-y` (or `--yes`): every missing key takes the preset value or, without a preset, the (Recommended) option of §3; no question. Even with `-y` the skill stops and asks only about:
- a combination that is not valid (e.g. `ui=daisyui` with `css=scss`, `bundler=none` with `lang=ts`, `oauth` without login or DB);
- `bundler=webpack` (or Tailwind npm, npm JS libs) with Node missing;
- `static=hybrid` without `static_embed`.

Only fallback: `-y` without a name uses `<preset>-app` (without a preset `app`), said in the report.

| Key | Values |
|---|---|
| `name` | project name (folder `./<name>`) |
| `module` | Go module path |
| `preset` | `standard` · `minimal` · `api` (§1.1) |
| `type` | `web` · `api` |
| `version` | app semver, e.g. `0.1.0` |
| `go` | `local` · `latest` · `X.Y` |
| `logger` | `slog` · `zerolog` · `zap` · `charm` |
| `db` | `none` · `postgres` · `sqlite` · `mysql` · `mongo` · another engine by name (`database-sql.md` §6) |
| `db_name`, `db_user`, `db_password` | DB credentials, default `<name>` (`database-sql.md` §1) |
| `redis` | `yes` · `no` |
| `air` | `yes` · `no` |
| `access` | `sqlc` · `sql` |
| `migrations` | `golang-migrate` · `goose` · `none` |
| `sessions` | `none` · `sessions` · `login` |
| `oauth` | `none` · comma-separated `google` · `github` · `microsoft` · `auth0` · `keycloak` · `clerk` · `supabase` · `oidc` |
| `css` | `tailwind` (standalone) · `tailwind-npm` · `scss` · `css` |
| `lang` | `ts` · `js` |
| `static` | `disk` · `embed` · `hybrid` |
| `ui` | `none` · `daisyui` · `shadcn` |
| `bundler` | `webpack` · `esbuild` · `none` |
| `static_embed` | hybrid: comma-separated `css` (CSS + JS) · `img` · `fonts` · `docs` · any folder path |
| `runner` | one or more, comma-separated: `just` · `make` · `task` |
| `docker` | `none` · `dockerfile` · `compose` |
| `jslibs` | `vendored` · `cdn` · `npm` |
| `static_dirs` | extra folders, comma-separated `<path>:embed` or `<path>:disk` |

### 1.1 Presets

`preset=<x>` fixes the **core**; keys given by the user override it. Everything else is asked as usual, with the preset's suggested value as the (Recommended) option.

| Preset | Core | Suggested |
|---|---|---|
| `standard` | `type=web db=postgres access=sqlc migrations=golang-migrate sessions=sessions css=tailwind lang=ts bundler=webpack` | `version=0.0.1 logger=slog redis=no air=yes static=disk ui=none jslibs=vendored runner=just docker=compose` |
| `minimal` | `type=web db=none sessions=none css=tailwind lang=ts bundler=esbuild` | `version=0.0.1 logger=slog redis=no air=yes static=disk ui=none jslibs=vendored runner=just docker=dockerfile` |
| `api` | `type=api db=postgres access=sqlc migrations=golang-migrate` | `version=0.0.1 logger=slog redis=no air=yes runner=just docker=compose` |

## 2. Name, folder

- Name: first argument or `name=`; otherwise ask in chat (free text) before the questionnaire.
- The target folder is `./<name>`. If it exists and is not empty, stop and ask: never overwrite the user's files.

## 3. Questionnaire

`AskUserQuestion`, only for what is missing. Rules:
- max 4 questions per call, max 4 options per question, the (Recommended) option first;
- a call never holds a question that depends on another question of the same call: dependent questions go in a later call;
- skip questions that don't apply;
- "Other" (free text): go along with it if reasonable, adapt the closest reference and offer to add it to the skill.

**C1 – project**

| Header | Options |
|---|---|
| Module | `github.com/<user>/<name>` (Recommended) · `gitlab.com/<user>/<name>` · `<name>` |
| Version | 0.1.0 (Recommended) · 0.0.1 · 1.0.0 |
| Go | local, from `go version` (Recommended) · latest stable · previous minor |
| Type | GoTTH web (Recommended) · JSON API |

`<user>`: the first that answers among `gh api user -q .login`, `git config github.user`, `git config user.name` (only without spaces). None → recommend `<name>` and say so.

**C2 – backend**

| Header | Options | When |
|---|---|---|
| Logger | `log/slog` (Recommended) · zerolog · zap · charm | always; charm only with Go ≥ 1.26 |
| Database | PostgreSQL (Recommended) · SQLite · None · Other… | always |
| Redis | No (Recommended) · Yes (cache + session store) | always |
| Hot reload | air (Recommended) · No | always |

Database "Other…" → one question: MySQL/MariaDB · MongoDB (free text → `database-sql.md` §6).

**C3 – data**

| Header | Options | When |
|---|---|---|
| DB credentials | Default: name, user, password = `<name>` (Recommended) · Customize | a DB and `db_*` not all given; SQLite: file `<name>.db` (Recommended) · Customize |
| DB access | `sqlc` (Recommended) · `database/sql` | SQL DB |
| Migrations | golang-migrate (Recommended) · goose · None (schema at startup) | SQL DB |
| Sessions | None (Recommended) · Sessions (`scs`) · Sessions + demo login | web |

Customize → ask the values in chat (rules in `database-sql.md` §1).

**C4 – external auth** (web with login and a DB): No (Recommended) · Yes → kind: Social · Managed service · Generic OIDC → providers (multiSelect): Social = Google · GitHub · Microsoft; Managed = Auth0 · Keycloak · Clerk · Supabase; OIDC = `oidc`. Result: `oauth=<list>`.

**C5 – frontend** (web)

| Header | Options |
|---|---|
| CSS | Tailwind standalone (Recommended) · Tailwind npm · SCSS (Dart Sass) · Plain CSS |
| Language | TypeScript (Recommended) · JavaScript |
| Static | from disk (Recommended) · embedded in the binary · hybrid (chosen file types embedded, the rest from disk) |

**C6 – frontend 2** (web)

| Header | Options | When |
|---|---|---|
| UI | Plain Tailwind (Recommended) · daisyUI · shadcn-templ | Tailwind |
| Bundler | webpack (Recommended, Node) · esbuild (`go tool`, no Node) · None | None only with JavaScript |
| Embedded types | CSS + JS · Images/icons · Fonts · Documents (PDF, Markdown) | hybrid; **multiSelect**; "Other": folder paths |

**C7 – tooling**

| Header | Options | When |
|---|---|---|
| Task runner | justfile (Recommended) · Makefile · Taskfile | always; **multiSelect**, at least one |
| Docker | Dockerfile + compose · Dockerfile only · None | always; (Recommended): compose with a DB server or Redis, otherwise Dockerfile only |
| JS libs | Vendored in `web/static/js` (Recommended) · jsDelivr CDN · npm in the bundle | web; npm only with a bundler |
| Extra folders | No (Recommended) · Yes | web |

Extra folders "Yes" → in chat one line per folder, `<path> embed|disk` (`templates.md` §1).

API type: C1, C2, C3 without Sessions, C7 with Task runner and Docker only.

After the questionnaire summarize the choices in one line (including a static mode changed by the extra folders) and proceed without asking for confirmation.

## 4. Always included

- Router: stdlib `net/http` `ServeMux`. Another router (chi, echo…): answer that the skill generates stdlib only, swappable later.
- CSRF: `http.NewCrossOriginProtection()` around the mux.
- Version: a variable in each task runner file, injected with `-ldflags`, logged and on `GET /healthz` (`templates.md` §0).
- Build on the host: generate and Go build run outside Docker, the image only receives the artifacts; air is local only (`templates.md` §7).
- `.env.example` + `godotenv` (`templates.md` §8). Tests with `httptest`.
- Hello world: home page, HTMX fragment and API `GET /` show "Hello, world!", from the DB with a test query if there is one. No demo table.

## 5. Prerequisites

Check before writing files; say what is missing instead of going ahead halfway:
- `go version` ≥ 1.25 (≥ 1.26 with charm). Another Go version than the local one is fine if it meets the minimum (`go mod edit -go=X.Y`; newer than local downloads the toolchain).
- `curl`, `tar`.
- Node + npm with Tailwind npm, webpack or npm JS libs (shadcn-templ is a `go tool`, but needs Tailwind ≥ 4.1).
- The chosen runners. Missing `task`: `go install github.com/go-task/task/v3/cmd/task@latest`. Missing `just` or `make`: the user installs it (package manager, `cargo install just`).
- `sqlc` if chosen: `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest` (not a `go tool`: CGO).
- `docker` with `docker ≠ none`: if missing or the daemon is down, the files are generated anyway and the Docker checks are skipped (say so).

## 6. Versions

Resolve current versions at generation time and pin them (`templates.md` §9). No network: ask the user instead of making up versions.

## 7. Files

Write the files from the references for the choices made, replacing the placeholders (`templates.md`, top) and keeping only the marked lines that apply (`templates.md` §3).

```
<name>/
├── cmd/server/main.go
├── internal/        handlers/, logger/, db/ (with a DB), store/ (sqlc, committed), cache/ (Redis), auth/ (login)
├── web/             views/, components/ + utils/ (shadcn), src/ (frontend root: TS/JS, css/, scss/, npm configs, node_modules/), static/ (served files)
├── deploy/          Dockerfile, Dockerfile.dockerignore, docker-compose.yml (with Docker)
├── justfile | Makefile | Taskfile.yml   (one or more)
├── .air.toml, sqlc.yaml, components.json   (depending on choices)
└── .env.example, .gitignore, README.md   (README: main commands, 10-20 lines)
```
API: `api.md`.

## 8. Setup and verification

In the project folder. "The runner" = `just` if chosen, otherwise the first chosen in the order just · make · task; the others have the same targets.

1. `go mod init {{MODULE}}` (+ `go mod edit -go=X.Y` if needed).
2. Go tools and dependencies: templ (`go get -tool github.com/a-h/templ/cmd/templ@latest` + `go get github.com/a-h/templ`; not for API), air and esbuild if chosen (`go get -tool`), `godotenv` and what the references list for the choices.
3. Write the files (§7); vendored JS into `web/static/js/`.
4. shadcn-templ: `init` + `add` (`ui.md`), after `web/src/css/input.css` is written.
5. Runner `tools` if it exists (Tailwind/Dart Sass/daisyUI binaries, `npm --prefix web/src install`).
6. Runner `generate` (sqlc, templ, CSS, JS).
7. `go mod tidy && go vet ./... && go build ./... && go test ./...`
8. Local smoke test:
   - with a DB server or Redis: runner `db` (needs compose and a running Docker; otherwise skip the smoke test and say so);
   - `cp .env.example .env` and in `.env` only: `PORT=<free port>`, `LOG_FILE=tmp/app.log`, with login `LOGIN_EMAIL`/`LOGIN_PASSWORD`, with OAuth fake credentials (`<P>_CLIENT_ID=test`);
   - runner `build`, start `bin/app` in the background, save the PID (`$!`);
   - `${CLAUDE_PLUGIN_ROOT}/scripts/smoke.sh http://localhost:<port> --version <version> --log-file tmp/app.log` plus the flags of the choices: `--api`, `--db`, `--sessions`, `--login EMAIL:PASS`, `--oauth p1,p2` (not Clerk/Supabase; OIDC providers need network: without it leave them out and say so). Answering on `<port>` proves `.env` is read;
   - with a DB: `docker compose -f deploy/docker-compose.yml stop db`, `smoke.sh <url> --db-down`, start it again;
   - `kill <PID>`.
9. Docker (Docker running): compose → runner `up`, `smoke.sh http://localhost:8080` with the same flags (no `--log-file`, `--db-down`), runner `down`; Dockerfile only → runner `docker`.
10. Runner `clean`: `bin/`, `tmp/` and the generated assets are gone.
11. `git init` if available (no commit).

If a step fails, fix the cause and retry; don't declare the project ready until build, tests and smoke test pass.

## 9. Final report

Short: choices made, pinned versions, command to start (`just dev` / `make dev` / `task dev`), what was not verified.
