package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/macielcr7/vms-gateway/internal/app"
	"github.com/macielcr7/vms-gateway/internal/config"
	logshared "github.com/macielcr7/vms-gateway/internal/infra/log/shared"
	otelsetup "github.com/macielcr7/vms-gateway/internal/infra/observability/otel"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		panic(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		if err := probeReadiness(context.Background(), cfg.Port); err != nil {
			slog.Error("gateway not ready", "err", err)
			os.Exit(1)
		}
		return
	}
	slog.SetDefault(logshared.New(cfg.LogLevel))

	shutdownOTEL, err := otelsetup.Setup(context.Background(), "vms-gateway")
	if err != nil {
		slog.Error("otel setup failed", "err", err)
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownOTEL(shutdownCtx); err != nil {
			slog.Error("otel shutdown failed", "err", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, cfg); err != nil {
		slog.Error("run failed", "err", err)
		panic(err)
	}
}
