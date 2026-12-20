package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	"github.com/gmakolo/tendi/internal/settings"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "up" {
		log.Fatal("usage: go run ./cmd/migrate up")
	}

	config, err := settings.LoadDatabase()
	if err != nil {
		log.Fatalf("database configuration is invalid: %v", err)
	}

	db, err := sql.Open("pgx", config.ConnectionString())
	if err != nil {
		log.Fatalf("could not configure migration connection: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("could not connect to PostgreSQL: %v", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatalf("could not configure migration tool: %v", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		log.Fatalf("could not apply database migrations: %v", err)
	}
	fmt.Println("Database migrations are up to date.")
}
