# Sessioni e login go-goth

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
Login richiede un DB (il questionario non lo offre senza). Auth esterna (OAuth/OIDC) si aggiunge sopra il login: `oauth.md`.

## Indice
1. Tabelle
2. Session manager in main (per router)
3. Demo: contatore visite
4. Login: UserStore, auth.go, views, handlers, route
5. Test

---

## 1. Tabelle

Nella migrazione iniziale (o in `schema.sql` con `IF NOT EXISTS`). Con store Redis/Mongo la tabella `sessions` non serve.

SQLite (verificato):
```sql
CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BLOB NOT NULL,
    expiry REAL NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions(expiry);

-- solo login
CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash BLOB NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```
PostgreSQL (sessions verificato):
```sql
CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions (expiry);

-- solo login
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```
MySQL/MariaDB:
```sql
CREATE TABLE sessions (
    token CHAR(43) COLLATE utf8mb4_bin PRIMARY KEY, -- token case-sensitive
    data BLOB NOT NULL,
    expiry TIMESTAMP(6) NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions (expiry);

-- solo login
CREATE TABLE users (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARBINARY(255) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```
Ricorda le DROP corrispondenti nel Down/`.down.sql`.

---

## 2. Session manager

In `main`, dopo l'apertura del DB:
```go
	sm := scs.New()
	sm.Store = sqlite3store.New(conn) // vedi tabella store
	sm.Lifetime = 24 * time.Hour
	sm.Cookie.Secure = os.Getenv("COOKIE_SECURE") == "true" // true in produzione (HTTPS)
```
Senza DB, al posto di `sm.Store`:
```go
	// shortcut: sessioni in memoria (memstore), perse al riavvio e non condivise tra istanze; passare a uno store su DB/Redis in produzione.
```

Ordine in main (verificato con preset standard): `db.Open` → `scs.New()` + store → `auth.New(users, sm)` → `handlers.New(conn, sm, a)` → router (con `/healthz`, static e route) → middleware.

Middleware, con CrossOriginProtection sempre più esterno:
- stdlib / chi: `handler := http.NewCrossOriginProtection().Handler(sm.LoadAndSave(mux))` (chi: `r` al posto di `mux`)
- echo (verificato):
  ```go
	e.Use(echo.WrapMiddleware(http.NewCrossOriginProtection().Handler))
	e.Use(middleware.Logger(), middleware.Recover())
	e.Use(echo.WrapMiddleware(sm.LoadAndSave))
  ```

Aggiungi `COOKIE_SECURE=false` a `.env.example`.

---

## 3. Demo: contatore visite

`Handler` riceve `sm *scs.SessionManager` (`New(db, sm)` o `New(sm)` senza DB).

stdlib / chi:
```go
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	visits := h.sm.GetInt(r.Context(), "visits") + 1
	h.sm.Put(r.Context(), "visits", visits)
	render(w, r, views.Home(visits))
}
```
echo:
```go
func (h *Handler) Home(c echo.Context) error {
	ctx := c.Request().Context()
	visits := h.sm.GetInt(ctx, "visits") + 1
	h.sm.Put(ctx, "visits", visits)
	return render(c, views.Home(visits))
}
```
`web/views/home.templ`: `templ Home(visits int)`, `import "strconv"` e sotto il titolo:
```templ
			<p>Visite in questa sessione: { strconv.Itoa(visits) }</p>
```

---

## 4. Login (logica verificata con chi + SQLite)

`go get golang.org/x/crypto/bcrypt`. Fuori scope (scrivilo nel README): reset password, verifica email, rate limiting sui tentativi.

`auth` non conosce il DB: dipende da `UserStore`. L'ID utente è una stringa (int SQL formattato o ObjectID Mongo), così la sessione e le view sono uguali per ogni motore.

