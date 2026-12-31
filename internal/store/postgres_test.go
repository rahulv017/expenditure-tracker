package store

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapPostgresError(t *testing.T) {
	other := errors.New("boom")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "nil", err: nil, want: nil},
		{name: "no rows", err: sql.ErrNoRows, want: ErrNotFound},
		{name: "unique violation", err: &pgconn.PgError{Code: "23505"}, want: ErrConflict},
		{name: "foreign key violation", err: &pgconn.PgError{Code: "23503"}, want: ErrConflict},
		{name: "other error", err: other, want: other},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mapPostgresError(tt.err); !errors.Is(got, tt.want) {
				t.Fatalf("mapPostgresError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsPostgresForeignKeyViolation(t *testing.T) {
	if !isPostgresForeignKeyViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("expected 23503 to be a foreign key violation")
	}
	if isPostgresForeignKeyViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("did not expect 23505 to be a foreign key violation")
	}
	if isPostgresForeignKeyViolation(errors.New("boom")) {
		t.Fatal("did not expect generic error to be a foreign key violation")
	}
}
