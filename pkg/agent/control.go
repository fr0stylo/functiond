package agent

import (
	"context"
	"errors"
	"log/slog"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"functiond/pkg/telemetry"

	"github.com/quic-go/quic-go"
)

type ControlHandler struct {
}

func (r *ControlHandler) Handle(ctx context.Context, stream *quic.Stream) error {
	c := protocol.NewChannel(ctx, stream, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	}, protocol.EnvelopeTraceContext{})

	return c.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
		switch t := msg.GetPayload().(type) {
		case *protocolv1.Envelope_Heartbeat:
			ctx, span := telemetry.CreateChildSpan(ctx, "agent.heartbeat")
			defer span.End()
			slog.InfoContext(ctx, "heartbeat received")
			err := sender.Send(ctx, &protocolv1.Envelope{
				ReplyTo: msg.RequestId,
				Payload: &protocolv1.Envelope_Heartbeat{
					Heartbeat: t.Heartbeat,
				},
			})
			telemetry.SetError(span, err)
			return err

		default:
			return errors.New("payload not supported")
		}
	})
}