### internal/auth/auth.go
```go
package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"
	"golang.org/x/crypto/bcrypt"
)

const sessionKey = "userID"

var (
	ErrInvalidCredentials = errors.New("email o password non validi")
	ErrWeakPassword       = errors.New("la password deve avere almeno 8 caratteri")
	ErrInvalidEmail       = errors.New("email non valida")
	ErrUserNotFound       = errors.New("utente non trovato") // ritornato da UserStore.UserByEmail
)

// UserStore è il punto di estensione per i motori DB (SQL, MongoDB, ...).
type UserStore interface {
	CreateUser(ctx context.Context, email string, hash []byte) (id string, err error)
	UserByEmail(ctx context.Context, email string) (id string, hash []byte, err error)
}

type Auth struct {
	users UserStore
	sm    *scs.SessionManager
}

func New(users UserStore, sm *scs.SessionManager) *Auth { return &Auth{users: users, sm: sm} }

func normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Register crea l'utente. Un'email già usata ritorna l'errore del vincolo unique del DB.
func (a *Auth) Register(ctx context.Context, email, password string) (string, error) {
	email = normalize(email)
	if !strings.Contains(email, "@") {
		return "", ErrInvalidEmail
	}
	if len(password) < 8 {
		return "", ErrWeakPassword
	}
	if len(password) > 72 { // limite di bcrypt
		return "", ErrInvalidCredentials
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return a.users.CreateUser(ctx, email, hash)
}

func (a *Auth) Authenticate(ctx context.Context, email, password string) (string, error) {
	id, hash, err := a.users.UserByEmail(ctx, normalize(email))
	if errors.Is(err, ErrUserNotFound) {
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return "", ErrInvalidCredentials
	}
	return id, nil
}

// Login rinnova il token di sessione (contro session fixation) e salva l'utente.
func (a *Auth) Login(ctx context.Context, userID string) error {
	if err := a.sm.RenewToken(ctx); err != nil {
		return err
	}
	a.sm.Put(ctx, sessionKey, userID)
	return nil
}

func (a *Auth) Logout(ctx context.Context) error {
	if err := a.sm.RenewToken(ctx); err != nil {
		return err
	}
	a.sm.Remove(ctx, sessionKey)
	return nil
}

func (a *Auth) UserID(ctx context.Context) string { return a.sm.GetString(ctx, sessionKey) }

func (a *Auth) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.UserID(r.Context()) == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
```

### internal/auth/sqlusers.go (SQL: database/sql diretto, anche con sqlc)
```go
package auth

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

type SQLUsers struct{ DB *sql.DB }

func (s SQLUsers) CreateUser(ctx context.Context, email string, hash []byte) (string, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx,
		`INSERT INTO users (email, password_hash) VALUES (?, ?) RETURNING id`, email, hash).Scan(&id) // [PostgreSQL] $1, $2
	return strconv.FormatInt(id, 10), err
}

func (s SQLUsers) UserByEmail(ctx context.Context, email string) (string, []byte, error) {
	var id int64
	var hash []byte
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, password_hash FROM users WHERE email = ?`, email).Scan(&id, &hash) // [PostgreSQL] $1
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrUserNotFound
	}
	return strconv.FormatInt(id, 10), hash, err
}
```
PostgreSQL (verificato), query complete:
```go
	`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`
	`SELECT id, password_hash FROM users WHERE email = $1`
```
MySQL/MariaDB, niente RETURNING:
```go
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users (email, password_hash) VALUES (?, ?)`, email, hash)
	if err != nil {
		return "", err
	}
	id, err := res.LastInsertId()
	return strconv.FormatInt(id, 10), err
```

