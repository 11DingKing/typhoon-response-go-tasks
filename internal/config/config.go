package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr      string
	DatabasePath    string
	SessionTTL      time.Duration
	WorkerInterval  time.Duration
	WorkerBatchSize int
	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:      env("LISTEN_ADDR", ":8080"),
		DatabasePath:    env("DATABASE_PATH", "./data/response.db"),
		SessionTTL:      12 * time.Hour,
		WorkerInterval:  time.Second,
		WorkerBatchSize: 20,
		ShutdownTimeout: 10 * time.Second,
	}
	var err error
	if cfg.SessionTTL, err = duration("SESSION_TTL", cfg.SessionTTL); err != nil {
		return Config{}, err
	}
	if cfg.WorkerInterval, err = duration("WORKER_INTERVAL", cfg.WorkerInterval); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = duration("SHUTDOWN_TIMEOUT", cfg.ShutdownTimeout); err != nil {
		return Config{}, err
	}
	if cfg.WorkerBatchSize, err = integer("WORKER_BATCH_SIZE", cfg.WorkerBatchSize); err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(cfg.ListenAddr) == "" {
		return Config{}, errors.New("LISTEN_ADDR cannot be empty")
	}
	if strings.TrimSpace(cfg.DatabasePath) == "" {
		return Config{}, errors.New("DATABASE_PATH cannot be empty")
	}
	if cfg.SessionTTL <= 0 || cfg.WorkerInterval <= 0 || cfg.WorkerBatchSize <= 0 {
		return Config{}, errors.New("durations and batch size must be positive")
	}
	return cfg, nil
}

func env(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return strings.TrimSpace(value)
	}
	return fallback
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	value := env(name, "")
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}

func integer(name string, fallback int) (int, error) {
	value := env(name, "")
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}
