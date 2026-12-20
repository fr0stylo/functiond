package gateway

import (
	"context"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	transport "functiond/pkg/transport/quic"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/quic-go/quic-go"
)

type ControlStream struct {
}

func NewControlStream() *ControlStream {
	return &ControlStream{}
}

func (r *ControlStream) Register(ctx context.Context, con *transport.Session) (*protocol.Channel[*protocolv1.Envelope], error) {
	stream, err := protocol.OpenStream(ctx, con, protocol.StreamControl)
	if err != nil {
		return nil, err
	}

	exec := protocol.NewChannel(ctx, stream, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	})

	go r.loopHeartbeat(ctx, stream, exec)
	return exec, nil
}

func (r *ControlStream) Handle(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch msg.GetPayload().(type) {
	case *protocolv1.Envelope_Heartbeat:
		return r.handleHeartbeat(ctx, msg.GetHeartbeat())
	case *protocolv1.Envelope_NodeRegistration:
		return r.handleNodeRegistration(ctx, msg.GetNodeRegistration())
	}

	return nil
}

func (r *ControlStream) loopHeartbeat(ctx context.Context, stream *quic.Stream, sender protocol.Sender[*protocolv1.Envelope]) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()

	for {
		select {
		case <-t.C:
			sender.Send(ctx, &protocolv1.Envelope{
				RequestId: rand.Uint64(),
				Payload: &protocolv1.Envelope_Heartbeat{
					Heartbeat: &protocolv1.Heartbeat{
						T: uint64(time.Now().UnixMilli()),
					},
				},
			})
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

func (r *ControlStream) handleNodeRegistration(ctx context.Context, msg *protocolv1.NodeRegistration) error {
	return nil
}
