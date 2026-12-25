package gateway

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"functiond/pkg/telemetry"

	"github.com/quic-go/quic-go"
)

type RegistrationCallback func(
	ctx context.Context,
	node *Node,
) error

type ControlStream struct {
	onRegistration RegistrationCallback
}

func NewControlStream() *ControlStream {
	return &ControlStream{}
}

func (r *ControlStream) Handle(ctx context.Context, stream *quic.Stream) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	exec := protocol.NewChannel(ctx, stream, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	}, protocol.EnvelopeTraceContext{})

	go r.loopHeartbeat(ctx, stream, exec)

	return exec.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
		switch t := msg.GetPayload().(type) {
		case *protocolv1.Envelope_Heartbeat:
			return r.handleHeartbeat(ctx, t.Heartbeat)
		case *protocolv1.Envelope_NodeRegistration:
			return r.handleNodeRegistration(ctx, sender, t.NodeRegistration)
		default:
			return errors.ErrUnsupported
		}
	})
}

func (r *ControlStream) loopHeartbeat(ctx context.Context, stream *quic.Stream, sender protocol.Sender[*protocolv1.Envelope]) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()

	for {
		select {
		case <-t.C:
			sendCtx, span := telemetry.CreateChildSpan(ctx, "gateway.heartbeat.send")
			err := sender.Send(sendCtx, &protocolv1.Envelope{
				RequestId: rand.Uint64(),
				Payload: &protocolv1.Envelope_Heartbeat{
					Heartbeat: &protocolv1.Heartbeat{
						T: uint64(time.Now().UnixMicro()),
					},
				},
			})
			telemetry.SetError(span, err)
			span.End()
		case <-ctx.Done():
			return
		case <-stream.Context().Done():
			return
		}
	}
}

func (r *ControlStream) handleHeartbeat(ctx context.Context, msg *protocolv1.Heartbeat) error {
	t := time.Now()
	lag := t.Sub(time.UnixMicro(int64(msg.GetT())))
	slog.InfoContext(ctx, "heartbeat", "latency", lag)

	return nil
}

func (r *ControlStream) handleNodeRegistration(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.NodeRegistration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	n := &Node{
		ID:           msg.Nodeid,
		Capabilities: msg.Capabilities,
	}

	if r.onRegistration != nil {
		return r.onRegistration(ctx, n)
	}

	return nil
}

func (r *ControlStream) OnRegistration(f RegistrationCallback) {
	r.onRegistration = f
}
