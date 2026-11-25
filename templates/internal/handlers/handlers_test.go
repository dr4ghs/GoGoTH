package handlers_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2" // [sessions]

	"{{MODULE}}/internal/auth" // [login]
	"{{MODULE}}/internal/handlers"
)

func hello(context.Context) (string, error) { return "Hello, world!", nil }

type route func(*handlers.Handler, http.ResponseWriter, *http.Request)

// serve costruisce l'Handler con la hello data ed esegue una richiesta, dietro le sessioni se ci sono.
func serve(hello handlers.Hello, fn route, method, path string) *httptest.ResponseRecorder {
	sm := scs.New() // [sessions]
	h := handlers.New(hello, sm, auth.New(sm)) // [login]
	h := handlers.New(hello, sm) // [sessions][!login]
	h := handlers.New(hello) // [!sessions]
	var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fn(h, w, r) })
	next = sm.LoadAndSave(next) // [sessions]
	rec := httptest.NewRecorder()
	next.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		fn           route
	}{
		{"GET", "/", (*handlers.Handler).Home},
		{"POST", "/clicked", (*handlers.Handler).Clicked}, // [web]
	} {
		rec := serve(hello, tc.fn, tc.method, tc.path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hello, world!") {
			t.Errorf("%s %s = %d, body: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

// Un DB irraggiungibile non deve dare 200.
func TestHelloError(t *testing.T) {
	down := func(context.Context) (string, error) { return "", errors.New("down") }
	if rec := serve(down, (*handlers.Handler).Home, "GET", "/"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET / con DB giù = %d, want 503", rec.Code)
	}
}

// [login]
func TestLogin(t *testing.T) {
	t.Setenv("LOGIN_EMAIL", "demo@example.com")
	t.Setenv("LOGIN_PASSWORD", "secret")
	sm := scs.New()
	h := handlers.New(hello, sm, auth.New(sm))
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
