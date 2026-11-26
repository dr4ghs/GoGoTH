# go-goth NoSQL databases: MongoDB, Redis

No sqlc and no SQL migrations: the minimal schema (indexes) is created at startup, idempotently.

## Index
1. MongoDB
2. Redis (extra, with any DB)
3. compose
4. Checklist: adding another engine

---

## 1. MongoDB

`go get go.mongodb.org/mongo-driver/v2`. URI from `MONGODB_URI`, default `mongodb://{{DB_USER}}:{{DB_PASSWORD}}@localhost:27017/?authSource=admin`; DB name `{{DB_NAME}}`. The user is the root user created by the image (`MONGO_INITDB_ROOT_*`, in the `admin` database: hence `authSource=admin`).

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

// Connect opens the client, checks the connection and creates the indexes (idempotent).
// Driver v2: mongo.Connect doesn't take a context.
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
	// only with external auth (oauth.md): unique email and unique identities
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
Without external auth `ensureIndexes` is not needed: remove it (and the `bson` import), create only what the project uses.

### Wiring and hello
The `[mongo]` block of the single `main.go` (`templates.md` §3): `db.Connect`, `ping` for `/healthz`, `hello = db.Hello(client)`. `Handler` doesn't receive the DB. In `mongo.go`:
```go
// Hello is the demo's proof (handlers.Hello): the message arrives only if Mongo answers.
func Hello(client *mongo.Client) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		if err := client.Ping(ctx, nil); err != nil {
			return "", err
		}
		return "Hello, world!", nil
	}
}
```
Tests: the handlers get a fake `hello`, no Mongo.

### Session store
`scs/mongodbstore` uses driver v1: it isn't compatible. With Redis use `goredisstore` (§2); otherwise `internal/db/mongostore.go`:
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

// MongoStore implements scs.Store on driver v2. The TTL index on expiry lets Mongo clean up expired sessions.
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
	if time.Now().After(doc.Expiry) { // Mongo's TTL monitor runs every ~60s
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

`go get github.com/redis/go-redis/v9`. URL from `REDIS_URL`, default `redis://localhost:6379/0`.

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
In main: `rdb, err := cache.Open(context.Background(), getenv("REDIS_URL", "redis://localhost:6379/0"))`, `defer rdb.Close()`. The demo doesn't use a cache: with sessions Redis is the store (below), without sessions the connection is only opened and checked at startup. Don't pass `rdb` to `Handler` until some handler uses it.
With sessions, Redis is the store: `go get github.com/alexedwards/scs/goredisstore`, `sm.Store = goredisstore.New(rdb)` (in that case no `sessions` table/collection in the main DB).
Add `REDIS_URL` to `.env.example`.

---

## 3. compose

Added to the base file (`templates.md` §7) like the SQL services (`database-sql.md` §5): `app` gets the variables and `depends_on: { <service>: { condition: service_healthy } }`.

MongoDB:
```yaml
  app:
    environment:
      MONGODB_URI: "mongodb://{{DB_USER}}:{{DB_PASSWORD}}@db:27017/?authSource=admin"
  db:
    image: mongo:8
    environment:
      MONGO_INITDB_ROOT_USERNAME: {{DB_USER}}
      MONGO_INITDB_ROOT_PASSWORD: {{DB_PASSWORD}}   # local development only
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
Mongo credentials and Redis without a password: local development only, say so in the README.

---

## 4. Checklist: adding another engine (e.g. another NoSQL)

To support a new DB you need, in order:
1. A row in the questionnaire (`SKILL.md` §3, an option or a sub-question of "Other…") and a value for the `db=` key (§1).
2. The official or de facto Go driver and `Connect`/`Open` in `internal/db/<engine>.go`: connection, ping with timeout, idempotent schema/indexes.
3. An environment variable (`<ENGINE>_URL`/`_URI`) with a local default, in `.env.example`.
4. A compose service with a healthcheck.
5. Session store: one from `scs` if it exists for the current driver, otherwise a custom one like `MongoStore` (`Find`/`Commit`/`Delete` interface).
6. External auth: implementations of `auth.UserStore` and `auth.IdentityStore` (`oauth.md` §5).
7. A check line in the smoke test and a trial project.
