# Auth esterna go-goth (`oauth=...`)

Si aggiunge sopra il login demo di `sessions.md` §4 (richiede `sessions=login`) e **richiede un DB**: tabelle `users (id, email)` e `identities (provider, subject, user_id)`, stessa sessione. Ogni provider ha due route: `GET /auth/{provider}` (manda al provider) e `GET /auth/{provider}/callback` (ritorno). Il login esterno chiama lo stesso `auth.Login` del login demo; la pagina `/login` mostra un pulsante per provider.

| `oauth=` | Libreria | Env |
|---|---|---|
| `google` | go-oidc (issuer `https://accounts.google.com`) | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` |
| `github` | x/oauth2 + API `/user`, `/user/emails` (GitHub non è OIDC) | `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` |
| `microsoft` | go-oidc (issuer `https://login.microsoftonline.com/<tenant>/v2.0`) | `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET`, `MICROSOFT_TENANT` |
| `auth0` | go-oidc (issuer `https://<domain>/`) | `AUTH0_CLIENT_ID`, `AUTH0_CLIENT_SECRET`, `AUTH0_DOMAIN` |
| `keycloak` | go-oidc (issuer `https://<host>/realms/<realm>`) | `KEYCLOAK_CLIENT_ID`, `KEYCLOAK_CLIENT_SECRET`, `KEYCLOAK_ISSUER` |
| `oidc` | go-oidc, issuer qualsiasi (Authentik, Zitadel, Dex…) | `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_ISSUER` |
| `supabase` | SDK `github.com/supabase-community/auth-go` (PKCE) | `SUPABASE_PROJECT_REF`, `SUPABASE_ANON_KEY`, `SUPABASE_PROVIDER` |
| `clerk` | SDK `github.com/clerk/clerk-sdk-go/v2` + Clerk JS | `CLERK_PUBLISHABLE_KEY`, `CLERK_SECRET_KEY` |

Più `OAUTH_REDIRECT_BASE` (default `http://localhost:8080`): base dei callback da registrare presso il provider (`<base>/auth/<provider>/callback`).

`go get golang.org/x/oauth2 github.com/coreos/go-oidc/v3` (+ gli SDK di Supabase/Clerk se scelti). Al momento della generazione controlla con `go doc` che le API usate sotto esistano ancora.

Sicurezza, già nel codice: `state` + PKCE (S256) in sessione, `nonce` per OIDC, ID token verificato da go-oidc. Un account esistente viene collegato per email **solo** se il provider dichiara l'email verificata; altrimenti il login esterno è rifiutato con un messaggio.
Verificato: compilazione di tutto il codice, collegamento identità su SQLite, flusso `state`/PKCE di GitHub con `httptest`, preset standard + `oauth=github,google` su PostgreSQL in compose (redirect con `state`/PKCE/`nonce`, callback con `state` errato → 400, provider ignoto → 404). Non verificato end-to-end con credenziali reali; Clerk e Supabase solo compilati.

## Indice
1. Tabelle
2. auth.go: identità
3. oauth.go: provider OAuth2/OIDC
4. supabase.go, clerk.go
5. Store SQL / Mongo
6. Handler, route, views
7. Wiring in main, env
8. Test

---

## 1. Tabelle

Nella migrazione iniziale. `users` contiene solo gli utenti arrivati da un provider esterno (il login demo non usa il DB).

SQLite (verificato):
```sql
CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE identities (
    provider TEXT NOT NULL,
    subject TEXT NOT NULL,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (provider, subject)
);
```
PostgreSQL: `users.id BIGSERIAL PRIMARY KEY`, `created_at TIMESTAMPTZ ... DEFAULT now()`, `identities.user_id BIGINT`. MySQL/MariaDB: `users.id BIGINT AUTO_INCREMENT PRIMARY KEY`, `email VARCHAR(255)`, `provider VARCHAR(32)`, `subject VARCHAR(255)`, `user_id BIGINT`. DROP nel Down (prima `identities`).

---

## 2. internal/auth/auth.go: identità

