// Command ishrink is a file-based URL shortener. One binary runs the redirect
// server and, depending on the name it is called by, the add_url, list_urls
// and delete_url tools.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed VERSION
var versionFile string

const (
	reloadInterval  = time.Second
	shutdownTimeout = 5 * time.Second
)

const usage = `Usage: ishrink [command] [arguments]

Commands:
  serve         Run the redirect server (default)
  add_url       Add a short URL
  list_urls     List URL files or the entries of one file
  delete_url    Delete short URLs
  --version     Show the version
  --help        Show this help message

The commands can also be called directly by name inside the container.
`

type command func(cfg Config, args []string, stdout io.Writer) int

var commands = map[string]command{
	"add_url":    addCommand,
	"list_urls":  listCommand,
	"delete_url": deleteCommand,
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Exit(dispatch(ctx, os.Args, os.Getenv, os.Stdout, os.Stderr))
}

func dispatch(ctx context.Context, argv []string, getenv func(string) string, stdout, stderr io.Writer) int {
	name, args := filepath.Base(argv[0]), argv[1:]
	if _, ok := commands[name]; !ok {
		name = "serve"
		if len(args) > 0 {
			name, args = args[0], args[1:]
		}
	}

	cfg := loadConfig(getenv)
	if run, ok := commands[name]; ok {
		return run(cfg, args, stdout)
	}

	switch name {
	case "serve":
		if len(args) > 0 {
			break
		}
		if err := serve(ctx, cfg, stdout); err != nil {
			fmt.Fprintf(stderr, "ERROR: %v\n", err)
			return 1
		}
		return 0
	case "--version":
		fmt.Fprintln(stdout, strings.TrimSpace(versionFile))
		return 0
	case "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprint(stderr, usage)
	return 1
}

// serve answers redirect requests until ctx is cancelled, picking up changes
// to the URL files as they happen.
func serve(ctx context.Context, cfg Config, out io.Writer) error {
	if err := cfg.validateServer(); err != nil {
		return err
	}
	logger := log.New(out, "", log.LstdFlags|log.LUTC)

	if err := os.MkdirAll(cfg.URLsDir, 0o755); err != nil {
		return err
	}
	store := NewStore(cfg.URLsDir, logger)
	if err := store.Refresh(); err != nil {
		return err
	}

	network, address := cfg.listenAddress()
	listener, err := net.Listen(network, address)
	if err != nil {
		return fmt.Errorf("start HTTP server: %w", err)
	}
	server := &http.Server{
		Handler:           newHandler(store, cfg, logger.Writer()),
		ErrorLog:          logger,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       75 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()
	logger.Printf("ishrink %s listening on %s", strings.TrimSpace(versionFile), listener.Addr())

	ticker := time.NewTicker(reloadInterval)
	defer ticker.Stop()
	lastError := ""
	for {
		select {
		case <-ticker.C:
			message := ""
			if err := store.Refresh(); err != nil {
				message = err.Error()
			}
			// Report a persistent problem once, not on every tick.
			if message != "" && message != lastError {
				logger.Printf("ERROR: reload failed, keeping current redirects: %s", message)
			}
			lastError = message
		case err := <-serverErr:
			return fmt.Errorf("HTTP server: %w", err)
		case <-ctx.Done():
			logger.Printf("Shutting down")
			shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()
			if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
				return fmt.Errorf("stop HTTP server: %w", err)
			}
			return nil
		}
	}
}
