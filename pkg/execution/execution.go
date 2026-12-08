package execution

import "context"

type Executor interface {
	Execute(
		ctx context.Context,
		body []byte,
	) (*Result, error)
}

type Result struct {
	Err    error
	Result []byte
}
