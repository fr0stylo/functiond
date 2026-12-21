package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/quic-go/quic-go"
	"golang.org/x/sync/errgroup"

	transport "functiond/pkg/transport/quic"
)

type StreamHandler interface {
	Handle(ctx context.Context, stream *quic.Stream) error
}

type HandlerFunc func(
	context.Context,
	*quic.Stream,
) error

func (f HandlerFunc) Handle(
	ctx context.Context,
	stream *quic.Stream,
) error {
	return f(ctx, stream)
}

var ErrorHandlerAlreadyRegistered = errors.New("handler already registered")

type Route struct {
	direction StreamDirection
	handler   StreamHandler
}

type Dispatcher struct {
	handlers map[StreamKind]*Route
}

func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		handlers: map[StreamKind]*Route{},
	}
}

func (r *Dispatcher) Register(direction StreamDirection, kind StreamKind, h StreamHandler) error {
	_, ok := r.handlers[kind]
	if ok {
		return ErrorHandlerAlreadyRegistered
	}

	r.handlers[kind] = &Route{
		direction: direction,
		handler:   h,
	}

	return nil
}

func (r *Dispatcher) Dispatch(ctx context.Context, stream *quic.Stream) error {
	defer stream.Close()
	defer stream.CancelRead(0)

	stop := context.AfterFunc(ctx, func() {
		stream.CancelRead(0)
		stream.CancelWrite(0)
	})
	defer stop()

	var header [1]byte

	stream.SetReadDeadline(time.Now().Add(5 * time.Second))

	if _, err := io.ReadFull(stream, header[:]); err != nil {
		return err
	}

	stream.SetReadDeadline(time.Time{})

	kind := StreamKind(header[0])

	handler, ok := r.handlers[kind]
	if !ok {
		stream.CancelWrite(1)
		return fmt.Errorf("unknown stream kind: %d", kind)
	}

	return handler.handler.Handle(ctx, stream)
}

func (r *Dispatcher) Open(ctx context.Context, sess *transport.Session, kind StreamKind) error {
	stream, err := OpenStream(ctx, sess, kind)
	if err != nil {
		return err
	}
	defer stream.Close()
	stop := context.AfterFunc(ctx, func() {
		stream.CancelRead(0)
		stream.CancelWrite(0)
	})
	defer stop()

	return r.handlers[kind].handler.Handle(ctx, stream)
}

func (r *Dispatcher) accept(ctx context.Context, session *transport.Session) error {
	g, ctx := errgroup.WithContext(ctx)
	for {
		if err := ctx.Err(); err != nil {
			break
		}
		stream, err := session.AcceptStream(ctx)
		if err != nil {
			return err
		}

		g.Go(func() error {
			return r.Dispatch(ctx, stream)
		})
	}

	return g.Wait()
}

func (r *Dispatcher) Serve(
	ctx context.Context,
	session *transport.Session,
) error {
	g, ctx := errgroup.WithContext(ctx)

	for k, route := range r.handlers {
		if route.direction == Outgoing {
			g.Go(func() error {
				return r.Open(ctx, session, k)
			})
		}
	}

	g.Go(func() error {
		return r.accept(ctx, session)
	})

	return g.Wait()
}