Allo struct `Auth` di `sessions.md` §4 aggiungi tre campi:
```go
type Auth struct {
	email, password string
	sm              *scs.SessionManager
	users           UserStore
	ids             IdentityStore
	Providers       map[string]Provider
}
```
e, in `internal/auth/oauth.go` (inizio file):
```go
package auth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/alexedwards/scs/v2"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

var (
	ErrOAuthState      = errors.New("stato OAuth non valido")
	ErrUnverifiedEmail = errors.New("il provider non ha verificato l'email")
	ErrUserNotFound    = errors.New("utente non trovato")
)

// UserStore: utenti locali creati dal login esterno.
type UserStore interface {
	CreateUser(ctx context.Context, email string) (id string, err error)
	UserByEmail(ctx context.Context, email string) (id string, err error) // ErrUserNotFound se manca
}

// Identity è l'utente restituito da un provider esterno.
type Identity struct {
	Provider, Subject, Email string
	EmailVerified            bool
}

// Provider è un login esterno: Begin manda l'utente al provider, Finish legge l'identità al ritorno sul callback.
type Provider interface {
	Begin(w http.ResponseWriter, r *http.Request)
	Finish(r *http.Request) (Identity, error)
}

// IdentityStore collega (provider, subject) a un utente locale.
type IdentityStore interface {
	UserByIdentity(ctx context.Context, provider, subject string) (userID string, err error) // ErrUserNotFound se manca
	CreateIdentity(ctx context.Context, userID, provider, subject string) error
}

// WithOAuth abilita i login esterni.
func (a *Auth) WithOAuth(users UserStore, ids IdentityStore, providers map[string]Provider) *Auth {
	a.users, a.ids, a.Providers = users, ids, providers
	return a
}

// ProviderNames: provider attivi, in ordine, per i pulsanti della pagina di login.
func (a *Auth) ProviderNames() []string { return slices.Sorted(maps.Keys(a.Providers)) }

// UserForIdentity trova o crea l'utente locale. Collega un account esistente per email solo se il provider l'ha verificata.
func (a *Auth) UserForIdentity(ctx context.Context, id Identity) (string, error) {
	uid, err := a.ids.UserByIdentity(ctx, id.Provider, id.Subject)
	if !errors.Is(err, ErrUserNotFound) {
		return uid, err
	}
	if id.Email == "" || !id.EmailVerified {
		return "", ErrUnverifiedEmail
	}
	email := strings.ToLower(strings.TrimSpace(id.Email))
	uid, err = a.users.UserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		uid, err = a.users.CreateUser(ctx, email)
	}
	if err != nil {
		return "", err
	}
	return uid, a.ids.CreateIdentity(ctx, uid, id.Provider, id.Subject)
}
```

---

## 3. internal/auth/oauth.go: provider OAuth2/OIDC

