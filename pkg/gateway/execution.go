package gateway

import (
	"context"

	"functiond/pkg/execution"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	"github.com/quic-go/quic-go"
)

type ExecutionExchange struct {
	Request *execution.Request
	Result  *execution.Result
}

func (r *ExecutionExchange) Handle(ctx context.Context, s *quic.Stream) error {
	ch := protocol.NewChannel(ctx, s, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	}, protocol.EnvelopeTraceContext{})
	// this is only adding to queue for sending up until .Run is called
	ch.Send(ctx, &protocolv1.Envelope{})
	return ch.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
		// TODO implement execution exchange handler
		// Create protocol message type
		// Add handling here
		return nil
	})
}

type ExecutionStream struct {
	sender *protocol.Dispatcher
}

func NewExecutionClient(d *protocol.Dispatcher) *ExecutionStream {
	return &ExecutionStream{
		sender: d,
	}
}

func (r *ExecutionStream) Execute(
	ctx context.Context,
	req *execution.Request,
) (*execution.Result, error) {
	ee := &ExecutionExchange{
		Request: req,
	}

	err := r.sender.Open(ctx, protocol.StreamExecution, ee)

	return ee.Result, err
}
