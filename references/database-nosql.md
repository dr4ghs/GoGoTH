# Database NoSQL go-goth: MongoDB, Redis

Niente sqlc né migrazioni SQL: lo schema minimo (indici) si crea all'avvio, in modo idempotente.

## Indice
1. MongoDB
2. Redis (extra, con qualsiasi DB)
3. compose
4. Checklist: aggiungere un altro motore

---

## 1. MongoDB

`go get go.mongodb.org/mongo-driver/v2`. URI da `MONGODB_URI`, default `mongodb://localhost:27017`; nome DB `{{NAME}}`.

### internal/db/mongo.go
```go
package db

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Connect apre il client, verifica la connessione e crea gli indici (idempotente).
// Driver v2: mongo.Connect non prende il context (verificato).
func Connect(ctx context.Context, uri, name string) (*mongo.Client, *mongo.Database, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Ping(ctx, nil); err != nil {
		client.Disconnect(context.Background())
		return nil, nil, err
	}
	database := client.Database(name)
	if err := ensureIndexes(ctx, database); err != nil {
		client.Disconnect(context.Background())
		return nil, nil, err
	}
	return client, database, nil
}

func ensureIndexes(ctx context.Context, database *mongo.Database) error {
	// solo con auth esterna (oauth.md): email unica e identità uniche
	if _, err := database.Collection("users").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	_, err := database.Collection("identities").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "provider", Value: 1}, {Key: "subject", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	return err
}
```
Senza auth esterna `ensureIndexes` non serve: toglila (e l'import di `bson`), crea solo ciò che il progetto usa.

### Wiring e hello
Blocco `[mongo]` del `main.go` unico (`templates.md` §3): `db.Connect`, `ping` per `/healthz`, `hello = db.Hello(client)`. `Handler` non riceve il DB. In `mongo.go`:
```go
// Hello è la prova della demo (handlers.Hello): il messaggio arriva solo se Mongo risponde.
func Hello(client *mongo.Client) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		if err := client.Ping(ctx, nil); err != nil {
			return "", err
		}
		return "Hello, world!", nil
	}
}
```
Test: gli handler ricevono una `hello` finta, nessun Mongo.

### Store sessioni
`scs/mongodbstore` usa il driver v1: non è compatibile. Con Redis usa `goredisstore` (§2); altrimenti `internal/db/mongostore.go`:
```go
package db

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// MongoStore implementa scs.Store sul driver v2. L'indice TTL su expiry fa pulire a Mongo le sessioni scadute.
type MongoStore struct{ c *mongo.Collection }

type sessionDoc struct {
	Token  string    `bson:"_id"`
	Data   []byte    `bson:"data"`
	Expiry time.Time `bson:"expiry"`
}

func NewMongoStore(ctx context.Context, database *mongo.Database) (*MongoStore, error) {
	c := database.Collection("sessions")
	_, err := c.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expiry", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0),
	})
	return &MongoStore{c: c}, err
}

func (s *MongoStore) Find(token string) ([]byte, bool, error) {
	var doc sessionDoc
	err := s.c.FindOne(context.Background(), bson.M{"_id": token}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if time.Now().After(doc.Expiry) { // il TTL di Mongo gira ogni ~60s
		return nil, false, nil
	}
	return doc.Data, true, nil
}

func (s *MongoStore) Commit(token string, b []byte, expiry time.Time) error {
	_, err := s.c.ReplaceOne(context.Background(), bson.M{"_id": token},
		sessionDoc{Token: token, Data: b, Expiry: expiry}, options.Replace().SetUpsert(true))
	return err
}

func (s *MongoStore) Delete(token string) error {
	_, err := s.c.DeleteOne(context.Background(), bson.M{"_id": token})
	return err
}
```
In main: `store, err := db.NewMongoStore(ctx, mdb)` → `sm.Store = store`.

---

## 2. Redis (extra)

`go get github.com/redis/go-redis/v9`. URL da `REDIS_URL`, default `redis://localhost:6379/0`.

### internal/cache/redis.go
```go
package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

func Open(ctx context.Context, url string) (*redis.Client, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opt)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, err
	}
	return client, nil
}
```
In main: `rdb, err := cache.Open(ctx, getenv("REDIS_URL", "redis://localhost:6379/0"))`, `defer rdb.Close()`. La demo non usa una cache: con sessioni Redis è lo store (sotto), senza sessioni la connessione viene solo aperta e verificata all'avvio. Non passare `rdb` all'`Handler` finché nessun handler lo usa.
Con sessioni, Redis è lo store: `go get github.com/alexedwards/scs/goredisstore`, `sm.Store = goredisstore.New(rdb)` (in quel caso niente tabella/collection `sessions` nel DB principale).
Aggiungi `REDIS_URL` a `.env.example`.

---

## 3. compose

File `deploy/docker-compose.yml` (path e `name:` come in `templates.md` §7). Servizi da aggiungere a quelli di `templates.md` / `database-sql.md`; `app` riceve le variabili e `depends_on` con `condition: service_healthy`.

MongoDB:
```yaml
  app:
    environment:
      MONGODB_URI: "mongodb://db:27017"
  db:
    image: mongo:8
    ports: ["27017:27017"]
    volumes: [mongodata:/data/db]
    healthcheck:
      test: ["CMD", "mongosh", "--quiet", "--eval", "db.adminCommand('ping')"]
      interval: 2s
      retries: 30
volumes:
  mongodata:
```
Redis:
```yaml
  app:
    environment:
      REDIS_URL: "redis://redis:6379/0"
  redis:
    image: redis:7
    ports: ["6379:6379"]
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 2s
      retries: 15
```
File completo con MongoDB + Redis (verificato):
```yaml
name: {{NAME}}
services:
  app:
    build: { context: .., dockerfile: deploy/Dockerfile }
    ports: ["8080:8080"]
    env_file: [{ path: ../.env, required: false }]
    environment:
      PORT: "8080" # vince sul PORT della .env locale
      MONGODB_URI: "mongodb://db:27017"
      REDIS_URL: "redis://redis:6379/0"
    depends_on:
      db: { condition: service_healthy }
      redis: { condition: service_healthy }
  db:
    image: mongo:8
    ports: ["27017:27017"]
    volumes: [mongodata:/data/db]
    healthcheck:
      test: ["CMD", "mongosh", "--quiet", "--eval", "db.adminCommand('ping')"]
      interval: 2s
      retries: 30
  redis:
    image: redis:7
    ports: ["6379:6379"]
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 2s
      retries: 15
volumes:
  mongodata:
```
Mongo senza autenticazione e Redis senza password: solo sviluppo locale, scrivilo nel README.

---

## 4. Checklist: aggiungere un altro motore (es. altro NoSQL)

Per supportare un nuovo DB servono, nell'ordine:
1. Riga nel questionario (`SKILL.md` §3, opzione o sotto-domanda di "Altro…") e valore della chiave `db=` (§1).
2. Driver Go ufficiale o de facto e `Connect`/`Open` in `internal/db/<motore>.go`: connessione, ping con timeout, schema/indici idempotenti.
3. Variabile d'ambiente (`<MOTORE>_URL`/`_URI`) con default locale, in `.env.example`.
4. Servizio compose con healthcheck.
5. Store sessioni: uno di `scs` se esiste per il driver attuale, altrimenti uno custom come `MongoStore` (interfaccia `Find`/`Commit`/`Delete`).
6. Auth esterna: implementazione di `auth.UserStore` e `auth.IdentityStore` (`oauth.md` §5).
7. Una riga di verifica nello smoke test e un progetto di prova.
