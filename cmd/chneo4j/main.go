// Command chneo4j stores the network of a UK company — its officers and persons with
// significant control, and recursively those of the companies among them — in Neo4j, using
// the Companies House Public Data API.
//
// Usage:
//
//	chneo4j COMPANY_NUMBER
//
// Configuration comes from environment variables, read from a .env file in the working
// directory if there is one; see the README.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
	"github.com/angelospanag/companies-house-neo4j-go/internal/config"
	"github.com/angelospanag/companies-house-neo4j-go/internal/graph"
	"github.com/joho/godotenv"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	// Variables already set in the environment win over the .env file.
	err := godotenv.Load()
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		err = run(ctx, os.Args[1:], os.Environ(), os.Stderr)
	}
	stop()

	switch {
	case err == nil:
	case errors.Is(err, flag.ErrHelp):
	default:
		fmt.Fprintln(os.Stderr, "chneo4j:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args, environ []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("chneo4j", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(fs.Output(), "Usage: chneo4j COMPANY_NUMBER")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("expected exactly one company number")
	}
	companyNumber := fs.Arg(0)

	cfg, err := config.Load(environ)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	driver, err := neo4j.NewDriver(
		cfg.Neo4jURI,
		neo4j.BasicAuth(cfg.Neo4jUser, cfg.Neo4jPassword, ""),
	)
	if err != nil {
		return fmt.Errorf("neo4j: %w", err)
	}
	defer func() { _ = driver.Close(context.WithoutCancel(ctx)) }()
	if err := driver.VerifyConnectivity(ctx); err != nil {
		return fmt.Errorf("neo4j: %w", err)
	}

	client := companieshouse.NewClient(cfg.CompaniesHouseAPIKey, cfg.RateLimitRPS, cfg.RateLimitBurst).
		WithBaseURL(cfg.CompaniesHouseBaseURL)
	walker := graph.NewWalker(client, graph.NewNeo4jStore(driver), logger)

	start := time.Now()
	if err := walker.Walk(ctx, companyNumber); err != nil {
		return err
	}
	logger.Info("stored company network in Neo4j",
		"company", companyNumber,
		"companies", walker.Companies(),
		"took", time.Since(start).Round(time.Millisecond))
	return nil
}
