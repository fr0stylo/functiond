package workerset

import (
	"context"
	"errors"
	"functiond/pkg/execution"
	"functiond/pkg/pool"
	"functiond/pkg/runtime"
	"functiond/pkg/telemetry"

	"sync"

	"go.opentelemetry.io/otel/attribute"
)

type Opts[T any] func(opts *T)

type WorkerFactory pool.PoolFactory[runtime.Worker]

type WorkerSet struct {
	name string
	ctx  context.Context
	opts *WorkerSetOptions
	mu   sync.RWMutex
	pool *pool.Pool[runtime.Worker]
}

func (r *WorkerSet) Name() string {
	return r.name
}

func (r *WorkerSet) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	if r.pool.IsOpen() {
		return nil
	}

	if err := r.pool.Drain(ctx); err != nil && !errors.Is(err, pool.ErrPoolClosed) {
		return err
	}

	r.pool = pool.NewPool(
		r.opts.concurrency,
		r.opts.workerFactory,
		r.opts.downscaleTimeout,
	)

	return nil
}

func (r *WorkerSet) Execute(ctx context.Context, payload *execution.Request) (*execution.Result, error) {
	r.mu.RLock()
	ctx, span := telemetry.CreateChildSpan(ctx,
		"worker_set.execute",
		attribute.String("function_id", r.name),
		attribute.Int("function_pool_size", r.pool.Size()),
		attribute.Int("function_pool_idle", r.pool.IdleSize()))
	defer span.End()

	p := r.pool
	r.mu.RUnlock()
	l, err := p.Aquire(ctx)
	if err != nil {
		return nil, err
	}
	defer l.Release()

	timeoutCtx, cancel := context.WithTimeout(ctx, r.opts.execTimeout)
	defer cancel()

	b, err := l.Value()
	if err != nil {
		return payload.FormResult(nil, err), err
	}

	return b.Execute(timeoutCtx, payload)
}

func (r *WorkerSet) Shutdown(ctx context.Context) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.pool.Drain(ctx)
}

func NewWorkerSet(ctx context.Context, opts ...Opts[WorkerSetOptions]) (*WorkerSet, error) {
	options := &WorkerSetOptions{}
	DefaultOptions(options)

	for _, o := range opts {
		o(options)
	}

	return &WorkerSet{
		ctx:  ctx,
		opts: options,
		pool: pool.NewPool(
			options.concurrency,
			options.workerFactory,
			options.downscaleTimeout,
		),
	}, nil
}
