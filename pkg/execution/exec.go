package execution

import "context"

type ExecUnderlay interface {
	RetrieveWorker(name string) (Executor, error)
}

type Exec struct {
	fname    string
	underlay ExecUnderlay
}

func NewExec(u ExecUnderlay, fname string) *Exec {
	return &Exec{
		fname:    fname,
		underlay: u,
	}
}

func (r *Exec) Execute(ctx context.Context, body *Request) (*Result, error) {
	w, err := r.underlay.RetrieveWorker(r.fname)
	if err != nil {
		return body.FormResult(nil, err)
	}

	return w.Execute(ctx, body)
}
