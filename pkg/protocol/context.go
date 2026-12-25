package protocol

import (
	"context"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"go.opentelemetry.io/otel/propagation"
)

type EnvelopeTraceContext struct{}

func (EnvelopeTraceContext) Inject(ctx context.Context, msg *protocolv1.Envelope) {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	msg.Traceparent = carrier.Get("traceparent")
	msg.Tracestate = carrier.Get("tracestate")
}

func (EnvelopeTraceContext) Extract(ctx context.Context, msg *protocolv1.Envelope) context.Context {
	carrier := propagation.MapCarrier{
		"traceparent": msg.GetTraceparent(),
		"tracestate":  msg.GetTracestate(),
	}
	return propagation.TraceContext{}.Extract(ctx, carrier)
}
