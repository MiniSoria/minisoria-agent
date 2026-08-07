package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/minisoria/agent/handler"
	"github.com/minisoria/agent/internal/config"
	"github.com/minisoria/agent/memo"
	"github.com/minisoria/agent/runner"
	"github.com/minisoria/agent/tools"
	"github.com/minisoria/shared/logging"
)

func main() {
	cfg := config.Load()
	logger := logging.Default()
	slog.SetDefault(logger)

	logger.Info("starting minisoria-agent",
		"env", cfg.Environment,
		"addr", cfg.HTTPAddr,
		"api_base_url", cfg.APIBaseURL,
		"note", "Educational — fictional data only. Not affiliated with Soria.",
	)

	client := tools.NewClient(cfg.APIBaseURL, logger)
	api := &handler.API{
		Research: runner.NewService(client, logger),
		Memo:     memo.NewGenerator(client, logger),
		Logger:   logger,
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("http listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	logger.Info("shutdown complete")
}
