package protocol_test

import (
	"bufio"
	"bytes"
	"io"
	"testing"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"github.com/stretchr/testify/require"
)

func TestControlReadsAndWritesEnvelopes(t *testing.T) {
	var wire bytes.Buffer
	control := protocol.NewControl(&wire, bufio.NewReader(&wire))
	for _, id := range []uint64{1, 128} {
		require.NoError(t, control.Write(&protocolv1.Envelope{RequestId: id}))
	}
	for _, id := range []uint64{1, 128} {
		msg, err := control.Read()
		require.NoError(t, err)
		require.Equal(t, id, msg.RequestId)
	}
	_, err := control.Read()
	require.ErrorIs(t, err, io.EOF)
}
