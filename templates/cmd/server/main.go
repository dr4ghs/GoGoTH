package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/alexedwards/scs/goredisstore" // [sessions][redis]
	"github.com/alexedwards/scs/mysqlstore"   // [sessions][mysql][!redis]
	"github.com/alexedwards/scs/postgresstore" // [sessions][postgres][!redis]
	"github.com/alexedwards/scs/sqlite3store" // [sessions][sqlite][!redis]
	"github.com/alexedwards/scs/v2" // [sessions]
	"github.com/joho/godotenv"

	"{{MODULE}}/internal/auth" // [login]
	"{{MODULE}}/internal/cache" // [redis]
	"{{MODULE}}/internal/db" // [db]
	"{{MODULE}}/internal/handlers"
	"{{MODULE}}/internal/logger"
	"{{MODULE}}/internal/store" // [sqlc]
	"{{MODULE}}/web/static" // [embed]
)

var version = "dev" // sovrascritta da -ldflags "-X main.version=..."

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("env", "err", err)
		os.Exit(1)
	}
	closeLog := logger.Setup() // [slog]
	_, closeLog := logger.Setup() // [!slog]
	defer closeLog()
	ctx := context.Background() // [db]
	addr := ":" + getenv("PORT", "8080")

	// senza DB: messaggio fisso e /healthz senza ping
	hello := func(context.Context) (string, error) { return "Hello, world!", nil }
	var ping func(context.Context) error

	// [sql]
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "file:{{NAME}}.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")) // [sqlite]
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "postgres://app:app@localhost:5432/{{NAME}}?sslmode=disable")) // [postgres]
	conn, err := db.Open(ctx, getenv("DATABASE_URL", "app:app@tcp(localhost:3306)/{{NAME}}?parseTime=true&multiStatements=true")) // [mysql]
	if err != nil {
		slog.Error("db", "err", err)
		os.Exit(1)
	}
	defer conn.Close()
	ping = conn.PingContext
	hello = store.New(conn).Hello // [sqlc]
	hello = db.Hello(conn)        // [dbsql]

	// [mongo]
	client, _, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://localhost:27017"), "{{NAME}}") // [!oauth][!sessions]
	client, _, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://localhost:27017"), "{{NAME}}") // [!oauth][sessions][redis]
	client, mdb, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://localhost:27017"), "{{NAME}}") // [oauth]
	client, mdb, err := db.Connect(ctx, getenv("MONGODB_URI", "mongodb://localhost:27017"), "{{NAME}}") // [!oauth][sessions][!redis]
	if err != nil {
		slog.Error("mongo", "err", err)
		os.Exit(1)
	}
	defer client.Disconnect(context.Background())
	ping = func(ctx context.Context) error { return client.Ping(ctx, nil) }
	hello = db.Hello(client)

	// [redis]
	rdb, err := cache.Open(context.Background(), getenv("REDIS_URL", "redis://localhost:6379/0"))
	if err != nil {
		slog.Error("redis", "err", err)
		os.Exit(1)
	}
	defer rdb.Close()

	// [sessions]
	sm := scs.New()
	sm.Store = postgresstore.New(conn) // [postgres][!redis]
	sm.Store = sqlite3store.New(conn)  // [sqlite][!redis]
	sm.Store = mysqlstore.New(conn)    // [mysql][!redis]
	sm.Store = goredisstore.New(rdb)   // [redis]
	// shortcut: sessioni in memoria (memstore), perse al riavvio e non condivise tra istanze; passare a uno store su DB/Redis in produzione. // [!db][!redis]
	sm.Lifetime = 24 * time.Hour
	sm.Cookie.Secure = os.Getenv("COOKIE_SECURE") == "true" // true in produzione (HTTPS)

	// [sessions][mongo][!redis]
	mongoStore, err := db.NewMongoStore(ctx, mdb)
	if err != nil {
		slog.Error("sessions", "err", err)
		os.Exit(1)
	}
	sm.Store = mongoStore

	a := auth.New(sm) // [login]

	// [oauth]
	users := auth.SQLUsers{DB: conn} // [sql]
	users := auth.MongoUsers{Users: mdb.Collection("users"), Identities: mdb.Collection("identities")} // [mongo]
	a.WithOAuth(users, users, auth.LoadProviders(ctx, sm, getenv("OAUTH_REDIRECT_BASE", "http://localhost:8080")))

	h := handlers.New(hello, sm, a) // [login]
	h := handlers.New(hello, sm)    // [sessions][!login]
	h := handlers.New(hello)        // [!sessions]

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(ping))
	mux.HandleFunc("GET /{$}", h.Home)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.FS))) // [web][embed]
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(getenv("STATIC_DIR", "web/static"))))) // [web][disk]
	mux.HandleFunc("POST /clicked", h.Clicked) // [web]
	// [login]
	mux.HandleFunc("GET /login", h.LoginPage)
	mux.HandleFunc("POST /login", h.Login)
	mux.HandleFunc("POST /logout", h.Logout)
	mux.Handle("GET /account", a.RequireAuth(http.HandlerFunc(h.Account)))
	// [oauth]
	mux.HandleFunc("GET /auth/{provider}", h.OAuthBegin)
	mux.HandleFunc("GET /auth/{provider}/callback", h.OAuthCallback)

	var handler http.Handler = mux
	handler = sm.LoadAndSave(handler) // [sessions]
	// CrossOriginProtection, sempre il più esterno: blocca POST/PUT/DELETE cross-origin (CSRF) via Sec-Fetch-Site/Origin.
	handler = http.NewCrossOriginProtection().Handler(handler)

	slog.Info("listening", "addr", addr, "version", version)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

// healthz riporta versione e, con un DB, l'esito del ping (503 se fallisce).
func healthz(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, status := map[string]string{"status": "ok", "version": version}, http.StatusOK
		if ping != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			res["db"] = "ok"
			if err := ping(ctx); err != nil {
				slog.Warn("healthz", "err", err)
				res["status"], res["db"], status = "degraded", "error", http.StatusServiceUnavailable
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(res)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
