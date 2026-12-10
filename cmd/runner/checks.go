package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"functiond/pkg/execution"
	"functiond/pkg/manager"
)

const revisionCommand = `printf '%s' "$REVISION"`

func executeCommand(ctx context.Context, caller execution.Executor, command string) (*execution.Result, error) {
	req, err := execution.FormRequest([]byte(command))
	if err != nil {
		return nil, err
	}
	return caller.Execute(ctx, req)
}

func expectOutput(ctx context.Context, caller execution.Executor, command, want string) error {
	result, err := executeCommand(ctx, caller, command)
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
	defer stopWaiting()
	_, err := executeCommand(waitCtx, caller, revisionCommand)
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
	result, err := executeCommand(ctx, caller, command)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != code {
		return fmt.Errorf("expected exit %d, got %v", code, err)
	}
	if result == nil || !errors.Is(result.Err, exit) || string(result.Result) != output {
		return fmt.Errorf("expected exit %d and output %q, got %+v", code, output, result)
	}
	return nil
}

func checkShutdown(ctx context.Context, m *manager.WorkerSetManager, caller execution.Executor) error {
	if err := m.Deregister(ctx, "test"); err != nil {
		return err
	}
	if _, err := executeCommand(ctx, caller, revisionCommand); !errors.Is(err, manager.ErrorDeploymentNotExists) {
		return fmt.Errorf("execute after deregistration: want missing deployment, got %v", err)
	}
	return nil
}
