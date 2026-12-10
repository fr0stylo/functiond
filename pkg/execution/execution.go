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
		Metadata: md,
		Body:     payload,
	}, err
}

func (r *Request) FormResult(b []byte, err error) (*Result, error) {
	return &Result{Id: r.Id, Err: err, Result: b}, err
}

type Result struct {
	Id     string
	Err    error
	Result []byte
}
