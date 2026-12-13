package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/maazwaqar33/confrenceSchoolmangment/server/internal/classroom"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, os.Args[1:]); err != nil {
		logger.Error("classroom command failed", "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) == 0 || len(args) > 2 || (len(args) == 2 && args[0] != "bootstrap-admin") ||
		(len(args) == 1 && args[0] != "migrate" && args[0] != "serve") {
		return errors.New("usage: classroom migrate | bootstrap-admin USERNAME | serve")
	}
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	dsn, err := os.ReadFile(os.Getenv("CLASSROOM_MYSQL_DSN_FILE"))
	if err != nil {
		return errors.New("CLASSROOM_MYSQL_DSN_FILE must point to a readable MySQL connection file")
	}
	store, err := classroom.Open(startup, strings.TrimRight(string(dsn), "\r\n"), os.Getenv("CLASSROOM_MYSQL_CA_FILE"))
	if err != nil {
		return err
	}
	defer store.Close()
	switch args[0] {
	case "migrate":
		return store.Migrate(startup)
	case "bootstrap-admin":
		password, err := bootstrapPassword()
		if err != nil {
			return err
		}
		return store.Bootstrap(startup, args[1], password)
	default:
		if err := store.Ready(startup); err != nil {
			return errors.New("run classroom migrate with the schema account before serving")
		}
		return serve(ctx, logger, store)
	}
}

func bootstrapPassword() (string, error) {
	path := os.Getenv("CLASSROOM_BOOTSTRAP_PASSWORD_FILE")
	if path == "" {
		return "", errors.New("CLASSROOM_BOOTSTRAP_PASSWORD_FILE is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("could not open the bootstrap password file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 131))
	if err != nil || len(data) > 130 {
		return "", errors.New("could not read the bootstrap password file or the password exceeds 128 bytes")
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r"), nil
}

func serve(ctx context.Context, logger *slog.Logger, store *classroom.Store) error {
	address := os.Getenv("CLASSROOM_ADDR")
	if address == "" {
		address = "127.0.0.1:8444"
	}
	cert, key := os.Getenv("CLASSROOM_TLS_CERT"), os.Getenv("CLASSROOM_TLS_KEY")
	if cert == "" || key == "" {
		return errors.New("CLASSROOM_TLS_CERT and CLASSROOM_TLS_KEY are required")
	}
	conference, err := classroom.OpenConference(os.Getenv("CLASSROOM_LIVEKIT_URL"), os.Getenv("CLASSROOM_LIVEKIT_CREDENTIALS_FILE"), os.Getenv("CLASSROOM_PROJECTION_LAB") == "1")
	if err != nil {
		return err
	}
	if err := conference.EnableRoomControl(ctx, os.Getenv("CLASSROOM_LIVEKIT_CONTROL_URL")); err != nil {
		return err
	}
	documents, err := classroom.OpenDocuments(os.Getenv("CLASSROOM_DOCUMENT_DIR"))
	if err != nil {
		return err
	}
	if documents != nil {
		defer documents.Close()
		startup, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := store.DocumentsReady(startup); err != nil {
			return errors.New("run classroom migrate before enabling documents")
		}
	}
	server := &http.Server{
		Addr:              address,
		Handler:           classroom.NewHandler(store, logger, conference, documents),
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServeTLS(cert, key) }()
	logger.Info("starting HTTPS service", "address", address)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
