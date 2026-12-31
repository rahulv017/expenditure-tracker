package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/rahulv017/expenditure-tracker/internal/config"
	"github.com/rahulv017/expenditure-tracker/internal/migrate"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("migrate-sqlite-to-postgres", flag.ContinueOnError)
	sqlitePath := flags.String("sqlite-db", "expenditure.db", "path to source SQLite database file")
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
	ctx := context.Background()
	data, err := migrate.ReadSQLite(ctx, *sqlitePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read sqlite:", err)
		return 1
	}
	db, err := store.OpenPostgresDB(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open postgres:", err)
		return 1
	}
	defer func() { _ = db.Close() }()

	if err := migrate.Import(ctx, db, data); err != nil {
		fmt.Fprintln(os.Stderr, "import data:", err)
		return 1
	}
	fmt.Printf("migrated categories=%d expenses=%d from %s\n", len(data.Categories), len(data.Expenses), *sqlitePath)
	return 0
}
