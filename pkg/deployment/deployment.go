package deployment

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"functiond/pkg/execution"
	"functiond/pkg/pool"
	"functiond/pkg/telemetry"

	"go.opentelemetry.io/otel/attribute"
)

type WorkersSet interface {
	execution.Executor
	Start(context.Context) error
	Shutdown(context.Context) error
}

var (
	ErrDeploymentNoRevision         = errors.New("deployment have no revision")
	ErrorDeploymentRevisionNotFound = errors.New("deployment revision not found")
	ErrorDeploymentFailed           = errors.New("deployment failed to start")
	ErrorDeploymentDrainFailed      = errors.New("deployment failed to drain")
)

type Deployment struct {
	idx       int
	lifecycle sync.Mutex
	revisions []WorkersSet
	m         sync.RWMutex
}

func NewDeployment() *Deployment {
	return &Deployment{}
}

func (r *Deployment) Start(ctx context.Context) error {
	return nil
}

func (r *Deployment) Register(ws WorkersSet) {
	r.m.Lock()
	defer r.m.Unlock()

	r.revisions = append(r.revisions, ws)
}

func (r *Deployment) Activate(ctx context.Context, v int) error {
	// Serialize lifecycle changes while allowing calls to the new revision during drain.
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()

	r.m.RLock()
	if v < 1 || v > len(r.revisions) {
		r.m.RUnlock()
		return ErrDeploymentNoRevision
	}
	next := r.revisions[v-1]
	r.m.RUnlock()
	if err := next.Start(ctx); err != nil {
		return errors.Join(err, ErrorDeploymentFailed)
	}

	r.m.Lock()
	prev := r.idx
	r.idx = v
	var old WorkersSet
	if prev > 0 && prev != v {
		old = r.revisions[prev-1]
	}
	r.m.Unlock()

	if old != nil {
		if err := old.Shutdown(ctx); err != nil {
			return errors.Join(err, ErrorDeploymentDrainFailed)
		}
	}
	return nil
}

func (r *Deployment) active() (WorkersSet, int, error) {
	r.m.RLock()
	defer r.m.RUnlock()
	if r.idx == 0 {
		return nil, 0, ErrDeploymentNoRevision
	}
	return r.revisions[r.idx-1], r.idx, nil
}

func (r *Deployment) Shutdown(ctx context.Context) error {
	r.lifecycle.Lock()
	r.m.Lock()
	defer r.lifecycle.Unlock()
	defer r.m.Unlock()

	var errs []error
	for i, ws := range r.revisions {
		if err := ws.Shutdown(ctx); err != nil && !errors.Is(err, pool.ErrPoolClosed) {
			errs = append(errs, fmt.Errorf("revision %d failed: %w", i+1, err))
		}
	}

	return errors.Join(errs...)
}

func (r *Deployment) Execute(ctx context.Context, body *execution.Request) (*execution.Result, error) {
	ws, idx, err := r.active()
	ctx, span := telemetry.CreateChildSpan(ctx, "deployment.execute", attribute.Int("function_version", idx))
	defer span.End()

	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	return ws.Execute(ctx, body)
}
