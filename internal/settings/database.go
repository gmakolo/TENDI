package settings

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// Database contains the connection settings read from the environment.
type Database struct {
	Host        string
	Port        uint16
	User        string
	Password    string
	Name        string
	SSLMode     string
	MaxPoolSize int32
}

// LoadDatabase reads database settings without printing secret values.
func LoadDatabase() (Database, error) {
	config := Database{
		Host:        os.Getenv("DB_HOST"),
		User:        os.Getenv("DB_USER"),
		Password:    os.Getenv("DB_PASSWORD"),
		Name:        os.Getenv("DB_NAME"),
		SSLMode:     envOrDefault("DB_SSLMODE", "disable"),
		MaxPoolSize: 5,
	}

	port, err := parseUint16("DB_PORT", envOrDefault("DB_PORT", "5432"))
	if err != nil {
		return Database{}, err
	}
	config.Port = port

	poolSize, err := strconv.ParseInt(envOrDefault("DB_MAX_CONNS", "5"), 10, 32)
	if err != nil || poolSize < 1 {
		return Database{}, errors.New("DB_MAX_CONNS must be a positive integer")
	}
	config.MaxPoolSize = int32(poolSize)

	if config.Host == "" || config.User == "" || config.Password == "" || config.Name == "" {
		return Database{}, errors.New("DB_HOST, DB_USER, DB_PASSWORD, and DB_NAME must be set")
	}
	if config.SSLMode != "disable" && config.SSLMode != "require" && config.SSLMode != "verify-ca" && config.SSLMode != "verify-full" {
		return Database{}, errors.New("DB_SSLMODE must be disable, require, verify-ca, or verify-full")
	}

	return config, nil
}

// LoadCookieSecure controls whether the authentication cookie requires HTTPS.
// It defaults to false for local HTTP development and should be true in production.
func LoadCookieSecure() (bool, error) {
	value := envOrDefault("COOKIE_SECURE", "false")
	secure, err := strconv.ParseBool(value)
	if err != nil {
		return false, errors.New("COOKIE_SECURE must be true or false")
	}
	return secure, nil
}

// ConnectionString safely escapes credentials and database names for URL use.
func (c Database) ConnectionString() string {
	connectionURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%d", c.Host, c.Port),
		Path:   "/" + c.Name,
	}
	query := connectionURL.Query()
	query.Set("sslmode", c.SSLMode)
	connectionURL.RawQuery = query.Encode()
	return connectionURL.String()
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func parseUint16(key, value string) (uint16, error) {
	parsed, err := strconv.ParseUint(value, 10, 16)
	if err != nil || parsed == 0 {
		return 0, fmt.Errorf("%s must be a valid port number", key)
	}
	return uint16(parsed), nil
}