### internal/auth/mongousers.go (MongoDB)
```go
package auth

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type MongoUsers struct{ C *mongo.Collection } // database.Collection("users"), indice unique su email in db.Connect

func (s MongoUsers) CreateUser(ctx context.Context, email string, hash []byte) (string, error) {
	res, err := s.C.InsertOne(ctx, bson.M{"email": email, "password_hash": hash, "created_at": time.Now()})
	if err != nil {
		return "", err
	}
	return res.InsertedID.(bson.ObjectID).Hex(), nil
}

func (s MongoUsers) UserByEmail(ctx context.Context, email string) (string, []byte, error) {
	var u struct {
		ID   bson.ObjectID `bson:"_id"`
		Hash []byte        `bson:"password_hash"`
	}
	err := s.C.FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil, ErrUserNotFound
	}
	return u.ID.Hex(), u.Hash, err
}
```

In main: `a := auth.New(auth.SQLUsers{DB: conn}, sm)` (Mongo: `auth.MongoUsers{C: mdb.Collection("users")}`).

### views
`Layout(title string, loggedIn bool)` con navbar; aggiorna le chiamate (`Home(visits int, loggedIn bool)`). Esempio con classi daisyUI (con Tailwind puro / CSS / shadcn-templ adatta le classi):
```templ
			<nav class="navbar bg-base-100 shadow-sm">
				<a href="/" class="btn btn-ghost text-xl">{{NAME}}</a>
				<div class="ml-auto flex gap-2">
					if loggedIn {
						<a href="/account" class="btn btn-sm">Account</a>
						<form method="post" action="/logout">
							<button class="btn btn-sm btn-outline">Esci</button>
						</form>
					} else {
						<a href="/login" class="btn btn-sm">Accedi</a>
						<a href="/register" class="btn btn-sm btn-primary">Registrati</a>
					}
				</div>
			</nav>
```
`web/views/auth.templ`:
```templ
package views

templ AuthForm(title, action, email, errMsg string) {
	@Layout(title, false) {
		<main class="mx-auto max-w-sm p-8">
			<form method="post" action={ templ.SafeURL(action) } class="card bg-base-100 shadow">
				<div class="card-body gap-4">
					<h1 class="card-title">{ title }</h1>
					if errMsg != "" {
						<div role="alert" class="alert alert-error">{ errMsg }</div>
					}
					<input type="email" name="email" value={ email } required autocomplete="email" placeholder="Email" class="input w-full"/>
					<input type="password" name="password" required minlength="8" placeholder="Password" class="input w-full"/>
					<button class="btn btn-primary">{ title }</button>
				</div>
			</form>
		</main>
	}
}

templ Account(userID string) {
	@Layout("Account", true) {
		<main class="mx-auto max-w-xl p-8">
			<h1 class="text-2xl font-bold">Account</h1>
			<p>Sei autenticato come utente #{ userID }.</p>
		</main>
	}
}
```
Con Tailwind puro (`ui=none`, verificato) sostituisci le classi daisyUI:
| daisyUI | Tailwind puro |
|---|---|
| `navbar bg-base-100 shadow-sm` | `flex items-center gap-2 border-b bg-white px-8 py-3 shadow-sm` |
| `btn btn-sm`, `btn btn-sm btn-outline`, `btn btn-ghost` | `rounded border px-3 py-1 text-sm` |
| `btn btn-primary`, `btn btn-sm btn-primary` | `rounded bg-blue-600 px-3 py-1 text-sm text-white` |
| `card bg-base-100 shadow` + `card-body gap-4` | `space-y-4 rounded bg-white p-6 shadow` |
| `input w-full` | `w-full rounded border p-2` |
| `alert alert-error` | `rounded bg-red-100 p-2 text-red-800` |

CSS puro e SCSS: classi in `frontend.md` §1 (in SCSS stesse regole). shadcn-templ: componenti `button`/`card` (+ `shadcn-templ add input alert`).

I form sono POST classici (niente HTMX): redirect 303 dopo login, 422 con il form ripopolato in caso di errore.

