package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPostgresHost    = "127.0.0.1"
	defaultPostgresPort    = 5432
	defaultPostgresUser    = "expenditure"
	defaultPostgresDB      = "expenditure_tracker"
	defaultPostgresSSLMode = "disable"
)

type PostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

func (c PostgresConfig) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Path:   c.Database,
	}
	query := u.Query()
	query.Set("sslmode", c.SSLMode)
	u.RawQuery = query.Encode()
	return u.String()
}

func LoadPostgres() (PostgresConfig, error) {
	portValue := strings.TrimSpace(envOrDefault("POSTGRES_PORT", strconv.Itoa(defaultPostgresPort)))
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		return PostgresConfig{}, fmt.Errorf("POSTGRES_PORT must be an integer between 1 and 65535")
	}

	cfg := PostgresConfig{
		Host:     strings.TrimSpace(envOrDefault("POSTGRES_HOST", defaultPostgresHost)),
		Port:     port,
		User:     strings.TrimSpace(envOrDefault("POSTGRES_USER", defaultPostgresUser)),
		Password: os.Getenv("POSTGRES_PASSWORD"),
		Database: strings.TrimSpace(envOrDefault("POSTGRES_DB", defaultPostgresDB)),
		SSLMode:  strings.TrimSpace(envOrDefault("POSTGRES_SSLMODE", defaultPostgresSSLMode)),
	}

	switch {
	case cfg.Host == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_HOST must not be empty")
	case cfg.User == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_USER must not be empty")
	case cfg.Password == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_PASSWORD is required")
	case cfg.Database == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_DB must not be empty")
	case cfg.SSLMode == "":
		return PostgresConfig{}, fmt.Errorf("POSTGRES_SSLMODE must not be empty")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
