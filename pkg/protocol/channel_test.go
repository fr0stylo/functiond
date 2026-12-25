package protocol_test

import (
	"bufio"
	"context"
	"io"
	"testing"
	"time"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"github.com/stretchr/testify/require"
)

func TestChannelExchangesMessagesAndStopsAtEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	sender, receiver := newTestSessions(t, ctx)

	out, err := sender.OpenStream(ctx)
	require.NoError(t, err)
	deadline, _ := ctx.Deadline()
	require.NoError(t, out.SetDeadline(deadline))
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	const tracestate = "vendor=value"
	require.NoError(t, protocol.WriteMessage(out, &protocolv1.Envelope{
		RequestId:   1,
		Traceparent: traceparent,
		Tracestate:  tracestate,
	}))
	in, err := receiver.AcceptStream(ctx)
	require.NoError(t, err)
	require.NoError(t, in.SetDeadline(deadline))

	channel := protocol.NewChannel(ctx, in, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	}, protocol.EnvelopeTraceContext{})
	var received []*protocolv1.Envelope
	done := make(chan error, 1)
	go func() {
		done <- channel.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
			received = append(received, msg)
			return sender.Send(ctx, &protocolv1.Envelope{RequestId: msg.RequestId + 10})
		})
	}()

	reader := bufio.NewReader(out)
	var reply protocolv1.Envelope
	require.NoError(t, protocol.ReadMessage(reader, &reply))
	require.Equal(t, uint64(11), reply.RequestId)
	require.Equal(t, traceparent, reply.GetTraceparent())
	require.Equal(t, tracestate, reply.GetTracestate())
	require.NoError(t, protocol.WriteMessage(out, &protocolv1.Envelope{RequestId: 2}))
	require.NoError(t, protocol.ReadMessage(reader, &reply))
	require.Equal(t, uint64(12), reply.RequestId)
	require.Empty(t, reply.GetTraceparent())
	require.Empty(t, reply.GetTracestate())
	require.NoError(t, out.Close())

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("channel did not stop after peer closed the stream")
	}
	require.Len(t, received, 2)
	require.NotSame(t, received[0], received[1])
	require.Equal(t, uint64(1), received[0].RequestId)
	require.Equal(t, uint64(2), received[1].RequestId)
}

func TestChannelReturnsTruncatedFrameError(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	sender, receiver := newTestSessions(t, ctx)
	out, err := sender.OpenStream(ctx)
	require.NoError(t, err)
	_, err = out.Write([]byte{2, 0x08})
	require.NoError(t, err)
	require.NoError(t, out.Close())
	in, err := receiver.AcceptStream(ctx)
	require.NoError(t, err)

	channel := protocol.NewChannel(ctx, in, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	}, nil)
	err = channel.Run(func(context.Context, protocol.Sender[*protocolv1.Envelope], *protocolv1.Envelope) error {
		t.Error("handler received an incomplete message")
		return nil
	})
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}
