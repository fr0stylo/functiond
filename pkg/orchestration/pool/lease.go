package pool

import (
	"context"
	"errors"
)

var (
	ErrorLeaseExpired error = errors.New("lease was expired, was released or destroyed")
)

type Lease[V Stopable] struct {
	pool     *Pool[V]
	key      string
	resource *Element[V]
}

func (r *Lease[V]) Release() error {
	r.pool.m.Lock()
	defer r.pool.m.Unlock()

	if r.resource == nil {
		return ErrorLeaseExpired
	}

	r.resource.refCount -= 1
	r.resource.Touch()
	r.pool.idleQueue.PushBack(r.resource)
	r.pool.notify.Notify()
	r.resource = nil

	return nil
}

func (r *Lease[V]) Destroy(ctx context.Context) error {
	r.pool.m.Lock()
	if r.resource == nil {
		defer r.pool.m.Unlock()
		return ErrorLeaseExpired
	}
	resource := r.resource
	r.resource = nil
	el := resource.val
	r.pool.m.Unlock()

	if err := el.Stop(ctx); err != nil {
		r.pool.m.Lock()
		resource.stopErr = err
		r.pool.notify.Notify()
		r.pool.m.Unlock()

		return err
	}

	r.pool.m.Lock()
	delete(r.pool.container, resource.name)
	r.pool.notify.Notify()
	r.pool.m.Unlock()

	return nil
}

func (r *Lease[V]) Value() (V, error) {
	r.pool.m.Lock()
	defer r.pool.m.Unlock()

	if r.resource == nil {
		var v V
		return v, ErrorLeaseExpired
	}
	return r.resource.val, nil
}

func (r *Lease[V]) Key() (string, error) {
	r.pool.m.Lock()
	defer r.pool.m.Unlock()

	if r.resource == nil {
		return "", ErrorLeaseExpired
	}

	return r.resource.name, nil
}
