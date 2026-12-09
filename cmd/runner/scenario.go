package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"functiond/pkg/deployment"
	"functiond/pkg/manager"
	"functiond/pkg/runtime/shell"
	"functiond/pkg/workerset"
)

func run(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "functiond-rollout-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	manager := manager.NewManager()
	defer manager.Close(ctx)

	v1, err := newRevision(ctx, dir, "v1", 10*time.Second)
	if err != nil {
		return err
	}
	v2, err := newRevision(ctx, dir, "v2", time.Second)
	if err != nil {
		return err
	}

	draining := make(chan struct{})
	deployment := deployment.NewDeployment()
	deployment.Register(&observedRevision{WorkersSet: v1, draining: draining})
	deployment.Register(v2)
	manager.Register(ctx, "test", deployment)
	if err := deployment.Activate(ctx, 1); err != nil {
		return fmt.Errorf("activate v1: %w", err)
	}
	caller, err := manager.RetrieveWorker("test")
	if caller == nil {
		return errors.New("test executor missing after registration")
	}
	if err := expectOutput(ctx, caller, revisionCommand, "v1"); err != nil {
		return fmt.Errorf("cold start: %w", err)
	}
	slog.Info("cold start passed", "revision", "v1")
	if err := rollover(ctx, dir, deployment, caller, draining); err != nil {
		return fmt.Errorf("rollover: %w", err)
	}
	slog.Info("rollover passed", "from", "v1", "to", "v2")
	if err := checkRecovery(ctx, caller); err != nil {
		return fmt.Errorf("v2 recovery: %w", err)
	}

	slog.Info("command failure and timeout recovery passed")
	return checkShutdown(ctx, manager, caller)
}

func newRevision(ctx context.Context, dir, name string, timeout time.Duration) (deployment.WorkersSet, error) {
	factory := shell.NewFactory(shell.WithEnv("REVISION="+name), shell.WithDir(dir))
	ws, err := workerset.NewWorkerSet(ctx,
		workerset.WithConcurency(1),
		workerset.WithTimeout(timeout),
		workerset.WithWorkerFactory(factory),
	)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	return ws, nil
}
