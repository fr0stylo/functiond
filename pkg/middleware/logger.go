package middleware

import (
	"context"
	"log/slog"
	"time"

	"functiond/pkg/execution"
)

func Logger(logger *slog.Logger) execution.Middleware {
	return func(next execution.Executor) execution.Executor {
		return execution.ExecutorFunc(func(
			ctx context.Context,
			req *execution.Request,
		) (*execution.Result, error) {
			start := time.Now()

			log := logger.With("request_id", req.Id)

			log.DebugContext(ctx, "execution started")

			result, err := next.Execute(ctx, req)

			attrs := []any{
				"duration", time.Since(start),
			}

			switch {
			case err != nil:
				log.ErrorContext(ctx, "execution failed",
					append(attrs, "error", err)...)

			case result != nil && result.Err != nil:
				log.WarnContext(ctx, "workload failed",
					append(attrs, "error", result.Err)...)

			default:
				log.InfoContext(ctx, "execution completed",
					attrs...)
			}

			return result, err
		})
	}
}
