package runtime

import (
	"context"

	"functiond/pkg/execution"
)

type Worker interface {
	execution.Executor
	Name() string
	Stop(ctx context.Context) error
}

type Factory interface {
	Create(
		ctx context.Context,
		name string,
	) (Worker, error)
}
