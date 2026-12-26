package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"claude-memory-sync/internal/api"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/syncapi"
	"claude-memory-sync/internal/tooladapter/supported"
)

const (
	defaultStorageDir = "/data"
	defaultPort       = "8080"
	readHeaderTimeout = 5 * time.Second
	reposDirName      = "repos"
	stateDirName      = "state"
	machinesFileName  = "machines.json"
	extractsDirName   = "extracts"
	extractCleaners   = 2
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx := context.Background()

	storageDir := os.Getenv("MEMORY_STORAGE_DIR")
	if storageDir == "" {
		storageDir = defaultStorageDir
	}

	port := os.Getenv("MEMORY_PORT")
	if port == "" {
		port = defaultPort
	}

	machinesFile := os.Getenv("MEMORY_MACHINES_FILE")
	if machinesFile == "" {
		machinesFile = filepath.Join(storageDir, stateDirName, machinesFileName)
	}

	reposRoot := filepath.Join(storageDir, reposDirName)
	if err := gitserver.EnsureCanonical(ctx, reposRoot); err != nil {
		slog.ErrorContext(ctx, "failed to initialize canonical repository", slog.String("error", err.Error()))
		os.Exit(1)
	}

	pool, err := sessionextract.NewPool(nil, extractCleaners)
	if err != nil {
		slog.ErrorContext(ctx, "failed to initialize extract cleaners", slog.String("error", err.Error()))
		os.Exit(1)
	}
	cleaners := make([]extractstore.Cleaner, 0, len(pool))
	for _, extractor := range pool {
		cleaners = append(cleaners, extractor)
	}

	extracts := extractstore.Store{Dir: filepath.Join(storageDir, extractsDirName)}
	syncHandler := syncapi.New(machines.Store{Path: machinesFile}, reposRoot, machinestore.New(supported.Registry()), extracts, cleaners)
	handler := api.New(syncHandler)
	addr := ":" + port

	slog.InfoContext(ctx, "starting memory-server", slog.String("addr", addr), slog.String("storage_dir", storageDir))

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
	}
	if err := srv.ListenAndServe(); err != nil {
		slog.ErrorContext(ctx, "server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