### internal/handlers/handlers.go (stdlib / chi)
`Handler` riceve anche `auth *auth.Auth`; `render` prende lo status:
```go
func New(db *sql.DB, sm *scs.SessionManager, a *auth.Auth) *Handler {
	return &Handler{db: db, q: store.New(db), sm: sm, auth: a} // q solo con sqlc; Mongo: *mongo.Database al posto di db
}

func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	visits := h.sm.GetInt(r.Context(), "visits") + 1
	h.sm.Put(r.Context(), "visits", visits)
	render(w, r, http.StatusOK, views.Home(visits, h.auth.UserID(r.Context()) != ""))
}

func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, views.AuthForm("Accedi", "/login", "", ""))
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	email, password := r.FormValue("email"), r.FormValue("password")
	id, err := h.auth.Authenticate(r.Context(), email, password)
	if err != nil {
		if !errors.Is(err, auth.ErrInvalidCredentials) {
			slog.Error("login", "err", err)
		}
		render(w, r, http.StatusUnprocessableEntity, views.AuthForm("Accedi", "/login", email, auth.ErrInvalidCredentials.Error()))
		return
	}
	h.loginAndRedirect(w, r, id)
}

func (h *Handler) RegisterPage(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, views.AuthForm("Registrati", "/register", "", ""))
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	email, password := r.FormValue("email"), r.FormValue("password")
	id, err := h.auth.Register(r.Context(), email, password)
	if err != nil {
		msg := "registrazione non riuscita"
		if errors.Is(err, auth.ErrWeakPassword) || errors.Is(err, auth.ErrInvalidEmail) {
			msg = err.Error()
		} else {
			slog.Warn("register", "err", err)
		}
		render(w, r, http.StatusUnprocessableEntity, views.AuthForm("Registrati", "/register", email, msg))
		return
	}
	h.loginAndRedirect(w, r, id)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.Logout(r.Context()); err != nil {
		slog.Error("logout", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) Account(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, views.Account(h.auth.UserID(r.Context())))
}

func (h *Handler) loginAndRedirect(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.auth.Login(r.Context(), id); err != nil {
		slog.Error("session", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("render", "err", err)
	}
}
```
Il messaggio d'errore del login è sempre lo stesso: non rivela se l'email esiste.

### internal/handlers/handlers.go (echo, verificato con MongoDB + Redis)
```go
package handlers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
	"github.com/alexedwards/scs/v2"
	"github.com/labstack/echo/v4"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"{{MODULE}}/internal/auth"
	"{{MODULE}}/web/views"
)

type Handler struct {
	db   *mongo.Database // SQL: *sql.DB (+ q *store.Queries con sqlc)
	sm   *scs.SessionManager
	auth *auth.Auth
}

func New(db *mongo.Database, sm *scs.SessionManager, a *auth.Auth) *Handler {
	return &Handler{db: db, sm: sm, auth: a}
}

func (h *Handler) loggedIn(c echo.Context) bool { return h.auth.UserID(c.Request().Context()) != "" }

func (h *Handler) Home(c echo.Context) error {
	ctx := c.Request().Context()
	visits := h.sm.GetInt(ctx, "visits") + 1
	h.sm.Put(ctx, "visits", visits)
	return render(c, http.StatusOK, views.Home(visits, h.loggedIn(c)))
}

func (h *Handler) Clicked(c echo.Context) error { return render(c, http.StatusOK, views.Clicked()) }

func (h *Handler) LoginPage(c echo.Context) error {
	return render(c, http.StatusOK, views.AuthForm("Accedi", "/login", "", ""))
}

func (h *Handler) Login(c echo.Context) error {
	email, password := c.FormValue("email"), c.FormValue("password")
	id, err := h.auth.Authenticate(c.Request().Context(), email, password)
	if err != nil {
		if !errors.Is(err, auth.ErrInvalidCredentials) {
			slog.Error("login", "err", err)
		}
		return render(c, http.StatusUnprocessableEntity, views.AuthForm("Accedi", "/login", email, auth.ErrInvalidCredentials.Error()))
	}
	return h.loginAndRedirect(c, id)
}

func (h *Handler) RegisterPage(c echo.Context) error {
	return render(c, http.StatusOK, views.AuthForm("Registrati", "/register", "", ""))
}

func (h *Handler) Register(c echo.Context) error {
	email, password := c.FormValue("email"), c.FormValue("password")
	id, err := h.auth.Register(c.Request().Context(), email, password)
	if err != nil {
		msg := "registrazione non riuscita"
		if errors.Is(err, auth.ErrWeakPassword) || errors.Is(err, auth.ErrInvalidEmail) {
			msg = err.Error()
		} else {
			slog.Warn("register", "err", err)
		}
		return render(c, http.StatusUnprocessableEntity, views.AuthForm("Registrati", "/register", email, msg))
	}
	return h.loginAndRedirect(c, id)
}

func (h *Handler) Logout(c echo.Context) error {
	if err := h.auth.Logout(c.Request().Context()); err != nil {
		slog.Error("logout", "err", err)
	}
	return c.Redirect(http.StatusSeeOther, "/")
}

func (h *Handler) Account(c echo.Context) error {
	return render(c, http.StatusOK, views.Account(h.auth.UserID(c.Request().Context())))
}

func (h *Handler) loginAndRedirect(c echo.Context, id string) error {
	if err := h.auth.Login(c.Request().Context(), id); err != nil {
		slog.Error("session", "err", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
	}
	return c.Redirect(http.StatusSeeOther, "/account")
}

func render(c echo.Context, status int, cmp templ.Component) error {
	c.Response().Header().Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
	c.Response().WriteHeader(status)
	return cmp.Render(c.Request().Context(), c.Response())
}
```

