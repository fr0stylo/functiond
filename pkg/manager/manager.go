package manager

import (
	"context"
	"errors"
	"fmt"
	"functiond/pkg/execution"
	"sync"
)

type WorkersSet interface {
	Executor
	Shutdown(context.Context) error
}

type Executor interface {
	Execute(ctx context.Context, body []byte) (*execution.Result, error)
}

type Entry struct {
	item    WorkersSet
	closing bool
}

type WorkerSetManager struct {
	m         *sync.RWMutex
	lifecycle *sync.Mutex
	entities  map[string]*Entry
	closing   bool
}

func NewManager() *WorkerSetManager {
	return &WorkerSetManager{
		m:         &sync.RWMutex{},
		lifecycle: &sync.Mutex{},
		entities:  map[string]*Entry{},
	}
}

var (
	ErrorDeploymentNameAlreadyExists = errors.New("deployment already exists")
	ErrorDeploymentNotExists         = errors.New("deployment doesn't exist")
	ErrorDeploymentIsClosing         = errors.New("deployment is closing")
)

func (r *WorkerSetManager) Register(ctx context.Context, name string, ws WorkersSet) error {
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.closing {
		return ErrorDeploymentIsClosing
	}

	if r.entities[name] != nil {
		return ErrorDeploymentNameAlreadyExists
	}

	r.entities[name] = &Entry{
		item:    ws,
		closing: false,
	}

	return nil
}

func (r *WorkerSetManager) RetrieveWorker(name string) (Executor, error) {
	r.m.RLock()
	defer r.m.RUnlock()
	if r.closing {
		return nil, ErrorDeploymentIsClosing
	}

	e, ok := r.entities[name]
	if !ok {
		return nil, ErrorDeploymentNotExists
	}

	if e.closing {
		return nil, ErrorDeploymentIsClosing
	}

	return e.item, nil
}

func (r *WorkerSetManager) Deregister(ctx context.Context, name string) error {
	r.lifecycle.Lock()

	r.m.Lock()
	w, ok := r.entities[name]
	if ok && !w.closing {
		w.closing = true
		r.m.Unlock()
		r.lifecycle.Unlock()

		if err := w.item.Shutdown(ctx); err != nil {
			return err
		}

		r.lifecycle.Lock()
		r.m.Lock()
		delete(r.entities, name)
	}
	r.m.Unlock()
	r.lifecycle.Unlock()

	return nil
}

func (r *WorkerSetManager) Close(ctx context.Context) error {
	r.lifecycle.Lock()
	r.m.Lock()

	if r.closing {
		r.m.Unlock()
		r.lifecycle.Unlock()
		return ErrorDeploymentIsClosing
	}

	r.closing = true

	r.m.Unlock()
	r.lifecycle.Unlock()

	var err []error
	for k, _ := range r.entities {
		e := r.Deregister(ctx, k)
		if e != nil {
			err = append(err, fmt.Errorf("failure closing %s: %w", k, e))
		}
	}

	return errors.Join(err...)
}