Segue il blocco di §2 nello stesso file. Genera solo i provider scelti: togli da `LoadProviders` le righe degli altri, e `newGitHub`/`githubProfile`/`getJSON` senza GitHub (e gli import che restano inutilizzati).
```go
// oauthProvider copre OIDC (Google, Microsoft, Auth0, Keycloak, generico) e GitHub (OAuth2 + API).
type oauthProvider struct {
	name       string
	sm         *scs.SessionManager
	cfg        *oauth2.Config
	verifier   *oidc.IDTokenVerifier                                       // nil per GitHub
	profile    func(ctx context.Context, c *http.Client) (Identity, error) // solo GitHub
	trustEmail bool                                                        // provider che non manda email_verified (Microsoft)
}

func (p *oauthProvider) Begin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	p.sm.Put(ctx, "oauth_state", state)
	p.sm.Put(ctx, "oauth_verifier", verifier)
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	if p.verifier != nil {
		nonce := rand.Text()
		p.sm.Put(ctx, "oauth_nonce", nonce)
		opts = append(opts, oidc.Nonce(nonce))
	}
	http.Redirect(w, r, p.cfg.AuthCodeURL(state, opts...), http.StatusFound)
}

func (p *oauthProvider) Finish(r *http.Request) (Identity, error) {
	ctx := r.Context()
	state := p.sm.PopString(ctx, "oauth_state")
	verifier := p.sm.PopString(ctx, "oauth_verifier")
	nonce := p.sm.PopString(ctx, "oauth_nonce")
	if state == "" || r.FormValue("state") != state {
		return Identity{}, ErrOAuthState
	}
	tok, err := p.cfg.Exchange(ctx, r.FormValue("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, err
	}
	if p.verifier == nil {
		return p.profile(ctx, p.cfg.Client(ctx, tok))
	}
	raw, _ := tok.Extra("id_token").(string)
	idt, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, err
	}
	if idt.Nonce != nonce {
		return Identity{}, ErrOAuthState
	}
	var c struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if err := idt.Claims(&c); err != nil {
		return Identity{}, err
	}
	return Identity{Provider: p.name, Subject: idt.Subject, Email: c.Email, EmailVerified: c.Verified || p.trustEmail}, nil
}

func newOIDC(ctx context.Context, sm *scs.SessionManager, name, env, issuer, base string) (*oauthProvider, error) {
	op, err := oidc.NewProvider(ctx, issuer) // discovery: serve rete all'avvio
	if err != nil {
		return nil, err
	}
	id := os.Getenv(env + "_CLIENT_ID")
	return &oauthProvider{
		name: name, sm: sm,
		cfg: &oauth2.Config{
			ClientID: id, ClientSecret: os.Getenv(env + "_CLIENT_SECRET"),
			Endpoint: op.Endpoint(), RedirectURL: base + "/auth/" + name + "/callback",
			Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: op.Verifier(&oidc.Config{ClientID: id}),
	}, nil
}

func newGitHub(sm *scs.SessionManager, base string) *oauthProvider {
	return &oauthProvider{
		name: "github", sm: sm, profile: githubProfile,
		cfg: &oauth2.Config{
			ClientID: os.Getenv("GITHUB_CLIENT_ID"), ClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
			Endpoint: github.Endpoint, RedirectURL: base + "/auth/github/callback",
			Scopes: []string{"user:email"},
		},
	}
}

func githubProfile(ctx context.Context, c *http.Client) (Identity, error) {
	var u struct {
		ID int64 `json:"id"`
	}
	var emails []struct {
		Email             string
		Primary, Verified bool
	}
	if err := getJSON(ctx, c, "https://api.github.com/user", &u); err != nil {
		return Identity{}, err
	}
	if err := getJSON(ctx, c, "https://api.github.com/user/emails", &emails); err != nil {
		return Identity{}, err
	}
	id := Identity{Provider: "github", Subject: strconv.FormatInt(u.ID, 10)}
	for _, e := range emails {
		if e.Primary {
			id.Email, id.EmailVerified = e.Email, e.Verified
		}
	}
	return id, nil
}

func getJSON(ctx context.Context, c *http.Client, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

// LoadProviders abilita i provider con <P>_CLIENT_ID impostato. Un provider OIDC irraggiungibile viene saltato, non blocca l'avvio.
func LoadProviders(ctx context.Context, sm *scs.SessionManager, base string) map[string]Provider {
	ps := map[string]Provider{}
	if os.Getenv("GITHUB_CLIENT_ID") != "" {
		ps["github"] = newGitHub(sm, base)
	}
	for _, o := range []struct{ name, env, issuer string }{
		{"google", "GOOGLE", "https://accounts.google.com"},
		{"microsoft", "MICROSOFT", "https://login.microsoftonline.com/" + os.Getenv("MICROSOFT_TENANT") + "/v2.0"},
		{"auth0", "AUTH0", "https://" + os.Getenv("AUTH0_DOMAIN") + "/"},
		{"keycloak", "KEYCLOAK", os.Getenv("KEYCLOAK_ISSUER")},
		{"oidc", "OIDC", os.Getenv("OIDC_ISSUER")},
	} {
		if os.Getenv(o.env+"_CLIENT_ID") == "" {
			continue
		}
		p, err := newOIDC(ctx, sm, o.name, o.env, o.issuer, base)
		if err != nil {
			slog.Error("oauth provider disabilitato", "provider", o.name, "err", err)
			continue
		}
		// shortcut: Microsoft non manda email_verified; ci si fida dell'email del tenant configurato. Multi-tenant ("common") richiede validazione issuer custom.
		p.trustEmail = o.name == "microsoft"
		ps[o.name] = p
	}
	if p := newSupabase(sm, base); p != nil { // solo con supabase
		ps["supabase"] = p
	}
	if p := newClerk(); p != nil { // solo con clerk
		ps["clerk"] = p
	}
	return ps
}
```

---

## 4. SDK proprietari

