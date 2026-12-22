package gateway

import (
	"context"
	"log/slog"
	"sync"
)

type Node struct {
	ID           string   `json:"id"`
	Capabilities []string `json:"capabilities"`
}

type NodeRegistrar struct {
	m     sync.Mutex
	nodes map[string]*Node
}

func (r *NodeRegistrar) RegisterNode(ctx context.Context, node *Node) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	defer slog.Info("node registration", "node_id", node.ID)
	r.m.Lock()
	defer r.m.Unlock()
	r.nodes[node.ID] = node

	return nil
}
