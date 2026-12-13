// Command trackingfob-server runs the trackingfob HTTP API.
//
// Usage:
//
//	trackingfob-server                         serve the API (default)
//	trackingfob-server serve                   same as above
//	trackingfob-server admin create --email E  create an administrator (password from stdin)
//	trackingfob-server openapi                 print the OpenAPI 3.1 document
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/config"
	"github.com/jedipunkz/trackingfob/api/internal/database"
	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/httpapi"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const (
	startupDBTimeout = 30 * time.Second
	shutdownTimeout  = 10 * time.Second
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("trackingfob-server exited with error", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return serve()
	}
	switch args[0] {
	case "serve":
		return serve()
	case "openapi":
		return printOpenAPI(os.Stdout)
	case "admin":
		if len(args) < 2 || args[1] != "create" {
			return errors.New("usage: trackingfob-server admin create --email <email>")
		}
		return adminCreate(args[2:], os.Stdin, os.Stderr)
	case "version":
		fmt.Println(version)
		return nil
	default:
		return fmt.Errorf("unknown command %q (want serve, admin create, openapi, version)", args[0])
	}
}

func newLogger(level slog.Level) *slog.Logger {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)
	return logger
}

func serve() error {
	cfg, err := config.LoadServer()
	if err != nil {
		return err
	}
	logger := newLogger(cfg.LogLevel)
	keys, err := auth.LoadKeySet(cfg.JWTSigningKeyFile, cfg.JWTVerifyKeyFiles)
	if err != nil {
		return err
	}
	if cfg.AllowPrivateNetworks {
		logger.Warn("ALLOW_PRIVATE_NETWORKS is enabled: SSRF protection is off (local testing only)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL(), startupDBTimeout)
	if err != nil {
		return fmt.Errorf("database %s:%d: %w", cfg.DBHost, cfg.DBPort, err)
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, logger); err != nil {
		return err
	}

	feeds := &feed.Service{
		Client:        safehttp.New(safehttp.Options{Version: version, AllowPrivateNetworks: cfg.AllowPrivateNetworks}),
		Pool:          pool,
		Sanitizer:     feed.NewSanitizer(),
		RetentionDays: cfg.RetentionDays,
		Logger:        logger,
	}
	handler := httpapi.NewHandler(version, httpapi.Deps{
		Pool:               pool,
		Keys:               keys,
		Feeds:              feeds,
		Logger:             logger,
		TrustedProxies:     cfg.TrustedProxies(),
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
	})
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// POST /subscriptions waits up to 30 s for the initial fetch.
		WriteTimeout:   60 * time.Second,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 16,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.ListenAddr, "version", version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// printOpenAPI writes the OpenAPI 3.1 document. It needs no configuration.
func printOpenAPI(w io.Writer) error {
	_, api := httpapi.New(version, httpapi.Deps{Logger: slog.New(slog.DiscardHandler)})
	b, err := json.MarshalIndent(api.OpenAPI(), "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

// adminCreate creates an administrator. The password is read from stdin
// (without echo when stdin is a terminal).
func adminCreate(args []string, stdin *os.File, prompt io.Writer) error {
	fs := flag.NewFlagSet("admin create", flag.ContinueOnError)
	emailFlag := fs.String("email", "", "email address of the administrator")
	if err := fs.Parse(args); err != nil {
		return err
	}
	email, err := auth.NormalizeEmail(*emailFlag)
	if err != nil {
		return errors.New("--email: a valid email address is required")
	}
	cfg, err := config.LoadServer()
	if err != nil {
		return err
	}
	logger := newLogger(cfg.LogLevel)

	var password string
	if term.IsTerminal(int(stdin.Fd())) { //nolint:gosec // File descriptors fit in int.
		_, _ = fmt.Fprint(prompt, "Password: ")
		b, err := term.ReadPassword(int(stdin.Fd())) //nolint:gosec // File descriptors fit in int.
		_, _ = fmt.Fprintln(prompt)
		if err != nil {
			return fmt.Errorf("read password: %w", err)
		}
		password = string(b)
	} else {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read password: %w", err)
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := database.Open(ctx, cfg.DatabaseURL(), startupDBTimeout)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, logger); err != nil {
		return err
	}
	u, err := db.New(pool).CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: hash, IsAdmin: true})
	if err != nil {
		return fmt.Errorf("create user (does %s already exist?): %w", email, err)
	}
	logger.Info("administrator created", "user_id", u.ID)
	return nil
}
