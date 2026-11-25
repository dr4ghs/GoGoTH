// go-goth: [login]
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
	users           UserStore           // [oauth]
	ids             IdentityStore       // [oauth]
	Providers       map[string]Provider // [oauth]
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