### Route
chi:
```go
	r.Get("/login", h.LoginPage)
	r.Post("/login", h.Login)
	r.Get("/register", h.RegisterPage)
	r.Post("/register", h.Register)
	r.Post("/logout", h.Logout)
	r.With(a.RequireAuth).Get("/account", h.Account)
```
stdlib: `mux.HandleFunc("GET /login", h.LoginPage)` ecc., e `mux.Handle("GET /account", a.RequireAuth(http.HandlerFunc(h.Account)))`.
echo:
```go
	e.GET("/login", h.LoginPage)
	e.POST("/login", h.Login)
	e.GET("/register", h.RegisterPage)
	e.POST("/register", h.Register)
	e.POST("/logout", h.Logout)
	e.GET("/account", h.Account, echo.WrapMiddleware(a.RequireAuth))
```

---

## 5. Test

Con sessioni il test passa dal middleware, con uno `scs.New()` in memoria:
```go
	sm := scs.New() // memstore: basta per i test
	h := handlers.New(nil, sm) // senza DB: handlers.New(sm)
	// ...
	sm.LoadAndSave(tc.fn).ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
```
Con login, un `UserStore` finto in memoria nel test evita il DB:
```go
type memUsers struct{ m map[string][]byte }

func (u *memUsers) CreateUser(_ context.Context, email string, hash []byte) (string, error) {
	u.m[email] = hash
	return email, nil
}

func (u *memUsers) UserByEmail(_ context.Context, email string) (string, []byte, error) {
	h, ok := u.m[email]
	if !ok {
		return "", nil, auth.ErrUserNotFound
	}
	return email, h, nil
}
```
`a := auth.New(&memUsers{m: map[string][]byte{}}, sm)`, `h := handlers.New(nil, sm, a)`; aggiungi un test register → login con il cookie jar (`httptest.NewServer` sul router completo, se il main espone una funzione che lo costruisce) oppure chiamando `a.Register`/`a.Authenticate` direttamente.
echo: `e.Use(echo.WrapMiddleware(sm.LoadAndSave))` prima delle route nel test; con login registra anche `e.POST("/login", h.Login)` e verifica che un utente sconosciuto dia 422 con "non validi" (richiesta con `Content-Type: application/x-www-form-urlencoded`).
