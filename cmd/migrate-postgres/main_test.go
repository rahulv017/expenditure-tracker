package main

import "testing"

func TestRunRejectsUnknownFlag(t *testing.T) {
	if got := run([]string{"--unknown"}); got != 2 {
		t.Fatalf("run() = %d, want 2", got)
	}
}

func TestRunRejectsUnexpectedArgs(t *testing.T) {
	if got := run([]string{"extra"}); got != 2 {
		t.Fatalf("run() = %d, want 2", got)
	}
}

func TestRunRequiresPostgresConfig(t *testing.T) {
	t.Setenv("POSTGRES_PASSWORD", "")
	if got := run(nil); got != 1 {
		t.Fatalf("run() = %d, want 1", got)
	}
}
