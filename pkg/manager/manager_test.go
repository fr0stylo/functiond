package manager_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"functiond/pkg/manager"
	"functiond/pkg/manager/mocks"

	"github.com/stretchr/testify/require"
)

func TestRegisterAndRetrieveWorker(t *testing.T) {
	m := manager.NewManager()
	first := mocks.NewMockWorkersSet(t)
	replacement := mocks.NewMockWorkersSet(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, m.Register(ctx, "api", first), context.Canceled)
	got, err := m.RetrieveWorker("api")
	require.ErrorIs(t, err, manager.ErrorDeploymentNotExists)
	require.Nil(t, got)

	require.NoError(t, m.Register(t.Context(), "api", first))
	require.ErrorIs(t, m.Register(t.Context(), "api", replacement), manager.ErrorDeploymentNameAlreadyExists)
	got, err = m.RetrieveWorker("api")
	require.NoError(t, err)
	require.Same(t, first, got)
}

func TestDeregisterReservesNameUntilShutdownCompletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	m := manager.NewManager()
	ws := mocks.NewMockWorkersSet(t)
	replacement := mocks.NewMockWorkersSet(t)
	require.NoError(t, m.Register(ctx, "api", ws))

	started := make(chan struct{})
	release := make(chan struct{})
	ws.EXPECT().Shutdown(ctx).RunAndReturn(func(ctx context.Context) error {
		close(started)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}).Once()
	done := make(chan error, 1)
	go func() { done <- m.Deregister(ctx, "api") }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("shutdown did not start")
	}

	got, err := m.RetrieveWorker("api")
	require.ErrorIs(t, err, manager.ErrorDeploymentIsClosing)
	require.Nil(t, got)
	require.ErrorIs(t, m.Register(ctx, "api", replacement), manager.ErrorDeploymentNameAlreadyExists)
	require.NoError(t, m.Deregister(ctx, "api"))

	close(release)
	require.NoError(t, <-done)
	got, err = m.RetrieveWorker("api")
	require.ErrorIs(t, err, manager.ErrorDeploymentNotExists)
	require.Nil(t, got)
	require.NoError(t, m.Deregister(ctx, "api"))
	require.NoError(t, m.Register(ctx, "api", replacement))
	got, err = m.RetrieveWorker("api")
	require.NoError(t, err)
	require.Same(t, replacement, got)
}

func TestCloseShutsDownEveryEntryAndJoinsFailures(t *testing.T) {
	ctx := t.Context()
	m := manager.NewManager()
	firstErr := errors.New("stop interrupted")
	secondErr := errors.New("drain failed")
	for name, stopErr := range map[string]error{"api": firstErr, "jobs": secondErr, "events": nil} {
		ws := mocks.NewMockWorkersSet(t)
		require.NoError(t, m.Register(ctx, name, ws))
		ws.EXPECT().Shutdown(ctx).Return(stopErr).Once()
	}

	err := m.Close(ctx)
	require.ErrorIs(t, err, firstErr)
	require.ErrorIs(t, err, secondErr)
	require.ErrorContains(t, err, "api")
	require.ErrorContains(t, err, "jobs")
	for _, name := range []string{"api", "jobs", "events"} {
		got, err := m.RetrieveWorker(name)
		require.ErrorIs(t, err, manager.ErrorDeploymentIsClosing)
		require.Nil(t, got)
	}
}

func TestCloseRejectsRegistrationAndLookupDuringShutdown(t *testing.T) {
	ctx := t.Context()
	m := manager.NewManager()
	ws := mocks.NewMockWorkersSet(t)
	require.NoError(t, m.Register(ctx, "api", ws))
	ws.EXPECT().Shutdown(ctx).Run(func(context.Context) {
		got, err := m.RetrieveWorker("unknown")
		require.ErrorIs(t, err, manager.ErrorDeploymentIsClosing)
		require.Nil(t, got)
		require.ErrorIs(t, m.Register(ctx, "new", ws), manager.ErrorDeploymentIsClosing)
	}).Return(nil).Once()

	require.NoError(t, m.Close(ctx))
	require.ErrorIs(t, m.Register(ctx, "new", ws), manager.ErrorDeploymentIsClosing)
}

func TestRepeatedCloseReturnsWithoutBlockingLaterLookups(t *testing.T) {
	m := manager.NewManager()
	ctx := t.Context()
	require.NoError(t, m.Close(ctx))
	require.ErrorIs(t, m.Close(ctx), manager.ErrorDeploymentIsClosing)

	done := make(chan error, 1)
	go func() {
		_, err := m.RetrieveWorker("unknown")
		done <- err
	}()
	select {
	case err := <-done:
		require.ErrorIs(t, err, manager.ErrorDeploymentIsClosing)
	case <-time.After(time.Second):
		t.Fatal("lookup blocked after repeated Close")
	}
}
