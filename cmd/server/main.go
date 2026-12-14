package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/naman47vyas/faf-du-proxies/internal/fleet"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://fleet:fleet@localhost:5432/fleet?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := connectWithRetry(ctx, dsn, 10, time.Second)
	if err != nil {
		log.Fatalf("connecting to postgres: %v", err)
	}
	defer pool.Close()

	store := fleet.NewPostgresStore(pool)
	if err := store.Migrate(ctx); err != nil {
		log.Fatalf("running migration: %v", err)
	}

	server := fleet.NewServer(store)
	mux := http.NewServeMux()
	server.Routes(mux)

	addr := ":8080"
	log.Printf("fleet manager listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func connectWithRetry(ctx context.Context, dsn string, attempts int, delay time.Duration) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < attempts; i++ {
		pool, err := pgxpool.New(ctx, dsn)
		if err == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				lastErr = pingErr
				pool.Close()
			}
		} else {
			lastErr = err
		}
		log.Printf("postgres not ready (attempt %d/%d): %v", i+1, attempts, lastErr)
		time.Sleep(delay)
	}
	return nil, lastErr
}
