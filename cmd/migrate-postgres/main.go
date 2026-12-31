package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/rahulv017/expenditure-tracker/internal/config"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("migrate-postgres", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %v\n", flags.Args())
		flags.Usage()
		return 2
	}

	cfg, err := config.LoadPostgres()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	db, err := store.OpenPostgresDB(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open postgres:", err)
		return 1
	}
	defer func() { _ = db.Close() }()

	if err := store.ApplyPostgresMigrations(db); err != nil {
		fmt.Fprintln(os.Stderr, "apply migrations:", err)
		return 1
	}
	fmt.Println("postgres migrations applied")
	return 0
}
