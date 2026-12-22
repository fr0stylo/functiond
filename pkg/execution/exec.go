package execution

import (
	"context"

	"functiond/pkg/telemetry"

	"go.opentelemetry.io/otel/attribute"
)

type ExecUnderlay interface {
	RetrieveWorker(name string) (Executor, error)
}

type Middleware func(Executor) Executor

type Exec struct {
	fname    string
	underlay ExecUnderlay
	next     Executor
}

func NewExec(u ExecUnderlay, fname string, mw ...Middleware) *Exec {
	e := &Exec{
		fname:    fname,
		underlay: u,
	}

	var next Executor = ExecutorFunc(e.execute)

	for i := len(mw) - 1; i >= 0; i-- {
		next = mw[i](next)
	}

	e.next = next

	return e
}

func (r *Exec) Execute(ctx context.Context, body *Request) (*Result, error) {
	return r.next.Execute(ctx, body)
}

func (r *Exec) execute(ctx context.Context, body *Request) (*Result, error) {
	telemetry.UpdateSpan(ctx, attribute.String("function_name", r.fname))

	w, err := r.underlay.RetrieveWorker(r.fname)
	if err != nil {
		return body.FormResult(nil, err), err
	}

	return w.Execute(ctx, body)
}
