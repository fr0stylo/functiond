package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	transport "functiond/pkg/transport/quic"

	"github.com/quic-go/quic-go"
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
var ErrRequiredStreamEnded = errors.New("required stream ended")

type Dispatcher struct {
	session  *transport.Session
	startup  map[StreamKind]StreamHandler
	incoming map[StreamKind]StreamHandler
}

func NewDispatcher(session *transport.Session) *Dispatcher {
	return &Dispatcher{
		session:  session,
		startup:  map[StreamKind]StreamHandler{},
		incoming: map[StreamKind]StreamHandler{},
	}
}

func register(routes map[StreamKind]StreamHandler, kind StreamKind, h StreamHandler) error {
	if kind == 0 || h == nil {
		return errors.New("invalid stream route")
	}
	if _, exists := routes[kind]; exists {
		return fmt.Errorf("%w: %d", ErrorHandlerAlreadyRegistered, kind)
	}
	routes[kind] = h
	return nil
}

func runStream(ctx context.Context, s *quic.Stream, run HandlerFunc) (err error) {
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		s.CancelRead(2)
		s.CancelWrite(2)
		close(interrupted)
	})
	defer func() {
		if !stop() {
			// Cancellation already started. Do not Close after CancelWrite.
			<-interrupted
			err = context.Cause(ctx)
			return
		}
		if err != nil {
			s.CancelRead(1)
			s.CancelWrite(1)
			return
		}
		s.CancelRead(0)
		err = s.Close()
	}()

	if err = ctx.Err(); err != nil {
		return err
	}
	return run(ctx, s)
}

func (d *Dispatcher) Handle(
	kind StreamKind,
	handler StreamHandler,
) error {
	return register(d.incoming, kind, handler)
}

func (d *Dispatcher) Start(kind StreamKind, handler StreamHandler) error {
	return register(d.startup, kind, handler)
}

func (d *Dispatcher) Open(ctx context.Context, kind StreamKind, h StreamHandler) error {
	if kind == 0 || h == nil {
		return errors.New("invalid outbound stream")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := d.session.OpenStream(ctx)
	if err != nil {
		return err
	}

	return runStream(ctx, s, HandlerFunc(func(ctx context.Context, s *quic.Stream) error {
		if _, err := s.Write([]byte{byte(kind)}); err != nil {
			return err
		}
		return h.Handle(ctx, s)
	}))
}

func (d *Dispatcher) Dispatch(ctx context.Context, s *quic.Stream) error {
	return runStream(ctx, s, HandlerFunc(func(ctx context.Context, s *quic.Stream) error {
		if err := s.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		var b [1]byte
		if _, err := io.ReadFull(s, b[:]); err != nil {
			return err
		}
		if err := s.SetReadDeadline(time.Time{}); err != nil {
			return err
		}
		kind := StreamKind(b[0])
		h, ok := d.incoming[kind]
		if !ok {
			return fmt.Errorf("unknown stream kind: %d", kind)
		}
		return h.Handle(ctx, s)
	}))
}

func (d *Dispatcher) Serve(parent context.Context) error {
	ctx, end := context.WithCancelCause(parent)
	defer end(nil)
	var workers sync.WaitGroup

	for kind, h := range d.startup {
		workers.Go(func() {
			err := d.Open(ctx, kind, h)
			if err == nil {
				err = ErrRequiredStreamEnded
			}
			end(fmt.Errorf("startup stream %d: %w", kind, err))
		})
	}

	for {
		s, err := d.session.AcceptStream(ctx)
		if err != nil {
			end(err)
			break
		}
		workers.Go(func() {
			if err := d.Dispatch(ctx, s); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "stream failed", "error", err)
			}
		})
	}

	_ = d.session.Close()
	workers.Wait()
	return context.Cause(ctx)
}
