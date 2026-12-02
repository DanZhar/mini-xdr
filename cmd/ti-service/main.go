package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DanZhar/mini-xdr/internal/ti/feeds"
	"github.com/DanZhar/mini-xdr/internal/ti/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

const urlhausSource = "urlhaus"

type Config struct {
	HTTPAddr       string
	DatabaseURL    string
	URLhausAuthKey string
}

func loadConfig() Config {
	config := Config{
		HTTPAddr:       ":8080",
		DatabaseURL:    "postgres://xdr:xdr@localhost:5432/ti?sslmode=disable",
		URLhausAuthKey: os.Getenv("URLHAUS_AUTH_KEY"),
	}

	if v, ok := os.LookupEnv("HTTP_ADDR"); ok {
		config.HTTPAddr = v
	}

	if v, ok := os.LookupEnv("DATABASE_URL"); ok {
		config.DatabaseURL = v
	}

	return config
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	err := run(logger)

	if err != nil {
		logger.Error("ti-service failed", "err", err)
		os.Exit(1)
	}

}

func run(logger *slog.Logger) error {
	cfg := loadConfig()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)

	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}

	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}

	store := storage.NewIndicatorStore(pool)
	mux.HandleFunc("GET /indicators/lookup", lookupURLHandler(logger, store))

	if cfg.URLhausAuthKey != "" {
		workerCtx, cancelWorker := context.WithCancel(ctx)
		workerDone := make(chan struct{})

		client := &http.Client{Timeout: time.Minute}
		feedStore := storage.NewFeedStore(pool)

		go func() {
			defer close(workerDone)
			runURLhausWorker(workerCtx, logger, client, store, feedStore, cfg.URLhausAuthKey)
		}()

		defer func() {
			cancelWorker()
			<-workerDone
		}()
	}

	errCh := make(chan error, 1)

	logger.Info("starting server", "addr", cfg.HTTPAddr)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		logger.Info("server stopped")
	}

	return nil
}

func runURLhausWorker(
	ctx context.Context,
	logger *slog.Logger,
	client *http.Client,
	store *storage.IndicatorStore,
	feedStore *storage.FeedStore,
	authKey string,
) {
	for ctx.Err() == nil {
		count, err := refreshURLhaus(ctx, client, store, authKey)
		finishedAt := time.Now()
		if ctx.Err() != nil {
			return
		}

		var lastCount *int
		if err != nil {
			logger.Error("URLhaus import failed", "err", err)
		} else {
			lastCount = &count
			logger.Info("imported URLhaus indicators", "count", count)
		}
		if err := feedStore.RecordFetch(ctx, urlhausSource, finishedAt, lastCount); err != nil && ctx.Err() == nil {
			logger.Error("save URLhaus import status", "err", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Minute):
		}
	}
}

func refreshURLhaus(
	ctx context.Context,
	client *http.Client,
	store *storage.IndicatorStore,
	authKey string,
) (int, error) {
	indicators, err := feeds.FetchURLhaus(ctx, client, authKey)
	if err != nil {
		return 0, err
	}

	if err := store.Upsert(ctx, urlhausSource, indicators); err != nil {
		return 0, fmt.Errorf("save URLhaus indicators: %w", err)
	}

	return len(indicators), nil
}

func healthz(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
