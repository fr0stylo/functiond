package protocol_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestMessageFrames(t *testing.T) {
	messages := []*protocolv1.Envelope{
		{RequestId: 1, Payload: &protocolv1.Envelope_Heartbeat{Heartbeat: &protocolv1.Heartbeat{}}},
		{RequestId: 128, Payload: &protocolv1.Envelope_Ack{Ack: &protocolv1.Ack{}}},
		{RequestId: 3, Payload: &protocolv1.Envelope_Error{Error: &protocolv1.Error{}}},
		{},
	}
	var wire bytes.Buffer
	for _, message := range messages {
		require.NoError(t, protocol.WriteMessage(&wire, message))
	}
	reader := bufio.NewReader(&wire)
	for _, want := range messages {
		var got protocolv1.Envelope
		require.NoError(t, protocol.ReadMessage(reader, &got))
		require.True(t, proto.Equal(want, &got), "got %v, want %v", &got, want)
	}
	require.ErrorIs(t, protocol.ReadMessage(reader, &protocolv1.Envelope{}), io.EOF)
}

func TestReadMessageInvalidFrame(t *testing.T) {
	t.Run("truncated payload", func(t *testing.T) {
		reader := bufio.NewReader(bytes.NewReader([]byte{2, 0x08}))
		require.ErrorIs(t, protocol.ReadMessage(reader, &protocolv1.Envelope{}), io.ErrUnexpectedEOF)
	})
	t.Run("over size limit", func(t *testing.T) {
		// The size prefix declares one byte over the limit, with no payload.
		reader := bufio.NewReader(bytes.NewReader([]byte{0x81, 0x80, 0x40}))
		require.ErrorContains(t, protocol.ReadMessage(reader, &protocolv1.Envelope{}), "size")
	})
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteMessageReturnsWriterError(t *testing.T) {
	want := errors.New("write failed")
	require.ErrorIs(t, protocol.WriteMessage(failingWriter{err: want}, &protocolv1.Envelope{}), want)
}
