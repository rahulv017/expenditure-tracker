package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rahulv017/expenditure-tracker/internal/api"
	"github.com/rahulv017/expenditure-tracker/internal/config"
	"github.com/rahulv017/expenditure-tracker/internal/store"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("expenditure-tracker", flag.ContinueOnError)
	showVersion := flags.Bool("version", false, "print version and exit")
	addr := flags.String("addr", "127.0.0.1:8080", "HTTP listen address")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("expenditure-tracker", version)
		return 0
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg, err := config.LoadPostgres()
	if err != nil {
		logger.Error("load config", "error", err)
		return 1
	}
	database, err := store.OpenPostgres(cfg)
	if err != nil {
		logger.Error("open database", "error", err)
		return 1
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
	}()

	server := &http.Server{
		Addr:              *addr,
		Handler:           api.NewRouter(database, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveError := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", *addr, "postgres_host", cfg.Host, "postgres_db", cfg.Database)
		serveError <- server.ListenAndServe()
	}()

	select {
	case err := <-serveError:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			return 1
		}
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			logger.Error("shutdown failed", "error", err)
			return 1
		}
	}
	return 0
}
