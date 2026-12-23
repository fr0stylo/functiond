package gateway

import (
	"context"

	"functiond/pkg/execution"
)

var _ execution.Executor = (*Node)(nil)

type Node struct {
	ID           string   `json:"id"`
	Capabilities []string `json:"capabilities"`

	Control   *ControlStream
	Execution *ExecutionStream
}

func (n *Node) Execute(
	ctx context.Context,
	req *execution.Request,
) (*execution.Result, error) {
	return n.Execution.Execute(ctx, req)
}
