---
name: go-goth
description: Bootstrap di un nuovo progetto Go web con stack GoTTH (Go + templ + HTMX + Alpine.js + TailwindCSS) o di un'API JSON, su net/http stdlib. Fa un questionario (nome, module, logger, database SQL/NoSQL, sqlc, migrazioni, sessioni/login demo, auth esterna OAuth/OIDC, CSS/SCSS/Tailwind, TS/JS, bundler, static embed/disco, tooling, Docker), genera la struttura (web/ frontend, internal/ backend, deploy/ Docker) e verifica che compili, passi i test e risponda. Accetta risposte come argomenti (nome, module, chiave=valore, preset=, -y per i default). Usala con /go-goth o quando l'utente chiede di creare/inizializzare/scaffoldare un progetto Go con templ, HTMX, Alpine o Tailwind, anche se non dice "GoTTH". Preset (core fisso, domande sul resto, -y per nessuna domanda): /go-goth:standard, /go-goth:minimal, /go-goth:api.
argument-hint: "[nome] [module-path] [preset=...] [chiave=valore...] [-y]"
---

# go-goth: bootstrap progetti GoTTH

Argomenti: `$ARGUMENTS`

Obiettivo: un progetto minimo che compila, si avvia e mostra una pagina dove HTMX, Alpine e il CSS funzionano davvero (o, per un'API, risponde JSON). Ogni scelta del questionario produce solo il wiring e una demo minima che prova che funziona. Niente funzionalità applicative né codice "per dopo": l'utente costruirà sopra.

Router: sempre `net/http` stdlib (`http.ServeMux`), nessuna domanda. Se l'utente chiede chi, echo o altro, rispondi che la skill genera solo stdlib e che il router si cambia dopo, fuori dalla skill.

Parla con l'utente nella sua lingua.

## Reference

Leggi solo quelli che servono per le scelte fatte (sono nella cartella `references/` accanto a questo file):

| File | Quando |
|---|---|
| `templates.md` | sempre: versione, logger, static (embed/disk/hybrid), views, handlers e main, CSRF, healthz, test, task runner, air, Docker in `deploy/`, `.gitignore`, `.env.example` |
| `frontend.md` | progetto web: CSS puro / SCSS, TS/JS, esbuild, webpack, JS libs via npm |
| `ui.md` | UI daisyUI o shadcn-templ |
| `database-sql.md` | PostgreSQL, SQLite, MySQL/MariaDB: driver, migrazioni, sqlc, compose |
| `database-nosql.md` | MongoDB, Redis; checklist per aggiungere altri motori |
| `sessions.md` | sessioni scs (store per ogni DB) e login demo |
| `oauth.md` | auth esterna (`oauth` ≠ `none`) |
| `api.md` | tipo progetto API JSON |

## 1. Argomenti

Formato: `nome [module-path] [chiave=valore...] [-y]`. Nome e module si possono dare anche come `name=` e `module=` (il primo argomento senza `=` è il nome, il secondo il module). Le chiavi date non vengono chieste. Con `-y` (o `--yes`) tutto ciò che manca prende il valore del preset o, senza preset, il **(Consigliato)**, e non si fa nessuna domanda. Valori non validi: dillo e chiedi solo quelli.

| Chiave | Valori |
|---|---|
| `name` | nome progetto (cartella `./<nome>`) |
| `module` | module path Go |
| `preset` | `standard` · `minimal` · `api` (vedi §1.1) |
| `type` | `web` · `api` |
| `version` | semver app, es. `0.1.0` |
| `go` | `local` · `latest` · `X.Y` |
| `logger` | `slog` · `zerolog` · `zap` · `charm` |
| `db` | `none` · `postgres` · `sqlite` · `mysql` · `mongo` |
| `redis` | `yes` · `no` |
| `access` | `sqlc` · `sql` |
| `migrations` | `goose` · `golang-migrate` · `none` |
| `sessions` | `none` · `sessions` · `login` |
| `oauth` | `none` · lista con virgole di `google` · `github` · `microsoft` · `auth0` · `keycloak` · `clerk` · `supabase` · `oidc` |
| `css` | `tailwind` (standalone) · `tailwind-npm` · `scss` · `css` |
| `ui` | `none` · `daisyui` · `shadcn` |
| `lang` | `ts` · `js` |
| `bundler` | `esbuild` · `webpack` · `none` |
| `jslibs` | `vendored` · `cdn` · `npm` |
| `static` | `embed` · `disk` · `hybrid` |
| `air` | `yes` · `no` |
| `runner` | `make` · `task` · `just` |
| `docker` | `none` · `dockerfile` · `compose` |

### 1.1 Preset

`preset=<x>` fissa il **core** del progetto: `type`, `db`, `access`, `migrations`, `sessions`, `css`, `lang`, `bundler`. Le chiavi date dall'utente sovrascrivono il core. Tutte le altre domande si fanno lo stesso: nome e module se mancano, `version`, `go`, `redis`, `logger`, `static`, `ui`, `jslibs`, `air`, `runner`, `docker`, `oauth`. Il valore suggerito dal preset diventa l'opzione **(Consigliato)** al posto di quello delle tabelle in §3. Con `-y` non si chiede nulla e valgono i valori del preset.

| Preset | Core | Suggeriti (domande) |
|---|---|---|
| `standard` | `type=web db=postgres access=sqlc migrations=golang-migrate sessions=sessions css=tailwind lang=ts bundler=webpack` | `version=0.0.1 go=local redis=no logger=slog static=embed ui=none jslibs=vendored air=yes runner=just docker=compose` |
| `minimal` | `type=web db=none sessions=none css=tailwind lang=ts bundler=esbuild` | `version=0.0.1 go=local redis=no logger=slog static=embed ui=none jslibs=vendored air=yes runner=just docker=dockerfile` |
| `api` | `type=api db=postgres access=sqlc migrations=golang-migrate` | `version=0.0.1 go=local redis=no logger=slog air=yes runner=just docker=compose` |

`/go-goth:standard`, `/go-goth:minimal` e `/go-goth:api` equivalgono a `/go-goth preset=<x>` con gli stessi argomenti.
`standard` con `bundler=webpack` richiede Node: se manca, dillo e proponi `bundler=esbuild`, non cambiarlo da solo.

## 2. Nome, cartella

- Nome: primo argomento o `name=`. Altrimenti chiedilo in chat (testo libero), prima del questionario. Con `-y` senza nome usa `<preset>-app` (senza preset: `app`) e dillo nel report.
- La cartella di destinazione è `./<nome>`. Se esiste e non è vuota, fermati e chiedi: non sovrascrivere mai file dell'utente.

## 3. Questionario

Usa `AskUserQuestion` solo per ciò che non è già negli argomenti. Max 4 domande per chiamata e max 4 opzioni per domanda. Metti per prima l'opzione consigliata con "(Consigliato)". Salta le domande che non si applicano. Se l'utente risponde con un'opzione non prevista ("Other"), assecondala se è ragionevole, adatta i template più vicini e poi proponi di aggiungerla alla skill.

**Giro 0 – progetto**

| Header | Opzioni |
|---|---|
| Module | `github.com/<utente>/<nome>` (Consigliato) · `gitlab.com/<utente>/<nome>` · `<nome>` |
| Versione | 0.1.0 (Consigliato) · 0.0.1 · 1.0.0 |
| Go | locale, da `go version` (Consigliato) · ultima stabile · penultima minor |
| Tipo | Web GoTTH (Consigliato) · API JSON (niente frontend: salta giro 3, JS libs e Static) |

`<utente>`: il primo che risponde fra `gh api user -q .login`, `git config github.user` e `git config user.name` (quest'ultimo solo se senza spazi). Se nessuno risponde, l'opzione consigliata è `<nome>` e lo dici. Con `-y` il module è l'opzione (Consigliato).

**Giro 1 – backend**

| Header | Opzioni | Quando |
|---|---|---|
| Logger | `log/slog` (Consigliato) · zerolog · zap · charm (`charmbracelet/log`) | sempre; charm solo con Go ≥ 1.26. "Other": il logger scelto dall'utente, adatta `internal/logger` (`templates.md` §0.1) |
| Database | Nessuno · PostgreSQL (Consigliato) · SQLite · Altro… | sempre |
| Redis | No (Consigliato) · Sì (cache + store sessioni) | sempre |
| Docker | Dockerfile + compose (Consigliato) · Solo Dockerfile · Nessuno | sempre |

"Altro…" → domanda singola: MySQL/MariaDB · MongoDB.

**Giro 2 – dati**

| Header | Opzioni | Quando |
|---|---|---|
| Accesso DB | `sqlc` (Consigliato) · `database/sql` | DB SQL |
| Migrazioni | goose (Consigliato) · golang-migrate · Nessuna (schema all'avvio) | DB SQL (MongoDB: indici creati all'avvio, nessuna domanda) |
| Sessioni | Nessuna (Consigliato) · Sessioni (`scs`) · Sessioni + login demo | web |
| Auth esterna | No (Consigliato) · Sì | web con login e DB; chiedila dopo Sessioni, in una chiamata a parte |

Il login demo è un solo utente da env (`LOGIN_EMAIL`/`LOGIN_PASSWORD`, `sessions.md` §4): prova sessione e route protetta, niente registrazione né tabella utenti.

Se l'auth esterna è "Sì", chiedi il tipo: Social · Servizio gestito · OIDC generico (issuer URL). Poi, secondo il tipo, una domanda multiSelect:
- Social: Google · GitHub · Microsoft
- Servizio gestito: Auth0 · Keycloak · Clerk · Supabase
- OIDC generico: nessuna sotto-domanda (`oidc`)

Il risultato è `oauth=<lista>`. Se `oauth` ≠ `none` (anche da argomenti) ma manca `sessions=login` o un DB, dillo e chiedi cosa cambiare.

**Giro 3 – frontend** (solo web)

| Header | Opzioni | Quando |
|---|---|---|
| CSS | Tailwind standalone (Consigliato) · Tailwind npm · SCSS (Dart Sass) · CSS puro | sempre |
| UI | Tailwind puro (Consigliato) · daisyUI · shadcn-templ | solo con Tailwind |
| Linguaggio | TypeScript (Consigliato) · JavaScript | sempre |
| Bundler | esbuild (Consigliato, `go tool`, niente Node) · webpack · Nessuno | "Nessuno" solo con JavaScript |

**Giro 4 – tooling**

| Header | Opzioni | Quando |
|---|---|---|
| JS libs | Vendored in `web/static/js` (Consigliato) · CDN jsDelivr · npm nel bundle | web; "npm" solo con un bundler |
| Static | embed nel binario (Consigliato) · da disco · ibrido (embed in prod, disco in dev) | web |
| Hot reload | air (Consigliato) · No | sempre |
| Task runner | Makefile (Consigliato) · Taskfile · justfile | sempre |

Ogni giro ha al massimo 4 domande e sta in una chiamata (Auth esterna a parte, perché dipende da Sessioni).

Per aggiungere domande in futuro: una riga qui, la chiave nella tabella §1 (e in §1.1 se riguarda i preset) e la variante nel reference giusto.

Dopo il questionario riassumi le scelte in una riga e procedi senza chiedere conferma.

## 4. Sempre inclusi (nessuna domanda)

- **Router**: `net/http` stdlib.
- **Protezione CSRF**: `http.NewCrossOriginProtection()` di net/http attorno al mux.
- **Versione**: file `VERSION` (unica fonte), iniettata con `-ldflags "-X main.version=..."`, loggata all'avvio ed esposta su `GET /healthz`.
- **Test**: `internal/handlers/handlers_test.go` con `httptest`.
- **`.env`**: `.env.example` con le variabili lette dal server; all'avvio `godotenv.Load()` carica `.env` se c'è (`templates.md` §3). Il README dice `cp .env.example .env`.
- **Demo hello world**: home, frammento HTMX e `GET /` dell'API mostrano "Hello, world!", letto dal DB con una query di prova se c'è un DB. Nessuna tabella demo.

## 5. Prerequisiti

Controlla prima di scrivere file, e dì all'utente cosa manca invece di andare avanti a metà:

- `go version` ≥ 1.25 (≥ 1.26 con `logger=charm`; se la versione scelta è più vecchia, dillo e proponi un altro logger). Se l'utente sceglie una versione Go diversa dalla locale, va bene purché rispetti il minimo: imposta `go mod edit -go=X.Y` e l'immagine Docker `golang:X.Y-bookworm` (con `go=local`, `go mod init` scrive anche la patch, es. `1.27.4`: va bene, l'immagine `X.Y` è sempre l'ultima patch); con una versione più alta della locale Go scarica la toolchain (serve rete).
- `curl`, `tar`.
- `node` + `npm` se: Tailwind npm, webpack, JS libs npm. shadcn-templ in sé non richiede Node (il CLI è un `go tool`), ma serve Tailwind ≥ 4.1.
- `make` / `task` / `just` secondo il task runner. Se `task` manca: `go install github.com/go-task/task/v3/cmd/task@latest`.
- `sqlc` se scelto: se manca, proponi `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest` (non va come `go tool`: dipendenze CGO).
- `docker` solo per provare compose; se manca o il demone non gira, i file si generano lo stesso.

## 6. Versioni

Risolvi le versioni correnti al momento della generazione e scrivile fisse nei file (build riproducibili):

```bash
curl -s https://registry.npmjs.org/htmx.org/latest | grep -o '"version":"[^"]*"'
curl -s https://registry.npmjs.org/alpinejs/latest | grep -o '"version":"[^"]*"'
curl -s https://api.github.com/repos/tailwindlabs/tailwindcss/releases/latest | grep -o '"tag_name": *"[^"]*"'
curl -s https://api.github.com/repos/saadeghi/daisyui/releases/latest | grep -o '"tag_name": *"[^"]*"'   # daisyUI
curl -s https://api.github.com/repos/sass/dart-sass/releases/latest | grep -o '"tag_name": *"[^"]*"'    # SCSS
curl -s 'https://go.dev/dl/?mode=json' | grep -o '"version": *"go[^"]*"' | head -1                     # go=latest
```
Pacchetti npm: `npm view <pkg> version`, tranne `typescript` con webpack: `npm view typescript@6 version` (TS 7 rompe ts-loader, vedi `frontend.md` §5). HTMX: resta sulla major 2.x salvo richiesta diversa. Se la rete non risponde, chiedi all'utente invece di inventare versioni.

## 7. Struttura (web)

```
<nome>/
├── VERSION
├── cmd/server/main.go
├── internal/                     # backend
│   ├── handlers/handlers.go, handlers_test.go
│   ├── logger/logger.go
│   ├── db/                       # con DB: db.go (o mongo.go), migrations/ o schema.sql, queries.sql
│   ├── store/                    # con sqlc: generato, committato
│   ├── cache/redis.go            # con Redis
│   └── auth/                     # con login: auth.go (+ oauth.go e users store con auth esterna)
├── web/                          # frontend
│   ├── views/*.templ
│   ├── components/, utils/       # con shadcn-templ
│   ├── src/app.ts|app.js         # sorgenti JS/TS (+ globals.d.ts con TS)
│   ├── scss/app.scss             # con SCSS
│   └── static/
│       ├── static.go             # static=embed|hybrid (+ static_dev.go con hybrid)
│       ├── css/                  # input.css (Tailwind) | app.css (CSS puro) | output.css (generato)
│       └── js/                   # vendored htmx/alpine + app.js generato
├── deploy/                       # con docker ≠ none
│   ├── Dockerfile
│   ├── Dockerfile.dockerignore
│   └── docker-compose.yml        # con compose
├── Makefile | Taskfile.yml | justfile
├── .air.toml, sqlc.yaml, package.json, tsconfig.json, webpack.config.js, components.json   # secondo le scelte
├── .env.example, .gitignore
└── README.md                     # comandi principali, 10-20 righe
```
Handler e route stanno in `internal/handlers`, non in `api/`: per golang-standards `api/` contiene le spec (OpenAPI, protobuf), da creare solo se il progetto ne ha una.
API: vedi `api.md`.

Sostituisci i placeholder (`templates.md`, inizio file) nei template.

## 8. Setup e verifica

Nella cartella del progetto, in questo ordine (gli asset embedded devono esistere prima di `go build`):

1. `go mod init {{MODULE}}` (+ `go mod edit -go=X.Y` se versione Go diversa)
2. `go get -tool github.com/a-h/templ/cmd/templ@latest` e `go get github.com/a-h/templ` (runtime importato dagli handler) (+ air, esbuild se scelti: `go get -tool ...@latest`; API: niente templ)
3. `go get github.com/joho/godotenv` e le dipendenze di logger, DB, migrazioni, sessioni, OAuth, Redis (vedi reference)
4. shadcn-templ: `init` + `add` (vedi `ui.md`), prima di scrivere le views
5. scrivi i file; JS vendored: scaricali in `web/static/js/`
6. tool frontend: target `tools` del task runner (Tailwind/Dart Sass/daisyUI) e/o `npm install`
7. `sqlc generate` se sqlc
8. target `generate` del task runner (templ, CSS, JS)
9. `go mod tidy && go vet ./... && go build ./... && go test ./...`
10. Smoke test (tipo API: quello di `api.md`): target `build` del task runner (crea `bin/app`), poi avvia `bin/app` in background su una porta libera (`PORT=...`), salva il PID (`$!`) per terminarlo dopo (non `pkill`), e con `curl` verifica:
    - `GET /` → 200 con "Hello, world!", CSS e `app.js` → 200, `POST /clicked` → 200 col frammento con "Hello, world!"
    - `GET /healthz` → 200 con la versione di `VERSION` (con DB anche `"db":"ok"`; DB fermato → 503)
    - `.env`: una variabile messa solo in `.env` (es. `PORT`) viene letta
    - `POST /clicked` con header `Sec-Fetch-Site: cross-site` → 403 (CSRF attivo)
    - con sessioni: la home con lo stesso cookie jar conta le visite
    - con login (avvia con `LOGIN_EMAIL`/`LOGIN_PASSWORD`): login giusto → 303 e `/account` 200; logout → `/account` 303 su `/login`; login sbagliato → 422
    - con auth esterna: avvia con credenziali finte (`<P>_CLIENT_ID=test`), `GET /auth/<p>` → 302 verso il provider con `state` e `code_challenge`; `GET /auth/<p>/callback?state=x&code=y` → 400. I provider OIDC fanno discovery all'avvio: senza rete vengono saltati, dillo. Clerk e Supabase: niente smoke test senza chiavi reali.
    - con `LOG_FILE=tmp/app.log`: il file contiene la riga `listening`
    Poi termina il processo. Servizi esterni (PostgreSQL, MySQL, MongoDB, Redis): avviali con `docker compose -f deploy/docker-compose.yml up -d <servizi>` se c'è compose e Docker gira; altrimenti salta lo smoke test e dillo.
11. Con compose e Docker attivo: target `up` del task runner (`docker compose -f deploy/docker-compose.yml up -d --build`), stesso smoke test sulla porta del container, poi target `down` (i volumi dei DB restano: `down -v` per ripartire da zero). Solo Dockerfile: `docker build -f deploy/Dockerfile .` deve passare.
12. `git init` se `git` è disponibile (nessun commit).

Se un passo fallisce, correggi la causa e riprova; non dichiarare il progetto pronto finché build, test e smoke test non passano.

## 9. Report finale

Breve: scelte fatte, versioni fissate, comando per avviare (`make dev` / `task dev` / `just dev`), cosa non è stato verificato.
