package protocol_test

import (
	"context"
	"io"
	"log"
	"log/slog"
	"testing"
	"time"

	"functiond/pkg/agent"
	"functiond/pkg/gateway"
	"functiond/pkg/protocol"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestControlStreamHeartbeatRoundTrip(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previousProvider := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		require.NoError(t, provider.Shutdown(context.Background()))
	})

	logs := heartbeatLogHandler{
		Handler: slog.NewTextHandler(io.Discard, nil),
		reply:   make(chan struct{}, 1),
	}
	previousLogger := slog.Default()
	previousWriter, previousFlags := log.Writer(), log.Flags()
	slog.SetDefault(slog.New(logs))
	t.Cleanup(func() {
		slog.SetDefault(previousLogger)
		log.SetOutput(previousWriter)
		log.SetFlags(previousFlags)
	})

	// Allow time for the gateway's first heartbeat tick.
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	agentSession, gatewaySession := newTestSessions(t, ctx)
	agentDispatcher := protocol.NewDispatcher(agentSession)
	gatewayDispatcher := protocol.NewDispatcher(gatewaySession)
	require.NoError(t, agentDispatcher.Start(protocol.StreamControl, &agent.ControlHandler{}))
	require.NoError(t, gatewayDispatcher.Handle(protocol.StreamControl, gateway.NewControlStream()))

	agentDone := make(chan error, 1)
	gatewayDone := make(chan error, 1)
	go func() { agentDone <- agentDispatcher.Serve(ctx) }()
	go func() { gatewayDone <- gatewayDispatcher.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		waitForHeartbeatDispatcher(t, agentDone)
		waitForHeartbeatDispatcher(t, gatewayDone)
	})

	select {
	case <-logs.reply:
	case <-ctx.Done():
		t.Fatal("gateway did not log a heartbeat reply")
	}

	require.Eventually(t, func() bool {
		return len(recorder.Ended()) >= 2
	}, time.Second, 10*time.Millisecond)

	spans := make(map[string]sdktrace.ReadOnlySpan)
	for _, span := range recorder.Ended() {
		spans[span.Name()] = span
	}
	gatewaySpan := spans["gateway.heartbeat.send"]
	agentSpan := spans["agent.heartbeat"]
	require.NotNil(t, gatewaySpan)
	require.NotNil(t, agentSpan)
	require.Equal(t, gatewaySpan.SpanContext().TraceID(), agentSpan.SpanContext().TraceID())
	require.Equal(t, gatewaySpan.SpanContext().SpanID(), agentSpan.Parent().SpanID())
	require.True(t, agentSpan.Parent().IsRemote())
}

type heartbeatLogHandler struct {
	slog.Handler
	reply chan struct{}
}

func (h heartbeatLogHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Message == "heartbeat" {
		select {
		case h.reply <- struct{}{}:
		default:
		}
	}
	return h.Handler.Handle(ctx, record)
}

func waitForHeartbeatDispatcher(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Error("dispatcher did not stop after cancellation")
	}
}
