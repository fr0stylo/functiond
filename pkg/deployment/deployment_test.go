package deployment_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"functiond/pkg/deployment"
	"functiond/pkg/deployment/mocks"
	"functiond/pkg/execution"
	"functiond/pkg/pool"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type callerKey struct{}

func hasCallerContext(t *testing.T) func(context.Context) bool {
	return func(ctx context.Context) bool {
		return ctx != nil && ctx.Value(callerKey{}) == t
	}
}

func TestDeploymentRequiresActiveRevision(t *testing.T) {
	ctx := t.Context()
	d := deployment.NewDeployment()
	require.NoError(t, d.Start(ctx))
	require.NoError(t, d.Shutdown(ctx))
	require.ErrorIs(t, d.Activate(ctx, 1), deployment.ErrDeploymentNoRevision)

	ws := mocks.NewMockWorkersSet(t)
	d.Register(ws)
	for _, revision := range []int{-1, 0, 2} {
		require.ErrorIs(t, d.Activate(ctx, revision), deployment.ErrDeploymentNoRevision)
	}
	r, err := execution.FormRequest([]byte("request"))
	require.NoError(t, err)
	result, err := d.Execute(ctx, r)
	require.ErrorIs(t, err, deployment.ErrDeploymentNoRevision)
	require.Nil(t, result)
}

func TestDeploymentFailedStartKeepsPreviousRevision(t *testing.T) {
	ctx := t.Context()
	d := deployment.NewDeployment()
	v1, v2 := mocks.NewMockWorkersSet(t), mocks.NewMockWorkersSet(t)
	d.Register(v1)
	d.Register(v2)
	v1.EXPECT().Start(ctx).Return(nil).Once()
	require.NoError(t, d.Activate(ctx, 1))

	startErr := errors.New("worker startup failed")
	v2.EXPECT().Start(ctx).Return(startErr).Once()
	err := d.Activate(ctx, 2)
	require.ErrorIs(t, err, deployment.ErrorDeploymentFailed)
	require.ErrorIs(t, err, startErr)

	r, err := execution.FormRequest([]byte("request"))
	require.NoError(t, err)
	want := &execution.Result{Result: []byte("v1")}
	v1.EXPECT().Execute(mock.MatchedBy(hasCallerContext(t)), r).Return(want, nil).Once()

	got, err := d.Execute(context.WithValue(ctx, callerKey{}, t), r)
	require.NoError(t, err)
	require.Same(t, want, got)
}

func TestDeploymentRoutesToNewRevisionDuringDrain(t *testing.T) {
	// Bound the drain so a regression that holds the routing lock fails promptly.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	d := deployment.NewDeployment()
	v1, v2 := mocks.NewMockWorkersSet(t), mocks.NewMockWorkersSet(t)
	d.Register(v1)
	d.Register(v2)
	v1.EXPECT().Start(ctx).Return(nil).Once()
	require.NoError(t, d.Activate(ctx, 1))

	draining := make(chan struct{})
	release := make(chan struct{})
	v1.EXPECT().Shutdown(ctx).RunAndReturn(func(ctx context.Context) error {
		close(draining)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}).Once()
	v2.EXPECT().Start(ctx).Return(nil).Once()
	body := []byte("request")
	want := &execution.Result{Result: []byte("v2")}
	r, err := execution.FormRequest(body)
	require.NoError(t, err)

	v2.EXPECT().Execute(mock.MatchedBy(hasCallerContext(t)), r).Return(want, nil).Once()

	done := make(chan struct{})
	var activationErr error
	go func() {
		defer close(done)
		activationErr = d.Activate(ctx, 2)
	}()
	defer func() { cancel(); <-done }()
	select {
	case <-draining:
	case <-done:
		t.Fatalf("activation finished before draining v1: %v", activationErr)
	case <-ctx.Done():
		t.Fatal("timed out waiting for v1 to begin draining")
	}

	got, err := d.Execute(context.WithValue(ctx, callerKey{}, t), r)
	require.NoError(t, err)
	require.Same(t, want, got)
	close(release)
	<-done
	require.NoError(t, activationErr)
}

func TestDeploymentDrainFailureKeepsNewRevision(t *testing.T) {
	ctx := t.Context()
	d := deployment.NewDeployment()
	v1, v2 := mocks.NewMockWorkersSet(t), mocks.NewMockWorkersSet(t)
	d.Register(v1)
	d.Register(v2)
	v1.EXPECT().Start(ctx).Return(nil).Once()
	require.NoError(t, d.Activate(ctx, 1))

	drainErr := errors.New("worker shutdown failed")
	v2.EXPECT().Start(ctx).Return(nil).Once()
	v1.EXPECT().Shutdown(ctx).Return(drainErr).Once()
	err := d.Activate(ctx, 2)
	require.ErrorIs(t, err, deployment.ErrorDeploymentDrainFailed)
	require.ErrorIs(t, err, drainErr)

	body := []byte("request")
	execErr := errors.New("execution failed")
	r, err := execution.FormRequest(body)
	require.NoError(t, err)

	v2.EXPECT().Execute(mock.MatchedBy(hasCallerContext(t)), r).Return(nil, execErr).Once()

	_, err = d.Execute(context.WithValue(ctx, callerKey{}, t), r)
	require.ErrorIs(t, err, execErr)
}

func TestDeploymentShutdownVisitsAllRevisions(t *testing.T) {
	ctx := t.Context()
	d := deployment.NewDeployment()
	active := mocks.NewMockWorkersSet(t)
	d.Register(active)
	active.EXPECT().Start(ctx).Return(nil).Once()
	require.NoError(t, d.Activate(ctx, 1))
	active.EXPECT().Shutdown(ctx).Return(errors.New("first revision failed")).Once()

	closed := mocks.NewMockWorkersSet(t)
	d.Register(closed)
	closed.EXPECT().Shutdown(ctx).Return(fmt.Errorf("already stopped: %w", pool.ErrPoolClosed)).Once()

	inactive := mocks.NewMockWorkersSet(t)
	d.Register(inactive)
	inactive.EXPECT().Shutdown(ctx).Return(errors.New("inactive stop failed")).Once()

	err := d.Shutdown(ctx)
	require.ErrorContains(t, err, "first revision failed")
	require.ErrorContains(t, err, "inactive stop failed")
	require.NotContains(t, err.Error(), pool.ErrPoolClosed.Error())
}
