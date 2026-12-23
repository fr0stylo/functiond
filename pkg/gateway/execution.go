package gateway

import (
	"bufio"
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
	protocol.WriteMessage(s, &protocolv1.Envelope{})

	var res protocolv1.Envelope
	protocol.ReadMessage(bufio.NewReader(s), &res)
	return nil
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
