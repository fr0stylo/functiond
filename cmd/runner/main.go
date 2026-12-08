package main

import (
	"context"
	"log/slog"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	err := run(ctx)
	cancel()
	if err != nil {
		slog.Error("rollout failed", "error", err)
		os.Exit(1)
	}
	slog.Info("rollout passed")
}