### internal/auth/supabase.go (`oauth=supabase`)
Supabase Auth fa da broker verso il provider social abilitato nel progetto Supabase (`SUPABASE_PROVIDER`, es. `github`). Il callback `<base>/auth/supabase/callback` va aggiunto ai Redirect URLs di Supabase.
```go
package auth

import (
	"net/http"
	"os"

	"github.com/alexedwards/scs/v2"
	supabase "github.com/supabase-community/auth-go"
	"github.com/supabase-community/auth-go/types"
)

type supabaseProvider struct {
	sm       *scs.SessionManager
	client   supabase.Client
	provider types.Provider
	redirect string
}

func newSupabase(sm *scs.SessionManager, base string) *supabaseProvider {
	ref, key := os.Getenv("SUPABASE_PROJECT_REF"), os.Getenv("SUPABASE_ANON_KEY")
	if ref == "" || key == "" {
		return nil
	}
	return &supabaseProvider{
		sm: sm, client: supabase.New(ref, key),
		provider: types.Provider(os.Getenv("SUPABASE_PROVIDER")), // es. github, google
		redirect: base + "/auth/supabase/callback",
	}
}

func (p *supabaseProvider) Begin(w http.ResponseWriter, r *http.Request) {
	res, err := p.client.Authorize(types.AuthorizeRequest{Provider: p.provider, RedirectTo: p.redirect, FlowType: types.FlowPKCE})
	if err != nil {
		http.Error(w, "provider non disponibile", http.StatusBadGateway)
		return
	}
	p.sm.Put(r.Context(), "oauth_verifier", res.Verifier)
	http.Redirect(w, r, res.AuthorizationURL, http.StatusFound)
}

func (p *supabaseProvider) Finish(r *http.Request) (Identity, error) {
	verifier := p.sm.PopString(r.Context(), "oauth_verifier") // il verifier PKCE in sessione lega il callback a questo browser
	if verifier == "" || r.FormValue("code") == "" {
		return Identity{}, ErrOAuthState
	}
	tok, err := p.client.Token(types.TokenRequest{GrantType: "pkce", Code: r.FormValue("code"), CodeVerifier: verifier})
	if err != nil {
		return Identity{}, err
	}
	u := tok.User
	return Identity{Provider: "supabase", Subject: u.ID.String(), Email: u.Email, EmailVerified: u.EmailConfirmedAt != nil}, nil
}
```

### internal/auth/clerk.go (`oauth=clerk`)
Il login avviene nel componente Clerk JS (pagina servita da `Begin`); il callback verifica il cookie `__session` con l'SDK Go e legge l'email primaria. Aggiungi `http://localhost:8080` agli allowed origins dell'istanza Clerk.
```go
package auth

import (
	"encoding/base64"
	"html/template"
	"net/http"
	"os"
	"strings"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

type clerkProvider struct{ publishableKey, frontendAPI string }

func newClerk() *clerkProvider {
	pk, sk := os.Getenv("CLERK_PUBLISHABLE_KEY"), os.Getenv("CLERK_SECRET_KEY")
	if pk == "" || sk == "" {
		return nil
	}
	clerk.SetKey(sk)
	// la publishable key è pk_test_|pk_live_ + base64("<frontend-api>$")
	enc := pk[strings.LastIndex(pk, "_")+1:]
	host, _ := base64.RawStdEncoding.DecodeString(strings.TrimRight(enc, "="))
	return &clerkProvider{publishableKey: pk, frontendAPI: strings.TrimSuffix(string(host), "$")}
}

var clerkPage = template.Must(template.New("clerk").Parse(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>Accedi</title></head>
<body><div id="sign-in"></div>
<script async crossorigin="anonymous" data-clerk-publishable-key="{{.PK}}"
  src="https://{{.API}}/npm/@clerk/clerk-js@5/dist/clerk.browser.js"
  onload="(async () => { await Clerk.load(); if (Clerk.user) { location.href = '/auth/clerk/callback'; return; }
    Clerk.mountSignIn(document.getElementById('sign-in'), { forceRedirectUrl: '/auth/clerk/callback' }); })()"></script>
</body></html>`))

func (p *clerkProvider) Begin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	clerkPage.Execute(w, map[string]string{"PK": p.publishableKey, "API": p.frontendAPI})
}

