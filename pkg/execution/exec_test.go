package execution_test

import (
	"context"
	"errors"
	"testing"

	"functiond/pkg/execution"
	"functiond/pkg/manager"
	"functiond/pkg/manager/mocks"

	"github.com/stretchr/testify/require"
)

func TestExecLooksUpWorkerOnEveryCall(t *testing.T) {
	ctx := t.Context()
	registry := manager.NewManager()
	caller := execution.NewExec(registry, "api")
	req := &execution.Request{Id: "request-1"}
	worker := mocks.NewMockWorkersSet(t)
	require.NoError(t, registry.Register(ctx, "api", worker))
	failure := errors.New("worker failure")
	want := req.FormResult([]byte("partial"), failure)
	worker.EXPECT().Execute(ctx, req).Return(want, failure).Once()
	got, err := caller.Execute(ctx, req)
	require.ErrorIs(t, err, failure)
	require.Same(t, want, got)

	worker.EXPECT().Shutdown(ctx).Return(nil).Once()
	require.NoError(t, registry.Deregister(ctx, "api"))
	got, err = caller.Execute(ctx, req)
	require.ErrorIs(t, err, manager.ErrorDeploymentNotExists)
	require.Equal(t, req.FormResult(nil, manager.ErrorDeploymentNotExists), got)
}

type executorFunc func(context.Context, *execution.Request) (*execution.Result, error)

func (f executorFunc) Execute(ctx context.Context, req *execution.Request) (*execution.Result, error) {
	return f(ctx, req)
}

func TestExecMiddlewareOrder(t *testing.T) {
	ctx := t.Context()
	registry := manager.NewManager()
	worker := mocks.NewMockWorkersSet(t)
	require.NoError(t, registry.Register(ctx, "api", worker))
	var calls []string
	trace := func(name string) execution.Middleware {
		return func(next execution.Executor) execution.Executor {
			return executorFunc(func(ctx context.Context, req *execution.Request) (*execution.Result, error) {
				calls = append(calls, "enter "+name)
				result, err := next.Execute(ctx, req)
				calls = append(calls, "leave "+name)
				return result, err
			})
		}
	}
	req := &execution.Request{Id: "request-2"}
	want := req.FormResult([]byte("ok"), nil)
	worker.EXPECT().Execute(ctx, req).Run(func(context.Context, *execution.Request) { calls = append(calls, "worker") }).Return(want, nil).Once()
	caller := execution.NewExec(registry, "api", trace("first"), trace("second"))
	got, err := caller.Execute(ctx, req)
	require.NoError(t, err)
	require.Same(t, want, got)
	require.Equal(t, []string{"enter second", "enter first", "worker", "leave first", "leave second"}, calls)
}

func TestExecPropagatesRequestIdentity(t *testing.T) {
	ctx := t.Context()
	registry := manager.NewManager()
	worker := mocks.NewMockWorkersSet(t)
	require.NoError(t, registry.Register(ctx, "api", worker))
	caller := execution.NewExec(registry, "api")
	seen := map[string]bool{}
	for range 2 {
		req, err := execution.FormRequest([]byte("same payload"))
		require.NoError(t, err)
		require.NotEmpty(t, req.Id)
		require.False(t, seen[req.Id], "reused request ID %q", req.Id)
		id := req.Id
		seen[id] = true
		worker.EXPECT().Execute(ctx, req).RunAndReturn(func(_ context.Context, received *execution.Request) (*execution.Result, error) {
			require.Same(t, req, received)
			require.Equal(t, id, received.Id)
			return received.FormResult([]byte("ok"), nil), nil
		}).Once()
		result, err := caller.Execute(ctx, req)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, id, result.Id)
	}
}
