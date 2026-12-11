package middleware

import (
	"context"
	"functiond/pkg/execution"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func Trace(t trace.Tracer) execution.Middleware {
	return func(next execution.Executor) execution.Executor {
		return execution.ExecutorFunc(func(
			ctx context.Context,
			req *execution.Request,
		) (*execution.Result, error) {
			ctx, span := t.Start(ctx, "middleware::trace")
			defer span.End(trace.WithStackTrace(true))
			r, err := next.Execute(ctx, req)
			span.SetStatus(codes.Ok, "Ok")
			if err != nil {
				span.SetStatus(codes.Error, "Error")
				span.RecordError(err)
			}

			return r, err
		})
	}
}
