package execution

import (
	"context"

	"github.com/google/uuid"
)

type Executor interface {
	Execute(
		ctx context.Context,
		body *Request,
	) (*Result, error)
}

type Request struct {
	Id       string
	Attempt  uint32
	Metadata map[string]string
	Body     []byte
}

type RequestMetadataFunc = func(m map[string]string)

func FormRequest(payload []byte, rmf ...RequestMetadataFunc) (*Request, error) {
	uid, err := uuid.NewV7()
	md := map[string]string{}
	for _, f := range rmf {
		f(md)
	}
	return &Request{
		Id:       uid.String(),
		Attempt:  0,
		Metadata: md,
		Body:     payload,
	}, err
}

func (r *Request) FormResult(b []byte, err error) *Result {
	return &Result{Id: r.Id, Err: err, Result: b}
}

type Result struct {
	Id     string
	Err    error
	Result []byte
}

type ExecutorFunc func(
	ctx context.Context,
	req *Request,
) (*Result, error)

func (f ExecutorFunc) Execute(
	ctx context.Context,
	req *Request,
) (*Result, error) {
	return f(ctx, req)
}
