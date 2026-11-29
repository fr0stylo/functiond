package pool

import (
	"container/list"
	"context"
	"errors"
	"functiond/pkg/utils"
	"sync"
	"time"
)

type Stopable interface {
	Stop(ctx context.Context) error
}

type PoolFactory[V Stopable] interface {
	Create(ctx context.Context, name string) (V, error)
}

type PoolState int

const (
	_ PoolState = iota
	PoolOpen
	PoolDraining
	PoolClosed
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
	r.m.Lock()
	defer r.m.Unlock()
	t := time.Now().UnixMilli()
	leases := []*Lease[V]{}

	for e := r.idleQueue.Front(); e != nil && t-e.Value.(*Element[V]).touched > r.downscaleTimeout.Milliseconds(); e = r.idleQueue.Front() {
		el := e.Value.(*Element[V])
		leases = append(leases, r.formLease(el))
		r.idleQueue.Remove(e)
	}

	for _, l := range leases {
		go l.Destroy(context.Background())
	}

	r.gc.Reset(r.cleanerInterval)
}

// Aquire returns an idle resource or creates one when there is room and a factory.
// Otherwise it waits for a resource to be released or added, or for room to create one.
func (r *Pool[V]) Aquire(ctx context.Context) (*Lease[V], error) {
	if !r.IsOpen() {
		return nil, errors.New("pool already closed")
	}
	return r.aquire(ctx)
}

func (r *Pool[V]) aquire(ctx context.Context) (*Lease[V], error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		r.m.Lock()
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
	if !r.IsOpen() {
		return errors.New("pool already closed")
	}
	r.m.Lock()
	defer r.m.Unlock()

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

func (r *Pool[V]) IsOpen() bool {
	r.m.Lock()
	defer r.m.Unlock()

	return r.state == PoolOpen
}

func (r *Pool[V]) Drain(ctx context.Context) error {
	if !r.IsOpen() {
		return errors.New("closing already closing pool")
	}
	r.updateState(PoolDraining)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		r.m.Lock()
		r.gc.Stop()
		r.m.Unlock()
		if r.Size() == 0 {
			break
		}

		l, err := r.aquire(ctx)
		if err != nil {
			return err
		}

		if err := l.Destroy(ctx); err != nil {
			return err
		}

		select {
		case <-ctx.Done():
		default:
		}
	}

	r.updateState(PoolClosed)
	return nil
}

func (r *Pool[V]) Close(ctx context.Context) error {
	if !r.IsOpen() {
		return errors.New("closing already closing pool")
	}
	r.gc.Stop()
	r.updateState(PoolDraining)
	for _, v := range r.container {
		v.val.Stop(ctx)
	}

	r.updateState(PoolClosed)
	return nil
}
