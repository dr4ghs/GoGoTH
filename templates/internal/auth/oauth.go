// go-goth: [oauth]
package auth

import (
	"context"
	"crypto/rand"
	"encoding/json" // [github]
	"errors"
	"fmt" // [github]
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv" // [github]
	"strings"

	"github.com/alexedwards/scs/v2"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github" // [github]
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

// [github]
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

// [github]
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

// [github]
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
	// [github]
	if os.Getenv("GITHUB_CLIENT_ID") != "" {
		ps["github"] = newGitHub(sm, base)
	}

	for _, o := range []struct{ name, env, issuer string }{
		{"google", "GOOGLE", "https://accounts.google.com"}, // [google]
		{"microsoft", "MICROSOFT", "https://login.microsoftonline.com/" + os.Getenv("MICROSOFT_TENANT") + "/v2.0"}, // [microsoft]
		{"auth0", "AUTH0", "https://" + os.Getenv("AUTH0_DOMAIN") + "/"}, // [auth0]
		{"keycloak", "KEYCLOAK", os.Getenv("KEYCLOAK_ISSUER")}, // [keycloak]
		{"oidc", "OIDC", os.Getenv("OIDC_ISSUER")}, // [oidc]
	} {
		if os.Getenv(o.env+"_CLIENT_ID") == "" {
			continue
		}
		p, err := newOIDC(ctx, sm, o.name, o.env, o.issuer, base)
		if err != nil {
			slog.Error("oauth provider disabilitato", "provider", o.name, "err", err)
			continue
		}
		// shortcut: Microsoft non manda email_verified; ci si fida dell'email del tenant configurato. Multi-tenant ("common") richiede validazione issuer custom. // [microsoft]
		p.trustEmail = o.name == "microsoft" // [microsoft]
		ps[o.name] = p
	}
	// [supabase]
	if p := newSupabase(sm, base); p != nil {
		ps["supabase"] = p
	}

	// [clerk]
	if p := newClerk(); p != nil {
		ps["clerk"] = p
	}

	return ps
}
