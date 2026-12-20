package main

import (
	"flag"
	"fmt"
	"os"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("expenditure-tracker", flag.ContinueOnError)
	showVersion := flags.Bool("version", false, "print version and exit")

	if err := flags.Parse(args); err != nil {
		return 2
	}

	if *showVersion {
		fmt.Println("expenditure-tracker", version)
		return 0
	}

	fmt.Fprintln(os.Stderr, "expenditure-tracker is not implemented yet")
	return 1
}
