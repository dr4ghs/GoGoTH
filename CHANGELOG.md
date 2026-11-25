# Changelog

Formato: [Keep a Changelog](https://keepachangelog.com/it/1.1.0/). Versioni: [SemVer](https://semver.org/lang/it/).

## [0.1.0] - 2026-11-25

Prima versione pubblica.

### Added
- **Chiavi `name=`, `module=`, `preset=`.** Nome e module si passano anche come chiavi, oltre che posizionali. `preset=standard|minimal|api` fissa solo il core del progetto; le altre domande restano, con il valore del preset come opzione consigliata.
- **Domanda Logger** (`logger=slog|zerolog|zap|charm`, più un logger a scelta dell'utente). Il log va sempre a schermo; con `LOG_FILE` anche su file con rotazione (lumberjack). Si regola con `LOG_LEVEL` e `LOG_FORMAT`. zerolog, zap e charm sono collegati a `slog`; charm richiede Go ≥ 1.26.
- **Domanda Static** (`static=embed|disk|hybrid`). `hybrid` usa embed in produzione e legge da disco con `-tags dev` (air).
- **Auth esterna** (`oauth=`), disponibile con login demo e un database:
  - Google, GitHub, Microsoft, Auth0, Keycloak, OIDC generico, Clerk (SDK + Clerk JS) e Supabase (SDK, PKCE);
  - `state` + PKCE, `nonce` OIDC, collegamento account solo con email verificata;
  - tabelle `users` / `identities`. Reference `references/oauth.md`.
- **Target `up`/`down`** nel task runner per compose.
- **Install da GitHub**: `.claude-plugin/marketplace.json`, `README.md`, `LICENSE` (MIT), `CHANGELOG.md`.

### Changed
- **Struttura del progetto generato**:
  - `web/` per il frontend (`views`, `components`, `utils`, `src`, `scss`, `static`);
  - `internal/` per il backend (`handlers`, `logger`, `db`, `store`, `cache`, `auth`);
  - `deploy/` per `Dockerfile`, `Dockerfile.dockerignore` e `docker-compose.yml`. Il compose ha `name:` esplicito e `context: ..`; i comandi sono `docker compose -f deploy/docker-compose.yml`.
- **Preset** `/go-goth:standard|minimal|api`: ora sono alias di `/go-goth preset=<x>` e fanno domande sulle scelte non core; con `-y` non chiedono nulla.
- **Preset standard**: il core usa `sessions=sessions` (prima `login`).
- **Module path**: lo username viene da `gh api user`, poi `git config github.user`, poi `git config user.name` (solo se senza spazi).
- **Login**: ridotto a demo con un solo utente da `LOGIN_EMAIL`/`LOGIN_PASSWORD`, senza database. Il confronto è in tempo costante e il token di sessione viene rinnovato; se le variabili mancano il login è disattivato.
- **Compose**: `env_file` opzionale (`required: false`) per le variabili OAuth.

### Removed
- **Router chi ed echo**, insieme alla domanda Router e alla chiave `router=`: si usa sempre `net/http` `ServeMux`.
- **Login completo**: registrazione, bcrypt, tabella `users` con password e store utenti SQL/Mongo per il login con password.

### Fixed
- **Rimandi e codice nei reference**: rimandi di sezione errati, snippet di `main` senza `version`/`/healthz`, firme di `handlers.New` e `AuthForm` incoerenti tra i reference.
- **Ordine dei passi**: shadcn-templ `init`/`add` viene eseguito prima di scrivere le views.
- **Dockerfile webpack con `lang=js`**: copiava un `tsconfig.json` inesistente.
- **Elenco dei placeholder** completo; `{{GO_VERSION}}` è la versione Go scelta.
- **Tabella `sessions` su MySQL**: l'indice è ora inline, così `schema.sql` regge il secondo avvio (MySQL non ha `CREATE INDEX IF NOT EXISTS`).
- **JS senza bundler**: documentato come si produce `app.js` (copia in `generate`, air e Dockerfile).
- **Dockerfile SCSS**: aggiunto lo snippet per scaricare Dart Sass.
- **Tailwind npm senza webpack**: aggiunto il `package.json` mancante.
- **daisyUI con Taskfile**: `status:` corretto in `tools`.
- **API**: `.air.toml` esplicito.
- **Compose**: sempre con `env_file` opzionale, così `LOGIN_*`, OAuth e `LOG_*` arrivano al container.

[0.1.0]: https://github.com/dr4ghs/go-goth/releases/tag/v0.1.0
