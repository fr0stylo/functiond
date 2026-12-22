package gateway

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	transport "functiond/pkg/transport/quic"
)

type Node struct {
	ID           string   `json:"id"`
	Capabilities []string `json:"capabilities"`

	session *transport.Session
	control protocol.Sender[*protocolv1.Envelope]
}

type NodeRegistrar struct {
	m     *sync.Mutex
	nodes map[string]*Node
}

func NewNodeRegistrar() *NodeRegistrar {
	return &NodeRegistrar{
		m:     &sync.Mutex{},
		nodes: map[string]*Node{},
	}
}

func (r *NodeRegistrar) Register(ctx context.Context, node *Node) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	defer slog.Info("node registration", "node_id", node.ID)
	r.m.Lock()
	defer r.m.Unlock()
	r.nodes[node.ID] = node

	return nil
}

func (r *NodeRegistrar) Deregister(ctx context.Context, nodeID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	r.m.Lock()
	defer r.m.Unlock()
	if _, ok := r.nodes[nodeID]; !ok {
		return errors.New("not found")
	}

	delete(r.nodes, nodeID)

	return nil
}
