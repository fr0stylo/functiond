package execution

import "context"

type ExecUnderlay interface {
	RetrieveWorker(name string) (Executor, error)
}

type Middleware func(Executor) Executor

type Exec struct {
	fname    string
	underlay ExecUnderlay
	mw       []Middleware
}

func NewExec(u ExecUnderlay, fname string, mw ...Middleware) *Exec {
	return &Exec{
		fname:    fname,
		underlay: u,
		mw:       mw,
	}
}

func (r *Exec) Execute(ctx context.Context, body *Request) (*Result, error) {
	w, err := r.underlay.RetrieveWorker(r.fname)
	if err != nil {
		return body.FormResult(nil, err), err
	}

	for _, mw := range r.mw {
		w = mw(w)
	}

	return w.Execute(ctx, body)
}
