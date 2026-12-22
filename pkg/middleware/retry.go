package middleware

import (
	"context"
	"errors"

	"functiond/pkg/execution"
)

var ErrorRetryExhausted = errors.New("retry exhausted")

func Retry(i uint32) execution.Middleware {
	return func(next execution.Executor) execution.Executor {
		return execution.ExecutorFunc(func(
			ctx context.Context,
			req *execution.Request,
		) (*execution.Result, error) {
			if i <= req.Attempt {
				return nil, ErrorRetryExhausted
			}
			for req.Attempt < i {
				if err := ctx.Err(); err != nil {
					return nil, err
				}

				result, err := next.Execute(ctx, req)
				req.Attempt++
				if err == nil {
					return result, nil
				}
				if err != nil && req.Attempt == i {
					return result, errors.Join(ErrorRetryExhausted, err)
				}
			}

			return nil, ErrorRetryExhausted
		})
	}
}
