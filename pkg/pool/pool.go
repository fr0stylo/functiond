package pool

import (
	"container/list"
	"context"
	"errors"
	"sync"
	"time"

	"functiond/pkg/telemetry"
	"functiond/pkg/utils"
)

type Stopable interface {
	Stop(ctx context.Context) error
}

type PoolFactory[V Stopable] interface {
	Create(ctx context.Context, name string) (V, error)
}

type PoolState uint8

const (
	_ PoolState = iota
	PoolOpen
	PoolDraining
	PoolPartiallyDrained
	PoolClosed
)

var (
	ErrPoolDraining       = errors.New("pool is draining")
	ErrPoolParialyDrained = errors.New("pool drained with errors")
	ErrPoolClosed         = errors.New("pool closed")
	ErrPoolUnknown        = errors.New("pool reached unknown state")
)

type Pool[V Stopable] struct {
	m                *sync.Mutex
	notify           *utils.Notifier
	state            PoolState
	idleQueue        *list.List
	container        map[string]*Element[V]
	maxSize          int
	creating         int
	factory          PoolFactory[V]
	cleanerInterval  time.Duration
	downscaleTimeout time.Duration
	gc               *time.Timer
}

func NewPool[V Stopable](maxSize int, poolFactory PoolFactory[V], downscaleTimeout time.Duration) *Pool[V] {
	p := &Pool[V]{
		idleQueue:        list.New(),
		container:        map[string]*Element[V]{},
		m:                &sync.Mutex{},
		state:            PoolOpen,
		notify:           utils.NewNotifier(),
		maxSize:          maxSize,
		factory:          poolFactory,
		cleanerInterval:  5 * time.Second,
		downscaleTimeout: 5 * time.Second,
	}

	p.m.Lock()
	p.gc = time.AfterFunc(p.cleanerInterval, p.downscale)
	p.m.Unlock()

	return p
}

func (r *Pool[V]) formLease(el *Element[V]) *Lease[V] {
	r.container[el.name] = el
	el.refCount++

	return &Lease[V]{
		resource: el,
		key:      el.name,
		pool:     r,
	}
}

func (r *Pool[V]) downscale() {
	ctx, span := telemetry.CreateChildSpan(context.Background(), "pool.downscale")
	defer span.End()

	r.m.Lock()
	defer r.m.Unlock()
	if err := r.mustOpen(); err != nil {
		return
	}
	t := time.Now().UnixMilli()
	leases := []*Lease[V]{}

	for e := r.idleQueue.Front(); e != nil && t-e.Value.(*Element[V]).touched > r.downscaleTimeout.Milliseconds(); e = r.idleQueue.Front() {
		el := e.Value.(*Element[V])
		leases = append(leases, r.formLease(el))
		r.idleQueue.Remove(e)
	}

	for _, l := range leases {
		go l.Destroy(ctx)
	}

	r.gc.Reset(r.cleanerInterval)
}

// Aquire returns an idle resource or creates one when there is room and a factory.
// Otherwise it waits for a resource to be released or added, or for room to create one.
func (r *Pool[V]) Aquire(ctx context.Context) (*Lease[V], error) {
	ctx, span := telemetry.CreateChildSpan(ctx, "pool.aquire")
	defer span.End()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		r.m.Lock()
		if err := r.mustOpen(); err != nil {
			r.m.Unlock()

			return nil, err
		}
		if e := r.idleQueue.Front(); e != nil {
			r.idleQueue.Remove(e)
			defer r.m.Unlock()
			return r.formLease(e.Value.(*Element[V])), nil
		}

		if r.factory != nil && len(r.container)+r.creating < r.maxSize {
			r.creating++
			r.m.Unlock()
			e, err := NewElementFromFactory(ctx, r.factory)
			r.m.Lock()
			r.creating--
			defer r.m.Unlock()

			if err != nil {
				r.notify.Notify()
				return nil, err
			}
			if r.state != PoolOpen {
				r.container[e.name] = e
				r.idleQueue.PushBack(e)
				r.notify.Notify()

				return nil, ErrPoolDraining
			}

			return r.formLease(e), nil
		}

		notify := r.notify.Wait()
		r.m.Unlock()

		select {
		case <-ctx.Done():
		case <-notify:
		}
	}
}
func (r *Pool[V]) Add(el V) error {
	r.m.Lock()
	defer r.m.Unlock()
	if err := r.mustOpen(); err != nil {
		return err
	}

	if len(r.container)+r.creating >= r.maxSize {
		return errors.New("max capacity reached")
	}

	e := NewElement(el)
	r.idleQueue.PushBack(e)
	r.container[e.name] = e
	r.notify.Notify()

	return nil
}

func (r *Pool[V]) IdleSize() int {
	r.m.Lock()
	defer r.m.Unlock()

	return r.idleQueue.Len()
}

func (r *Pool[V]) Size() int {
	r.m.Lock()
	defer r.m.Unlock()

	return len(r.container)
}

func (r *Pool[V]) updateState(v PoolState) {
	r.m.Lock()
	defer r.m.Unlock()
	r.state = v
}

func (r *Pool[V]) mustOpen() error {
	switch r.state {
	case PoolClosed:
		return ErrPoolClosed
	case PoolDraining:
		return ErrPoolDraining
	case PoolOpen:
		return nil
	case PoolPartiallyDrained:
		return ErrPoolParialyDrained
	default:
		return ErrPoolUnknown
	}

}

func (r *Pool[V]) IsOpen() bool {
	r.m.Lock()
	defer r.m.Unlock()

	return r.state == PoolOpen
}

func (r *Pool[V]) FailedElements() int {
	c := 0
	for _, v := range r.container {
		if v.stopErr != nil {
			c++
		}
	}

	return c
}

func (r *Pool[V]) Drain(ctx context.Context) error {
	ctx, span := telemetry.CreateChildSpan(ctx, "pool.drain")
	defer span.End()

	r.m.Lock()
	switch r.state {
	case PoolClosed:
		if len(r.container) == r.FailedElements() && r.creating == 0 {
			r.m.Unlock()

			return ErrPoolClosed
		}
	case PoolOpen:
		r.state = PoolDraining
		r.gc.Stop()
		r.notify.Notify()
	}

	r.m.Unlock()

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		r.m.Lock()
		if len(r.container) == r.FailedElements() && r.creating == 0 {
			r.state = PoolClosed
			r.notify.Notify()

			if r.FailedElements() > 0 {
				r.m.Unlock()
				r.updateState(PoolPartiallyDrained)
				return ErrPoolParialyDrained
			}
			r.m.Unlock()

			return nil
		}

		if e := r.idleQueue.Front(); e != nil {
			el := e.Value.(*Element[V])
			r.idleQueue.Remove(e)

			lease := r.formLease(el)
			r.m.Unlock()

			if err := lease.Destroy(ctx); err != nil {
				r.updateState(PoolPartiallyDrained)
			}

			continue
		}

		notify := r.notify.Wait()
		r.m.Unlock()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-notify:
		}
	}
}

func (r *Pool[V]) Close(ctx context.Context) error {
	ctx, span := telemetry.CreateChildSpan(ctx, "pool.close")
	defer span.End()

	return r.Drain(ctx)
}
