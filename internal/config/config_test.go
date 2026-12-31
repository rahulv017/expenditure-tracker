package config

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

func clearPostgresEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"POSTGRES_HOST",
		"POSTGRES_PORT",
		"POSTGRES_USER",
		"POSTGRES_PASSWORD",
		"POSTGRES_DB",
		"POSTGRES_SSLMODE",
	} {
		oldValue, hadValue := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
		t.Cleanup(func() {
			if hadValue {
				_ = os.Setenv(key, oldValue)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestLoadPostgresDefaults(t *testing.T) {
	clearPostgresEnv(t)
	t.Setenv("POSTGRES_PASSWORD", "secret")

	cfg, err := LoadPostgres()
	if err != nil {
		t.Fatalf("LoadPostgres(): %v", err)
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("Host = %q, want 127.0.0.1", cfg.Host)
	}
	if cfg.Password != "secret" {
		t.Fatalf("Password = %q, want secret", cfg.Password)
	}
	if cfg.Port != 5432 {
		t.Fatalf("Port = %d, want 5432", cfg.Port)
	}
	if cfg.User != "expenditure" {
		t.Fatalf("User = %q, want expenditure", cfg.User)
	}
	if cfg.Database != "expenditure_tracker" {
		t.Fatalf("Database = %q, want expenditure_tracker", cfg.Database)
	}
	if cfg.SSLMode != "disable" {
		t.Fatalf("SSLMode = %q, want disable", cfg.SSLMode)
	}
}

func TestLoadPostgresOverrides(t *testing.T) {
	clearPostgresEnv(t)
	t.Setenv("POSTGRES_HOST", "db.internal")
	t.Setenv("POSTGRES_PORT", "6543")
	t.Setenv("POSTGRES_USER", "tracker")
	t.Setenv("POSTGRES_PASSWORD", "tracker-secret")
	t.Setenv("POSTGRES_DB", "tracker_db")
	t.Setenv("POSTGRES_SSLMODE", "require")

	cfg, err := LoadPostgres()
	if err != nil {
		t.Fatalf("LoadPostgres(): %v", err)
	}
	if cfg.Host != "db.internal" || cfg.Port != 6543 || cfg.User != "tracker" ||
		cfg.Password != "tracker-secret" || cfg.Database != "tracker_db" ||
		cfg.SSLMode != "require" {
		t.Fatalf("LoadPostgres() = %+v", cfg)
	}
}

func TestLoadPostgresValidation(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "missing password",
			env:     map[string]string{"POSTGRES_PASSWORD": ""},
			wantErr: "POSTGRES_PASSWORD",
		},
		{
			name:    "invalid port text",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_PORT": "abc"},
			wantErr: "POSTGRES_PORT",
		},
		{
			name:    "port zero",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_PORT": "0"},
			wantErr: "POSTGRES_PORT",
		},
		{
			name:    "port too large",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_PORT": "70000"},
			wantErr: "POSTGRES_PORT",
		},
		{
			name:    "empty host",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_HOST": ""},
			wantErr: "POSTGRES_HOST",
		},
		{
			name:    "empty user",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_USER": ""},
			wantErr: "POSTGRES_USER",
		},
		{
			name:    "empty database",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_DB": ""},
			wantErr: "POSTGRES_DB",
		},
		{
			name:    "empty sslmode",
			env:     map[string]string{"POSTGRES_PASSWORD": "secret", "POSTGRES_SSLMODE": ""},
			wantErr: "POSTGRES_SSLMODE",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearPostgresEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, err := LoadPostgres()
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadPostgres() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadPostgresErrorDoesNotExposePassword(t *testing.T) {
	clearPostgresEnv(t)
	t.Setenv("POSTGRES_PASSWORD", "super-secret-password")
	t.Setenv("POSTGRES_PORT", "0")

	_, err := LoadPostgres()
	if err == nil {
		t.Fatal("LoadPostgres() error = nil, want error")
	}
	if strings.Contains(err.Error(), "super-secret-password") {
		t.Fatalf("LoadPostgres() error exposes password: %v", err)
	}
}

func TestPostgresConfigDSN(t *testing.T) {
	cfg := PostgresConfig{
		Host:     "db.local",
		Port:     5433,
		User:     "user",
		Password: "p@ss word",
		Database: "expenses",
		SSLMode:  "require",
	}

	parsed, err := url.Parse(cfg.DSN())
	if err != nil {
		t.Fatalf("url.Parse(DSN): %v", err)
	}
	if parsed.Scheme != "postgres" {
		t.Fatalf("scheme = %q, want postgres", parsed.Scheme)
	}
	if parsed.Host != "db.local:5433" {
		t.Fatalf("host = %q, want db.local:5433", parsed.Host)
	}
	if parsed.Path != "/expenses" {
		t.Fatalf("path = %q, want /expenses", parsed.Path)
	}
	if parsed.User.Username() != "user" {
		t.Fatalf("username = %q, want user", parsed.User.Username())
	}
	password, ok := parsed.User.Password()
	if !ok || password != "p@ss word" {
		t.Fatalf("password = %q, ok = %v", password, ok)
	}
	if parsed.Query().Get("sslmode") != "require" {
		t.Fatalf("sslmode = %q, want require", parsed.Query().Get("sslmode"))
	}
}

func TestPostgresConfigDSNIPv6Host(t *testing.T) {
	cfg := PostgresConfig{
		Host:     "::1",
		Port:     5432,
		User:     "user",
		Password: "secret",
		Database: "expenses",
		SSLMode:  "disable",
	}

	parsed, err := url.Parse(cfg.DSN())
	if err != nil {
		t.Fatalf("url.Parse(DSN): %v", err)
	}
	if parsed.Host != "[::1]:5432" {
		t.Fatalf("host = %q, want [::1]:5432", parsed.Host)
	}
}
