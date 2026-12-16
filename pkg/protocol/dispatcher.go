package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/quic-go/quic-go"

	transport "functiond/pkg/transport/quic"
)

type SteramHandler interface {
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

var ErrorHandlerAlreadyRegistrered = errors.New("handler already registered")

type Dispatcher struct {
	handlers map[StreamKind]SteramHandler
}

func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		handlers: map[StreamKind]SteramHandler{},
	}
}

func (r *Dispatcher) Register(kind StreamKind, h SteramHandler) error {
	_, ok := r.handlers[kind]
	if ok {
		return ErrorHandlerAlreadyRegistrered
	}

	r.handlers[kind] = h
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

	return handler.Handle(ctx, stream)
}

func (r *Dispatcher) Serve(
	ctx context.Context,
	session *transport.Session,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	for {
		stream, err := session.AcceptStream(ctx)
		if err != nil {
			return err
		}

		go func() {
			if err := r.Dispatch(ctx, stream); err != nil {
				slog.ErrorContext(ctx,
					"stream handler failed",
					"error", err,
				)
			}
		}()
	}
}
