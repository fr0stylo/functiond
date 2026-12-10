package middleware_test

import (
	"context"
	"errors"
	"testing"

	"functiond/pkg/execution"
	"functiond/pkg/middleware"

	"github.com/stretchr/testify/require"
)

func TestRetry(t *testing.T) {
	workerErr := errors.New("worker failed")
	for _, tc := range []struct {
		name         string
		limit, start uint32
		outcomes     []error
		exhausted    bool
	}{
		{name: "first attempt succeeds", limit: 3, outcomes: []error{nil}},
		{name: "last attempt succeeds", limit: 3, outcomes: []error{workerErr, workerErr, nil}},
		{name: "last attempt fails", limit: 3, outcomes: []error{workerErr, workerErr, workerErr}, exhausted: true},
		{name: "resumed request uses remaining attempt", limit: 3, start: 2, outcomes: []error{nil}},
		{name: "zero budget", exhausted: true},
		{name: "budget already spent", limit: 2, start: 2, exhausted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			req := &execution.Request{Id: "request-1", Attempt: tc.start}
			var last *execution.Result
			calls := 0
			next := execution.ExecutorFunc(func(_ context.Context, received *execution.Request) (*execution.Result, error) {
				require.Less(t, calls, len(tc.outcomes), "unexpected executor call")
				require.Same(t, req, received)
				require.Equal(t, "request-1", received.Id)
				require.Equal(t, tc.start+uint32(calls), received.Attempt)
				err := tc.outcomes[calls]
				calls++
				last = received.FormResult([]byte("worker output"), err)
				return last, err
			})
			got, err := middleware.Retry(tc.limit)(next).Execute(ctx, req)
			require.Equal(t, len(tc.outcomes), calls)
			require.Equal(t, tc.start+uint32(calls), req.Attempt)
			if calls == 0 {
				require.Nil(t, got)
			} else {
				require.Same(t, last, got)
			}
			if tc.exhausted {
				require.ErrorIs(t, err, middleware.ErrorRetryExhausted)
				if calls > 0 {
					require.ErrorIs(t, err, workerErr)
				}
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestRetryStopsOnCancellation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wantCalls int
	}{
		{"before first attempt", 0},
		{"between attempts", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.wantCalls == 0 {
				cancel()
			}
			calls := 0
			next := execution.ExecutorFunc(func(context.Context, *execution.Request) (*execution.Result, error) {
				calls++
				cancel()
				return nil, errors.New("worker failed")
			})
			_, err := middleware.Retry(3)(next).Execute(ctx, &execution.Request{})
			require.ErrorIs(t, err, context.Canceled)
			require.Equal(t, tc.wantCalls, calls)
		})
	}
}
