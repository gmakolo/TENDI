package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gmakolo/tendi/internal/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

type testPinger struct{ err error }

func (p testPinger) Ping(context.Context) error { return p.err }

func TestDatabaseHealthHandler(t *testing.T) {
	t.Run("not configured", func(t *testing.T) {
		var pool *pgxpool.Pool
		var pinger database.Pinger
		if pool != nil {
			pinger = pool
		}

		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/health/db", nil)

		databaseHealthHandler(pinger).ServeHTTP(recorder, request)

		if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() != "database is unavailable\n" {
			t.Fatalf("got status %d, want %d", recorder.Code, http.StatusServiceUnavailable)
		}
	})

	t.Run("reachable", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/health/db", nil)

		databaseHealthHandler(testPinger{}).ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK || recorder.Body.String() != "TENDI database is reachable!" {
			t.Fatalf("unexpected response: status=%d body=%q", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("unreachable", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/health/db", nil)

		databaseHealthHandler(testPinger{err: errors.New("connection failed")}).ServeHTTP(recorder, request)

		if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() != "database is unavailable\n" {
			t.Fatalf("got status %d, want %d", recorder.Code, http.StatusServiceUnavailable)
		}
	})
}
