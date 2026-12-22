package middleware

import (
	"context"

	"functiond/pkg/execution"
	"functiond/pkg/telemetry"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func Trace(t trace.Tracer) execution.Middleware {
	return func(next execution.Executor) execution.Executor {
		return execution.ExecutorFunc(func(
			ctx context.Context,
			req *execution.Request,
		) (*execution.Result, error) {
			ctx, span := telemetry.CreateChildSpan(ctx, "middleware::trace",
				attribute.String("execution.id", req.Id),
				attribute.Int64("execution.attempt", int64(req.Attempt)),
			)

			defer span.End(trace.WithStackTrace(true))

			r, err := next.Execute(ctx, req)
			if err != nil {
				span.SetStatus(codes.Error, "Error")
				span.RecordError(err)
			}

			return r, err
		})
	}
}