func (p *clerkProvider) Finish(r *http.Request) (Identity, error) {
	c, err := r.Cookie("__session")
	if err != nil {
		return Identity{}, ErrOAuthState
	}
	claims, err := jwt.Verify(r.Context(), &jwt.VerifyParams{Token: c.Value})
	if err != nil {
		return Identity{}, err
	}
	u, err := user.Get(r.Context(), claims.Subject)
	if err != nil {
		return Identity{}, err
	}
	id := Identity{Provider: "clerk", Subject: u.ID}
	for _, e := range u.EmailAddresses {
		if u.PrimaryEmailAddressID != nil && e.ID == *u.PrimaryEmailAddressID {
			id.Email = e.EmailAddress
			id.EmailVerified = e.Verification != nil && e.Verification.Status == "verified"
		}
	}
	return id, nil
}
```
Clerk JS è caricato dal dominio Clerk: con una CSP va permesso `https://<frontend-api>`. La versione `@clerk/clerk-js@5` va ricontrollata alla generazione (`npm view @clerk/clerk-js version`).

---

## 5. Store

### SQL: internal/auth/sqlusers.go (verificato con SQLite e PostgreSQL)
`SQLUsers` implementa `UserStore` e `IdentityStore` con `database/sql` diretto (anche con sqlc: sono 4 query fisse).
```go
package auth

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

type SQLUsers struct{ DB *sql.DB }

func (s SQLUsers) CreateUser(ctx context.Context, email string) (string, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx,
		`INSERT INTO users (email) VALUES (?) RETURNING id`, email).Scan(&id) // [PostgreSQL] $1
	return strconv.FormatInt(id, 10), err
}

func (s SQLUsers) UserByEmail(ctx context.Context, email string) (string, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, email).Scan(&id) // [PostgreSQL] $1
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUserNotFound
	}
	return strconv.FormatInt(id, 10), err
}

func (s SQLUsers) UserByIdentity(ctx context.Context, provider, subject string) (string, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id FROM identities WHERE provider = ? AND subject = ?`, provider, subject).Scan(&id) // [PostgreSQL] $1, $2
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUserNotFound
	}
	return strconv.FormatInt(id, 10), err
}

func (s SQLUsers) CreateIdentity(ctx context.Context, userID, provider, subject string) error {
	uid, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx,
		`INSERT INTO identities (user_id, provider, subject) VALUES (?, ?, ?)`, uid, provider, subject) // [PostgreSQL] $1, $2, $3
	return err
}
```
MySQL/MariaDB, niente RETURNING in `CreateUser`:
```go
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users (email) VALUES (?)`, email)
	if err != nil {
		return "", err
	}
	id, err := res.LastInsertId()
	return strconv.FormatInt(id, 10), err
```

### MongoDB: internal/auth/mongousers.go
Collection `users` con indice unique su `email` e `identities` con indice unique su `{provider: 1, subject: 1}`, creati in `db.Connect` come gli altri indici (`database-nosql.md` §1).
```go
package auth

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type MongoUsers struct{ Users, Identities *mongo.Collection }

func (s MongoUsers) CreateUser(ctx context.Context, email string) (string, error) {
	res, err := s.Users.InsertOne(ctx, bson.M{"email": email, "created_at": time.Now()})
	if err != nil {
		return "", err
	}
	return res.InsertedID.(bson.ObjectID).Hex(), nil
}

func (s MongoUsers) UserByEmail(ctx context.Context, email string) (string, error) {
	var u struct {
		ID bson.ObjectID `bson:"_id"`
	}
	err := s.Users.FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrUserNotFound
	}
	return u.ID.Hex(), err
}

func (s MongoUsers) UserByIdentity(ctx context.Context, provider, subject string) (string, error) {
	var i struct {
		UserID string `bson:"user_id"`
	}
	err := s.Identities.FindOne(ctx, bson.M{"provider": provider, "subject": subject}).Decode(&i)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrUserNotFound
	}
	return i.UserID, err
}

func (s MongoUsers) CreateIdentity(ctx context.Context, userID, provider, subject string) error {
	_, err := s.Identities.InsertOne(ctx, bson.M{"provider": provider, "subject": subject, "user_id": userID})
	return err
}
```

---

## 6. Handler, route, views

