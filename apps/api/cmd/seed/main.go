package main

import (
	"context"
	"log"
	"os"

	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
)

func main() {
	databaseURL := env("DATABASE_URL", "postgres://pase@localhost:5432/pase?sslmode=disable")
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool, postgres.FindMigrationsDir()); err != nil {
		log.Fatal(err)
	}
	store := postgres.NewStore(pool)
	if err := seed.Apply(ctx, store); err != nil {
		log.Fatal(err)
	}
	log.Println("datos de demostración listos")
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
