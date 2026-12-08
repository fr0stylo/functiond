package orchestration

import (
	"context"
	"errors"
	"functiond/pkg/orchestration/pool"
	"log"
	"sync"
	"time"
)

type Worker interface {
	Name() string
	Execute(ctx context.Context, payload []byte) (*ExecResult, error)
	Stop(ctx context.Context) error
}

type WorkerFactory pool.PoolFactory[Worker]

type ExecResult struct {
	Err    error
	Result []byte
}

type WorkerSet struct {
	name string
	ctx  context.Context
	opts *WorkerSetOptions
	mu   sync.RWMutex
	pool *pool.Pool[Worker]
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

func (r *WorkerSet) Execute(ctx context.Context, payload []byte) (*ExecResult, error) {
	r.mu.RLock()
	p := r.pool
	r.mu.RUnlock()
	l, err := p.Aquire(ctx)
	if err != nil {
		return nil, err
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, r.opts.execTimeout)
	defer cancel()

	t := time.Now()
	b, err := l.Value()
	if err != nil {
		return &ExecResult{Err: err}, err
	}
	key, _ := l.Key()
	resp, err := b.Execute(timeoutCtx, payload)
	defer l.Release()
	if err != nil {
		log.Printf("[%s] timeout period elapsed %s", key, time.Since(t))

		return &ExecResult{Err: err}, err
	}

	log.Printf("[%s][%s] %s", key, time.Since(t), resp)

	return resp, nil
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
