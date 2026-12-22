package protocol

import (
	"context"

	transport "functiond/pkg/transport/quic"

	"github.com/quic-go/quic-go"
)

type StreamKind uint8

type StreamDirection uint8

const (
	StreamControl   StreamKind = 0x01
	StreamExecution StreamKind = 0x02
	StreamMonitor   StreamKind = 0x03
	StreamArtifact  StreamKind = 0x04
)

const (
	Incoming StreamDirection = 0x11
	Outgoing StreamDirection = 0x12
)

func OpenStream(
	ctx context.Context,
	session *transport.Session,
	kind StreamKind,
) (*quic.Stream, error) {
	stream, err := session.OpenStream(ctx)
	if err != nil {
		return nil, err
	}

	if _, err := stream.Write([]byte{byte(kind)}); err != nil {
		stream.CancelRead(1)
		stream.CancelWrite(1)
		return nil, err
	}

	return stream, nil
}
