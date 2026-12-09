package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"functiond/pkg/deployment"
	"functiond/pkg/execution"
	"functiond/pkg/manager"
)

func rollover(ctx context.Context, dir string, deployment *deployment.Deployment, caller execution.Executor, draining <-chan struct{}) error {
	ctx, cancel := context.WithCancel(ctx)
	var tasks sync.WaitGroup
	defer tasks.Wait()
	defer cancel()
	held := make(chan error, 1)
	tasks.Go(func() {
		const gate = `: > started; while [ ! -f release ]; do sleep 0.02; done; `
		held <- expectOutput(ctx, caller, gate+revisionCommand, "v1")
	})
	if err := waitForHeldCommand(ctx, dir, held); err != nil {
		return err
	}
	if err := checkSaturation(ctx, caller); err != nil {
		return err
	}

	activated := make(chan error, 1)
	tasks.Go(func() { activated <- deployment.Activate(ctx, 2) })
	select {
	case <-draining:
	case err := <-activated:
		return fmt.Errorf("activation returned before drain began: %v", err)
	case <-ctx.Done():
		return ctx.Err()
	}

	if err := expectOutput(ctx, caller, revisionCommand, "v2"); err != nil {
		return fmt.Errorf("route during drain: %w", err)
	}
	select {
	case err := <-activated:
		return fmt.Errorf("activation returned with v1 still leased: %v", err)
	default:
	}
	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); err != nil {
		return err
	}
	if err := <-held; err != nil {
		return fmt.Errorf("finish v1: %w", err)
	}
	return <-activated
}

func waitForHeldCommand(ctx context.Context, dir string, held <-chan error) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		select {
		case err := <-held:
			return fmt.Errorf("v1 exited before release: %v", err)
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}

}

// Notify the scenario when activation has published v2 and begins draining v1.
type observedRevision struct {
	manager.WorkersSet
	draining chan struct{}
	once     sync.Once
}

func (r *observedRevision) Start(ctx context.Context) error {
	return nil
}

func (r *observedRevision) Shutdown(ctx context.Context) error {
	r.once.Do(func() { close(r.draining) })
	return r.WorkersSet.Shutdown(ctx)
}
