package gateway

import (
	"context"

	"functiond/pkg/execution"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	transport "functiond/pkg/transport/quic"
)

var _ execution.Executor = (*Node)(nil)

type Node struct {
	ID           string   `json:"id"`
	Capabilities []string `json:"capabilities"`

	session *transport.Session
	control protocol.Sender[*protocolv1.Envelope]
}

func (n *Node) Send(
	ctx context.Context,
	msg *protocolv1.Envelope,
) error {
	return n.control.Send(ctx, msg)
}

func (n *Node) Execute(
	ctx context.Context,
	req *execution.Request,
) (*execution.Result, error) {
	stream, err := protocol.OpenStream(
		ctx, n.session, protocol.StreamExecution,
	)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	defer stream.CancelRead(0)

	// Define request protocol
	// Encode request.
	// Read response.
	// Propagate cancellation.
	return nil, nil
}
