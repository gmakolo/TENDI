package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gmakolo/tendi/internal/auth"
	"github.com/gmakolo/tendi/internal/database"
	"github.com/gmakolo/tendi/internal/settings"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cookieSecure, err := settings.LoadCookieSecure()
	if err != nil {
		log.Fatalf("cookie configuration is invalid: %v", err)
	}

	var pool *pgxpool.Pool
	config, err := settings.LoadDatabase()
	if err != nil {
		log.Printf("database health checks unavailable: %v", err)
	} else {
		pool, err = database.NewPool(context.Background(), config)
		if err != nil {
			log.Printf("database health checks unavailable: could not configure connection pool")
		} else {
			defer pool.Close()
		}
	}

	var pinger database.Pinger
	if pool != nil {
		pinger = pool
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/health/db", databaseHealthHandler(pinger))
	var authService *auth.Service
	if pool != nil {
		authService = auth.NewService(auth.NewPostgresStore(pool))
	}
	registerAuthRoutes(mux, authService, cookieSecure)

	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	log.Println("TENDI API listening on :8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server failed: %v", err)
	}
}

func databaseHealthHandler(pool database.Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if pool == nil {
			http.Error(w, "database is unavailable", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "database is unavailable", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err := w.Write([]byte("TENDI database is reachable!"))
		if err != nil {
			log.Printf("could not write database health response: %v", err)
		}
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, err := w.Write([]byte("TENDI API is running!"))
	if err != nil {
		log.Printf("could not write health response: %v", err)
	}
}
