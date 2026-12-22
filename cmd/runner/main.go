package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"functiond/pkg/telemetry"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	shutdown, err := telemetry.InitTracing(ctx)
	if err != nil {
		cancel()
		slog.Error("initialize tracing failed", "error", err)
		os.Exit(1)
	}

	err = run(ctx)
	cancel()

	flushCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	flushErr := shutdown(flushCtx)
	stop()
	if flushErr != nil {
		slog.Error("trace shutdown failed", "error", flushErr)
	}

	if err != nil {
		slog.Error("rollout failed", "error", err)
		os.Exit(1)
	}

	if flushErr != nil {
		os.Exit(1)
	}
	slog.Info("rollout passed")
}
