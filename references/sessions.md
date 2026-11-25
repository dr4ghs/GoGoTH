# Sessioni e login demo go-goth

`go get github.com/alexedwards/scs/v2`. Store secondo il DB (Redis, se scelto, ha la precedenza):

| DB | Store | `go get` | Riga in main |
|---|---|---|---|
| Redis (extra) | goredisstore | `github.com/alexedwards/scs/goredisstore` | `sm.Store = goredisstore.New(rdb)` |
| Nessuno | memstore (default) | — | nessuna, con commento `shortcut:` |
| SQLite | sqlite3store | `github.com/alexedwards/scs/sqlite3store` | `sm.Store = sqlite3store.New(conn)` |
| PostgreSQL | postgresstore | `github.com/alexedwards/scs/postgresstore` | `sm.Store = postgresstore.New(conn)` |
| MySQL/MariaDB | mysqlstore | `github.com/alexedwards/scs/mysqlstore` | `sm.Store = mysqlstore.New(conn)` |
| MongoDB | `db.MongoStore` custom | — | vedi `database-nosql.md` §1 |

Gli store SQL accettano il `*sql.DB` (driver qualsiasi: con SQLite funziona con modernc, niente CGO nel binario).
Il login è una **demo**: un solo utente da env, nessun DB richiesto. Prova sessione, rinnovo del token e route protetta; l'utente sostituirà `Authenticate` con il suo store utenti. Auth esterna (OAuth/OIDC, richiede un DB) si aggiunge sopra: `oauth.md`.

## Indice
1. Tabelle
2. Session manager in main
3. Demo: contatore visite
4. Login demo: auth.go, views, handlers, route
5. Test

---

## 1. Tabelle

Nella migrazione iniziale (o in `schema.sql` con `IF NOT EXISTS`). Con store Redis/Mongo o memstore non serve nulla.

SQLite (verificato):
```sql
CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BLOB NOT NULL,
    expiry REAL NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions(expiry);
```
PostgreSQL (verificato):
```sql
CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions (expiry);
```
MySQL/MariaDB:
```sql
CREATE TABLE sessions (
    token CHAR(43) COLLATE utf8mb4_bin PRIMARY KEY, -- token case-sensitive
    data BLOB NOT NULL,
    expiry TIMESTAMP(6) NOT NULL,
    INDEX sessions_expiry_idx (expiry) -- inline: MySQL non ha CREATE INDEX IF NOT EXISTS (serve con schema.sql all'avvio)
);
```
(verificato, anche con `migrations=none`)
Ricorda la DROP corrispondente nel Down/`.down.sql`.

---

## 2. Session manager

Blocco `[sessions]` del `main.go` unico (`templates.md` §3), con la riga `sm.Store` della tabella sopra. Senza DB né Redis, al posto di `sm.Store`:
```go
	// shortcut: sessioni in memoria (memstore), perse al riavvio e non condivise tra istanze; passare a uno store su DB/Redis in produzione.
```
`sm.LoadAndSave` avvolge il mux, dentro `CrossOriginProtection` (già nel `main.go` unico).
Aggiungi `COOKIE_SECURE=false` a `.env.example`.

---

## 3. Demo: contatore visite

È già nel `handlers.go` e nella `home.templ` unici (`templates.md` §2-§3, righe `[sessions]`): `Home` incrementa `visits` in sessione e la home la mostra.

---

## 4. Login demo (verificato)

Un solo utente, credenziali da `LOGIN_EMAIL` e `LOGIN_PASSWORD`. Se una delle due manca il login è disattivato: `GET /login` (200) mostra l'avviso, `POST /login` risponde 503 e nessuna route protetta è raggiungibile. In compose le variabili arrivano al container con l'`env_file` di `templates.md` §7. Niente password di default nel codice; in `.env.example`:
```
LOGIN_EMAIL=demo@example.com
LOGIN_PASSWORD=cambiami
```
Fuori scope (scrivilo nel README): utenti su DB, registrazione, hash delle password, reset, rate limiting.

