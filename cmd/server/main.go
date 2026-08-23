package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/config"
	"github.com/11DingKing/typhoon-response-go/internal/httpapi"
	"github.com/11DingKing/typhoon-response-go/internal/service"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
	"github.com/11DingKing/typhoon-response-go/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration failed", "error", err)
		os.Exit(1)
	}
	root, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	store, err := sqlite.Open(root, cfg.DatabasePath)
	if err != nil {
		logger.Error("database failed", "error", err)
		os.Exit(1)
	}
	defer store.Close()
	app, err := service.New(store, clock.Real{}, cfg.SessionTTL)
	if err != nil {
		logger.Error("service failed", "error", err)
		os.Exit(1)
	}
	outbox, err := worker.NewOutbox(store, clock.Real{}, worker.LogSender{Logger: logger}, "server-worker", cfg.WorkerBatchSize)
	if err != nil {
		logger.Error("worker failed", "error", err)
		os.Exit(1)
	}
	workerCtx, cancelWorker := context.WithCancel(root)
	defer cancelWorker()
	go func() {
		if err := outbox.Run(workerCtx, cfg.WorkerInterval); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("worker stopped", "error", err)
		}
	}()
	server := &http.Server{Addr: cfg.ListenAddr, Handler: httpapi.New(app), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	errCh := make(chan error, 1)
	go func() { logger.Info("server listening", "address", cfg.ListenAddr); errCh <- server.ListenAndServe() }()
	select {
	case <-root.Done():
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
			os.Exit(1)
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	cancelWorker()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
		os.Exit(1)
	}
}
