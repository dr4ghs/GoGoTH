package handlers

import (
	"context"
	"encoding/json" // [api]
	"errors" // [login]
	"log/slog"
	"net/http"

	"github.com/a-h/templ"          // [web]
	"github.com/alexedwards/scs/v2" // [sessions]

	"{{MODULE}}/internal/auth" // [login]
	"{{MODULE}}/web/views"     // [web]
)

// Hello produce il messaggio della demo: query di prova sul DB, oppure testo fisso senza DB (main.go).
type Hello func(ctx context.Context) (string, error)

type Handler struct {
	hello Hello
	sm    *scs.SessionManager // [sessions]
	auth  *auth.Auth          // [login]
}

func New(hello Hello, sm *scs.SessionManager, a *auth.Auth) *Handler { // [login]
func New(hello Hello, sm *scs.SessionManager) *Handler { // [sessions][!login]
func New(hello Hello) *Handler { // [!sessions]
	return &Handler{hello: hello, sm: sm, auth: a} // [login]
	return &Handler{hello: hello, sm: sm} // [sessions][!login]
	return &Handler{hello: hello} // [!sessions]
}

// [web]
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	msg, ok := h.message(w, r)
	if !ok {
		return
	}
	d := views.HomeData{Message: msg}
	d.Visits = h.sm.GetInt(r.Context(), "visits") + 1 // [sessions]
	h.sm.Put(r.Context(), "visits", d.Visits)         // [sessions]
	d.LoggedIn = h.auth.UserID(r) != ""               // [login]
	render(w, r, http.StatusOK, views.Home(d))
}

// [web]
func (h *Handler) Clicked(w http.ResponseWriter, r *http.Request) {
	if msg, ok := h.message(w, r); ok {
		render(w, r, http.StatusOK, views.Clicked(msg))
	}
}

// [api]
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	msg, ok := h.message(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"message": msg}); err != nil {
		slog.Error("encode", "err", err)
	}
}

func (h *Handler) message(w http.ResponseWriter, r *http.Request) (string, bool) {
	msg, err := h.hello(r.Context())
	if err != nil {
		slog.Error("hello", "err", err)
		http.Error(w, "database non raggiungibile", http.StatusServiceUnavailable)
		return "", false
	}
	return msg, true
}

// [web]
func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("render", "err", err)
	}
}

// [login]
func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.loginForm(w, r, http.StatusOK, "", "")
}

// [login]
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

// [login]
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.Logout(r); err != nil {
		slog.Error("logout", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// [login]
func (h *Handler) Account(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, views.Account(h.auth.UserID(r)))
}

// [login][!oauth]
func (h *Handler) loginForm(w http.ResponseWriter, r *http.Request, status int, email, msg string) {
	if msg == "" && !h.auth.Enabled() {
		msg = auth.ErrLoginDisabled.Error()
	}
	render(w, r, status, views.AuthForm("Accedi", "/login", email, msg, nil))
}

// [oauth]
// loginForm mostra l'avviso "login non configurato" solo se non ci sono nemmeno provider esterni.
func (h *Handler) loginForm(w http.ResponseWriter, r *http.Request, status int, email, msg string) {
	providers := h.auth.ProviderNames()
	if msg == "" && !h.auth.Enabled() && len(providers) == 0 {
		msg = auth.ErrLoginDisabled.Error()
	}
	render(w, r, status, views.AuthForm("Accedi", "/login", email, msg, providers))
}

// [login]
func (h *Handler) loginAndRedirect(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.auth.Login(r, id); err != nil {
		slog.Error("session", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}

// [oauth]
func (h *Handler) OAuthBegin(w http.ResponseWriter, r *http.Request) {
	p, ok := h.auth.Providers[r.PathValue("provider")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	p.Begin(w, r)
}

// [oauth]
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
