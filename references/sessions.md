# go-goth sessions and demo login

`go get github.com/alexedwards/scs/v2`. Store depending on the DB (Redis, if chosen, takes precedence):

| DB | Store | `go get` | Line in main |
|---|---|---|---|
| Redis (extra) | goredisstore | `github.com/alexedwards/scs/goredisstore` | `sm.Store = goredisstore.New(rdb)` |
| None | memstore (default) | — | none, with a `shortcut:` comment |
| SQLite | sqlite3store | `github.com/alexedwards/scs/sqlite3store` | `sm.Store = sqlite3store.New(conn)` |
| PostgreSQL | postgresstore | `github.com/alexedwards/scs/postgresstore` | `sm.Store = postgresstore.New(conn)` |
| MySQL/MariaDB | mysqlstore | `github.com/alexedwards/scs/mysqlstore` | `sm.Store = mysqlstore.New(conn)` |
| MongoDB | custom `db.MongoStore` | — | see `database-nosql.md` §1 |

SQL stores accept the `*sql.DB` (any driver: with SQLite it works with modernc, no CGO in the binary).
The login is a **demo**: a single user from env, no DB required. It proves the session, token renewal and a protected route; the user will replace `Authenticate` with their own user store. External auth (OAuth/OIDC, requires a DB) goes on top: `oauth.md`.

## Index
1. Tables
2. Session manager in main
3. Demo: visit counter
4. Demo login: auth.go, views, handlers, routes
5. Tests

---

## 1. Tables

In the initial migration (or in `schema.sql` with `IF NOT EXISTS`). With a Redis/Mongo store or memstore nothing is needed.

SQLite:
```sql
CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BLOB NOT NULL,
    expiry REAL NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions(expiry);
```
PostgreSQL:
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
    token CHAR(43) COLLATE utf8mb4_bin PRIMARY KEY, -- case-sensitive token
    data BLOB NOT NULL,
    expiry TIMESTAMP(6) NOT NULL,
    INDEX sessions_expiry_idx (expiry) -- inline: MySQL has no CREATE INDEX IF NOT EXISTS (needed with schema.sql at startup)
);
```
Remember the matching DROP in the Down/`.down.sql`.

---

## 2. Session manager

The `[sessions]` block of the single `main.go` (`templates.md` §3), with the `sm.Store` line from the table above. Without a DB or Redis, instead of `sm.Store`:
```go
	// shortcut: in-memory sessions (memstore), lost on restart and not shared between instances; switch to a DB/Redis store in production.
```
`sm.LoadAndSave` wraps the mux, inside `CrossOriginProtection` (already in the single `main.go`).
Add `COOKIE_SECURE=false` to `.env.example`.

---

## 3. Demo: visit counter

It's already in the single `handlers.go` and `home.templ` (`templates.md` §2-§3, `[sessions]` lines): `Home` increments `visits` in the session and the home page shows it.

---

## 4. Demo login

A single user, credentials from `LOGIN_EMAIL` and `LOGIN_PASSWORD`. If either is missing the login is disabled: `GET /login` (200) shows the notice, `POST /login` answers 503 and no protected route is reachable. In compose the variables reach the container through the `env_file` in `templates.md` §7. No default password in the code; in `.env.example`:
```
LOGIN_EMAIL=demo@example.com
LOGIN_PASSWORD=changeme
```
Out of scope (say so in the README): users in a DB, sign-up, password hashing, reset, rate limiting.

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
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrLoginDisabled      = errors.New("login not configured: set LOGIN_EMAIL and LOGIN_PASSWORD")
)

// Auth is a demo login with a single user from env.
// shortcut: plaintext credentials in env; replace Authenticate with a user store (bcrypt/argon2 hashes) before production.
type Auth struct {
	email, password string
	sm              *scs.SessionManager
}

func New(sm *scs.SessionManager) *Auth {
	return &Auth{email: os.Getenv("LOGIN_EMAIL"), password: os.Getenv("LOGIN_PASSWORD"), sm: sm}
}

func (a *Auth) Enabled() bool { return a.email != "" && a.password != "" }

// Authenticate compares in constant time and returns the user ID (here the email).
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

// Login renews the session token (against session fixation) and stores the user.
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
`Layout(title string, loggedIn bool)` with a navbar, right inside `<body>` (the home page passes `d.LoggedIn`, `templates.md` §2). Plain Tailwind classes; with daisyUI, plain CSS, SCSS or shadcn-templ adapt the classes (table below).
```templ
			<nav class="flex items-center gap-2 border-b bg-white px-8 py-3 shadow-sm">
				<a href="/" class="mr-auto text-xl font-bold">{{NAME}}</a>
				if loggedIn {
					<a href="/account" class="rounded border px-3 py-1 text-sm">Account</a>
					<form method="post" action="/logout">
						<button class="rounded border px-3 py-1 text-sm">Sign out</button>
					</form>
				} else {
					<a href="/login" class="rounded bg-blue-600 px-3 py-1 text-sm text-white">Sign in</a>
				}
			</nav>