### internal/auth/auth.go
```go
package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"os"

	"github.com/alexedwards/scs/v2"
)

const sessionKey = "userID"

var (
	ErrInvalidCredentials = errors.New("email o password non validi")
	ErrLoginDisabled      = errors.New("login non configurato: imposta LOGIN_EMAIL e LOGIN_PASSWORD")
)

// Auth è un login demo con un solo utente da env.
// shortcut: credenziali in env e in chiaro; sostituire Authenticate con uno store utenti (hash bcrypt/argon2) prima della produzione.
type Auth struct {
	email, password string
	sm              *scs.SessionManager
}

func New(sm *scs.SessionManager) *Auth {
	return &Auth{email: os.Getenv("LOGIN_EMAIL"), password: os.Getenv("LOGIN_PASSWORD"), sm: sm}
}

func (a *Auth) Enabled() bool { return a.email != "" && a.password != "" }

// Authenticate confronta in tempo costante e restituisce l'ID utente (qui l'email).
func (a *Auth) Authenticate(email, password string) (string, error) {
	if !a.Enabled() {
		return "", ErrLoginDisabled
	}
	okEmail := subtle.ConstantTimeCompare([]byte(email), []byte(a.email))
	okPass := subtle.ConstantTimeCompare([]byte(password), []byte(a.password))
	if okEmail&okPass != 1 {
		return "", ErrInvalidCredentials
	}
	return a.email, nil
}

// Login rinnova il token di sessione (contro session fixation) e salva l'utente.
func (a *Auth) Login(r *http.Request, userID string) error {
	if err := a.sm.RenewToken(r.Context()); err != nil {
		return err
	}
	a.sm.Put(r.Context(), sessionKey, userID)
	return nil
}

func (a *Auth) Logout(r *http.Request) error {
	if err := a.sm.RenewToken(r.Context()); err != nil {
		return err
	}
	a.sm.Remove(r.Context(), sessionKey)
	return nil
}

func (a *Auth) UserID(r *http.Request) string { return a.sm.GetString(r.Context(), sessionKey) }

func (a *Auth) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.UserID(r) == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
```

### views
`Layout(title string, loggedIn bool)` con navbar, subito dentro `<body>` (la home passa `d.LoggedIn`, `templates.md` §2). Classi Tailwind puro (verificato); con daisyUI, CSS puro, SCSS o shadcn-templ adatta le classi (tabella sotto).
```templ
			<nav class="flex items-center gap-2 border-b bg-white px-8 py-3 shadow-sm">
				<a href="/" class="mr-auto text-xl font-bold">{{NAME}}</a>
				if loggedIn {
					<a href="/account" class="rounded border px-3 py-1 text-sm">Account</a>
					<form method="post" action="/logout">
						<button class="rounded border px-3 py-1 text-sm">Esci</button>
					</form>
				} else {
					<a href="/login" class="rounded bg-blue-600 px-3 py-1 text-sm text-white">Accedi</a>
				}
			</nav>
```
`web/views/auth.templ`. `providers` sono i login esterni (`oauth.md` §6); senza auth esterna gli handler passano `nil`:
```templ
package views

templ AuthForm(title, action, email, errMsg string, providers []string) {
	@Layout(title, false) {
		<main class="mx-auto max-w-sm space-y-4 p-8">
			<form method="post" action={ templ.SafeURL(action) } class="space-y-4 rounded bg-white p-6 shadow">
				<h1 class="text-xl font-bold">{ title }</h1>
				if errMsg != "" {
					<div role="alert" class="rounded bg-red-100 p-2 text-red-800">{ errMsg }</div>
				}
				<input type="email" name="email" value={ email } required autocomplete="email" placeholder="Email" class="w-full rounded border p-2"/>
				<input type="password" name="password" required placeholder="Password" class="w-full rounded border p-2"/>
				<button class="rounded bg-blue-600 px-3 py-1 text-sm text-white">{ title }</button>
			</form>
			if len(providers) > 0 {
				<div class="flex flex-col gap-2">
					for _, p := range providers {
						<a href={ templ.SafeURL("/auth/" + p) } class="rounded border px-3 py-1 text-center text-sm">Accedi con { p }</a>
					}
				</div>
			}
		</main>
	}
}

templ Account(userID string) {
	@Layout("Account", true) {
		<main class="mx-auto max-w-xl p-8">
			<h1 class="text-2xl font-bold">Account</h1>
			<p>Sei autenticato come { userID }.</p>
		</main>
	}
}
```
Classi per le altre UI:
| Tailwind puro | daisyUI | CSS puro / SCSS (`frontend.md` §1, verificato) |
|---|---|---|
| `flex items-center gap-2 border-b bg-white px-8 py-3 shadow-sm` | `navbar bg-base-100 shadow-sm` | `<nav>` senza classe; link nome `class="brand"` |
| `rounded border px-3 py-1 text-sm` | `btn btn-sm` | `btn btn-secondary` |
| `rounded bg-blue-600 px-3 py-1 text-sm text-white` | `btn btn-sm btn-primary` | `btn btn-primary` |
| `space-y-4 rounded bg-white p-6 shadow` | `card bg-base-100 shadow card-body gap-4` | `card` sul `<form>` |
| `w-full rounded border p-2` | `input w-full` | `input` |
| `rounded bg-red-100 p-2 text-red-800` | `alert alert-error` | `alert` |

