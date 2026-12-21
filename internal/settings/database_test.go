package settings

import (
	"os"
	"testing"
)

func TestLoadDatabaseUsesDefaultsAndEscapesCredentials(t *testing.T) {
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_USER", "tendi user")
	t.Setenv("DB_PASSWORD", "secret/word")
	t.Setenv("DB_NAME", "tendi db")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_SSLMODE", "")
	t.Setenv("DB_MAX_CONNS", "")

	config, err := LoadDatabase()
	if err != nil {
		t.Fatalf("LoadDatabase() returned an error: %v", err)
	}
	if config.MaxPoolSize != 5 || config.SSLMode != "disable" {
		t.Fatalf("unexpected defaults: max connections=%d, sslmode=%q", config.MaxPoolSize, config.SSLMode)
	}
	if got := config.ConnectionString(); got != "postgres://tendi%20user:secret%2Fword@localhost:5432/tendi%20db?sslmode=disable" {
		t.Fatalf("unexpected connection string: %q", got)
	}
}

func TestLoadDatabaseRequiresCredentials(t *testing.T) {
	for _, key := range []string{"DB_HOST", "DB_USER", "DB_PASSWORD", "DB_NAME", "DB_PORT", "DB_SSLMODE", "DB_MAX_CONNS"} {
		t.Setenv(key, "")
	}
	_ = os.Unsetenv("DB_HOST")

	if _, err := LoadDatabase(); err == nil {
		t.Fatal("LoadDatabase() succeeded without required credentials")
	}
}

func TestLoadCookieSecure(t *testing.T) {
	t.Setenv("COOKIE_SECURE", "")
	secure, err := LoadCookieSecure()
	if err != nil || secure {
		t.Fatalf("default cookie setting should be false, got secure=%t err=%v", secure, err)
	}

	t.Setenv("COOKIE_SECURE", "true")
	secure, err = LoadCookieSecure()
	if err != nil || !secure {
		t.Fatalf("true cookie setting was not loaded: secure=%t err=%v", secure, err)
	}

	t.Setenv("COOKIE_SECURE", "sometimes")
	if _, err := LoadCookieSecure(); err == nil {
		t.Fatal("invalid cookie setting should return an error")
	}
}
