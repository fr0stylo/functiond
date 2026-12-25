package protocol

import (
	"bufio"
	"context"
	"io"
	"time"

	"github.com/quic-go/quic-go"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
)

type Sender[T proto.Message] interface {
	Send(ctx context.Context, msg T) error
}

type ContextPropagation[T proto.Message] interface {
	Inject(context.Context, T)
	Extract(context.Context, T) context.Context
}

type MessageHandler[T proto.Message] func(
	ctx context.Context,
	sender Sender[T],
	msg T,
) error

type Channel[T proto.Message] struct {
	ctx        context.Context
	stream     *quic.Stream
	outgoing   chan T
	cancel     context.CancelFunc
	factory    func() T
	propogator ContextPropagation[T]
}

func NewChannel[T proto.Message](ctx context.Context, stream *quic.Stream, factory func() T, propogator ContextPropagation[T]) *Channel[T] {
	ctx, cancel := context.WithCancel(ctx)
	return &Channel[T]{
		ctx:        ctx,
		stream:     stream,
		outgoing:   make(chan T, 256),
		cancel:     cancel,
		factory:    factory,
		propogator: propogator,
	}
}

func (r *Channel[T]) wloop(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg := <-r.outgoing:
			if err := WriteMessage(r.stream, msg); err != nil {
				return err
			}
		}
	}
}

func (r *Channel[T]) Send(ctx context.Context, msg T) error {
	if r.propogator != nil {
		r.propogator.Inject(ctx, msg)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-r.ctx.Done():
		return r.ctx.Err()
	case r.outgoing <- msg:
		return nil
	}
}

func (r *Channel[T]) rloop(
	ctx context.Context,
	handler MessageHandler[T],
) error {
	reader := bufio.NewReader(r.stream)

	for {
		msg := r.factory()
		if err := ReadMessage(reader, msg); err != nil {
			return err
		}
		msgCtx := ctx
		if r.propogator != nil {
			msgCtx = r.propogator.Extract(ctx, msg)
		}

		if err := handler(msgCtx, r, msg); err != nil {
			return err
		}
	}
}

func (r *Channel[T]) Run(handler MessageHandler[T]) error {
	defer r.cancel()

	g, ctx := errgroup.WithContext(r.ctx)

	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = r.stream.SetDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()

	g.Go(func() error {
		return r.rloop(ctx, handler)
	})

	g.Go(func() error {
		return r.wloop(ctx)
	})

	if err := g.Wait(); err != io.EOF {
		return err
	}
	return nil
}