Con CSS puro le altre utility (`mx-auto`, `max-w-*`, `p-8`, `space-y-*`) diventano `class="container"` su `<main>`. `.btn` da solo non ha sfondo: usa sempre `btn-primary` o `btn-secondary`. shadcn-templ: componenti `button`/`card` (+ `shadcn-templ add input alert`).

I form sono POST classici (niente HTMX): redirect 303 dopo il login, 422 con il form ripopolato in caso di errore.

### internal/handlers/handlers.go
In fondo al `handlers.go` unico (`templates.md` §3; `Handler` ha già `auth`, `render` prende lo status); aggiungi `errors` al blocco import esistente (`auth` c'è già con `[login]`):
```go
func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.loginForm(w, r, http.StatusOK, "", "")
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	id, err := h.auth.Authenticate(email, r.FormValue("password"))
	switch {
	case errors.Is(err, auth.ErrLoginDisabled):
		h.loginForm(w, r, http.StatusServiceUnavailable, email, err.Error())
	case err != nil:
		h.loginForm(w, r, http.StatusUnprocessableEntity, email, auth.ErrInvalidCredentials.Error())
	default:
		h.loginAndRedirect(w, r, id)
	}
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.Logout(r); err != nil {
		slog.Error("logout", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) Account(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, views.Account(h.auth.UserID(r)))
}

// loginForm: con auth esterna passa h.auth.ProviderNames() al posto di nil (oauth.md §6).
func (h *Handler) loginForm(w http.ResponseWriter, r *http.Request, status int, email, msg string) {
	if msg == "" && !h.auth.Enabled() {
		msg = auth.ErrLoginDisabled.Error()
	}
	render(w, r, status, views.AuthForm("Accedi", "/login", email, msg, nil))
}

func (h *Handler) loginAndRedirect(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.auth.Login(r, id); err != nil {
		slog.Error("session", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}
```
Route: blocco `[login]` del `main.go` unico.

---

## 5. Test

Il test base con sessioni è nel `handlers_test.go` unico (`templates.md` §4). Con login aggiungi (verificato), credenziali da `t.Setenv` prima di `auth.New`:
```go
func TestLogin(t *testing.T) {
	t.Setenv("LOGIN_EMAIL", "demo@example.com")
	t.Setenv("LOGIN_PASSWORD", "secret")
	sm := scs.New()
	h := handlers.New(hello, sm, auth.New(sm)) // hello: la funzione finta del test unico
	for _, tc := range []struct {
		body string
		want int
	}{
		{"email=demo@example.com&password=secret", http.StatusSeeOther},
		{"email=demo@example.com&password=wrong", http.StatusUnprocessableEntity},
	} {
		req := httptest.NewRequest("POST", "/login", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		sm.LoadAndSave(http.HandlerFunc(h.Login)).ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s = %d, want %d", tc.body, rec.Code, tc.want)
		}
	}
}
```