### Handler (stdlib)
```go
func (h *Handler) OAuthBegin(w http.ResponseWriter, r *http.Request) {
	p, ok := h.auth.Providers[r.PathValue("provider")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	p.Begin(w, r)
}

func (h *Handler) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	p, ok := h.auth.Providers[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	ident, err := p.Finish(r)
	if errors.Is(err, auth.ErrOAuthState) {
		http.Error(w, "richiesta di login non valida", http.StatusBadRequest)
		return
	}
	if err != nil {
		slog.Warn("oauth", "provider", name, "err", err)
		render(w, r, http.StatusBadGateway, views.AuthForm("Accedi", "/login", "", "accesso con "+name+" non riuscito", h.auth.ProviderNames()))
		return
	}
	id, err := h.auth.UserForIdentity(r.Context(), ident)
	if errors.Is(err, auth.ErrUnverifiedEmail) {
		render(w, r, http.StatusUnprocessableEntity, views.AuthForm("Accedi", "/login", "", err.Error(), h.auth.ProviderNames()))
		return
	}
	if err != nil {
		slog.Error("oauth user", "provider", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.loginAndRedirect(w, r, id)
}
```
In `loginForm` (`sessions.md` §4) passa i provider e mostra l'avviso "login non configurato" solo se non ci sono nemmeno provider esterni:
```go
func (h *Handler) loginForm(w http.ResponseWriter, r *http.Request, status int, email, msg string) {
	providers := h.auth.ProviderNames()
	if msg == "" && !h.auth.Enabled() && len(providers) == 0 {
		msg = auth.ErrLoginDisabled.Error()
	}
	render(w, r, status, views.AuthForm("Accedi", "/login", email, msg, providers))
}
```
`AuthForm` (`sessions.md` §4) mostra già un pulsante per provider.

### Route
```go
	mux.HandleFunc("GET /auth/{provider}", h.OAuthBegin)
	mux.HandleFunc("GET /auth/{provider}/callback", h.OAuthCallback)
```
Sono GET: `CrossOriginProtection` le lascia passare. Il cookie di sessione scs è `SameSite=Lax`, quindi arriva anche sul redirect di ritorno dal provider.

---

## 7. Wiring in main, env

Dopo `auth.New`:
```go
	base := getenv("OAUTH_REDIRECT_BASE", "http://localhost:8080")
	users := auth.SQLUsers{DB: conn} // Mongo: auth.MongoUsers{Users: mdb.Collection("users"), Identities: mdb.Collection("identities")}
	a := auth.New(sm).WithOAuth(users, users, auth.LoadProviders(context.Background(), sm, base))
```
Nessun provider configurato non è un errore: la pagina di login non mostra pulsanti.

`.env.example`, solo i provider scelti:
```
OAUTH_REDIRECT_BASE=http://localhost:8080
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
GITHUB_CLIENT_ID=
GITHUB_CLIENT_SECRET=
MICROSOFT_CLIENT_ID=
MICROSOFT_CLIENT_SECRET=
MICROSOFT_TENANT=
AUTH0_CLIENT_ID=
AUTH0_CLIENT_SECRET=
AUTH0_DOMAIN=
KEYCLOAK_CLIENT_ID=
KEYCLOAK_CLIENT_SECRET=
KEYCLOAK_ISSUER=
OIDC_CLIENT_ID=
OIDC_CLIENT_SECRET=
OIDC_ISSUER=
SUPABASE_PROJECT_REF=
SUPABASE_ANON_KEY=
SUPABASE_PROVIDER=github
CLERK_PUBLISHABLE_KEY=
CLERK_SECRET_KEY=
```
In compose le variabili arrivano ad `app` con l'`env_file` opzionale di `templates.md` §7. Il README spiega dove creare l'app OAuth di ogni provider e quale callback registrare.

---

## 8. Test

In `internal/auth/oauth_test.go` (package `auth`, verificato):
- `UserForIdentity` con uno store finto in memoria (implementa `UserStore` e `IdentityStore`): email non verificata → `ErrUnverifiedEmail`; email verificata di un utente esistente → stesso ID (collegamento); seconda volta → trovato per identità; email nuova → utente creato.
- Con GitHub (o un provider OAuth2 senza discovery): `Begin` dietro `sm.LoadAndSave` → 302 con `state` e `code_challenge_method=S256`; callback con `state` sbagliato o senza sessione → `ErrOAuthState` (400).
- Provider OIDC: niente test unitario sulla discovery (serve rete); si vede nello smoke test.
