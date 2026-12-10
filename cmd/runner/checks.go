package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"functiond/pkg/execution"
	"functiond/pkg/manager"
	"functiond/pkg/pool"
)

const revisionCommand = `printf '%s' "$REVISION"`

func expectOutput(ctx context.Context, caller execution.Executor, command, want string) error {
	r, err := execution.FormRequest([]byte(command))
	if err != nil {
		return err
	}

	result, err := caller.Execute(ctx, r)
	if err != nil {
		return err
	}
	if result == nil {
		return errors.New("missing command result")
	}
	if result.Err != nil {
		return result.Err
	}
	if string(result.Result) != want {
		return fmt.Errorf("got %q, want %q", result.Result, want)
	}
	return nil
}

func checkSaturation(ctx context.Context, caller execution.Executor) error {
	waitCtx, stopWaiting := context.WithTimeout(ctx, 100*time.Millisecond)
	r, err := execution.FormRequest([]byte(revisionCommand))
	if err != nil {
		return err
	}
	_, err = caller.Execute(waitCtx, r)
	stopWaiting()
	if !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("saturated v1: want acquisition deadline, got %v", err)
	}

	return nil
}

func checkRecovery(ctx context.Context, caller execution.Executor) error {
	if err := expectExit(ctx, caller, "printf failed; exit 7", 7, "failed"); err != nil {
		return err
	}

	// v2 has a one-second execution timeout. Give it time to report the killed process.
	guard, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if err := expectExit(guard, caller, "printf started; sleep 30", -1, "started"); err != nil {
		return err
	}
	if err := guard.Err(); err != nil {
		return fmt.Errorf("waiting for v2 execution timeout: %w", err)
	}
	return expectOutput(ctx, caller, revisionCommand, "v2")
}

func expectExit(ctx context.Context, caller execution.Executor, command string, code int, output string) error {
	r, err := execution.FormRequest([]byte(command))
	if err != nil {
		return err
	}

	result, err := caller.Execute(ctx, r)
	if err != nil {
		return err
	}
	var exit *exec.ExitError
	if result == nil || !errors.As(result.Err, &exit) || exit.ExitCode() != code || string(result.Result) != output {
		return fmt.Errorf("expected exit %d and output %q, got %+v", code, output, result)
	}
	return nil
}

func checkShutdown(ctx context.Context, m *manager.WorkerSetManager, caller execution.Executor) error {
	m.Deregister(ctx, "test")

	_, err := m.RetrieveWorker("test")

	if !errors.Is(err, manager.ErrorDeploymentNotExists) {
		return fmt.Errorf(
			"expected deregistered deployment, got %v", err,
		)
	}
	r, err := execution.FormRequest([]byte(revisionCommand))
	if err != nil {
		return err
	}

	if _, err := caller.Execute(ctx, r); !errors.Is(err, pool.ErrPoolClosed) {
		return fmt.Errorf("saved executor after shutdown: want closed pool, got %v", err)
	}
	return nil
}