```
`web/views/auth.templ`. `providers` are the external logins (`oauth.md` §6); without external auth the handlers pass `nil`:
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
						<a href={ templ.SafeURL("/auth/" + p) } class="rounded border px-3 py-1 text-center text-sm">Sign in with { p }</a>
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
			<p>You are signed in as { userID }.</p>
		</main>
	}
}
```
Classes for the other UIs:
| Plain Tailwind | daisyUI | Plain CSS / SCSS (`frontend.md` §1) |
|---|---|---|
| `flex items-center gap-2 border-b bg-white px-8 py-3 shadow-sm` | `navbar bg-base-100 shadow-sm` | `<nav>` without a class; name link `class="brand"` |
| `rounded border px-3 py-1 text-sm` | `btn btn-sm` | `btn btn-secondary` |
| `rounded bg-blue-600 px-3 py-1 text-sm text-white` | `btn btn-sm btn-primary` | `btn btn-primary` |
| `space-y-4 rounded bg-white p-6 shadow` | `card bg-base-100 shadow card-body gap-4` | `card` on the `<form>` |
| `w-full rounded border p-2` | `input w-full` | `input` |
| `rounded bg-red-100 p-2 text-red-800` | `alert alert-error` | `alert` |

With plain CSS the other utilities (`mx-auto`, `max-w-*`, `p-8`, `space-y-*`) become `class="container"` on `<main>`. `.btn` alone has no background: always use `btn-primary` or `btn-secondary`. shadcn-templ: `button`/`card` components (+ `shadcn-templ add input alert`).

The forms are classic POSTs (no HTMX): 303 redirect after login, 422 with the form refilled on error.

### internal/handlers/handlers.go
At the bottom of the single `handlers.go` (`templates.md` §3; `Handler` already has `auth`, `render` takes the status); add `errors` to the existing import block (`auth` is already there with `[login]`):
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

// loginForm: with external auth pass h.auth.ProviderNames() instead of nil (oauth.md §6).
func (h *Handler) loginForm(w http.ResponseWriter, r *http.Request, status int, email, msg string) {
	if msg == "" && !h.auth.Enabled() {
		msg = auth.ErrLoginDisabled.Error()
	}
	render(w, r, status, views.AuthForm("Sign in", "/login", email, msg, nil))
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
Routes: the `[login]` block of the single `main.go`.

---

## 5. Tests

The base test with sessions is in the single `handlers_test.go` (`templates.md` §4). With login add, credentials from `t.Setenv` before `auth.New`:
```go
func TestLogin(t *testing.T) {
	t.Setenv("LOGIN_EMAIL", "demo@example.com")
	t.Setenv("LOGIN_PASSWORD", "secret")
	sm := scs.New()
	h := handlers.New(hello, sm, auth.New(sm)) // hello: the fake function from the single test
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
