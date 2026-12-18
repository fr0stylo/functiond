package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	transport "functiond/pkg/transport/quic"
	"log/slog"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

func Start(ctx context.Context, addr string,
	name string,
	cert *tls.Certificate,
	roots *x509.CertPool,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	con := transport.NewClient(addr, name, *cert, roots)
	sessions := make(chan *transport.Session)

	d := protocol.NewDispatcher()
	d.Register(protocol.StreamExecution, protocol.HandlerFunc(HandleExecutionStream))

	go func() {
		var wg sync.WaitGroup
		defer wg.Wait()

		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case sess := <-sessions:
				wg.Go(func() {
					d.Serve(ctx, sess)
				})
			}
		}
	}()

	return con.Run(ctx, sessions)
}

func HandleExecutionStream(ctx context.Context, s *quic.Stream) error {
	c := protocol.NewChannel[*protocolv1.Envelope](ctx, s, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	})

	return c.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
		switch msg.Payload.(type) {
		case *protocolv1.Envelope_Heartbeat:
			slog.Info("heartbeat received")
			return sender.Send(ctx, &protocolv1.Envelope{
				ReplyTo: msg.RequestId,
				Payload: &protocolv1.Envelope_Heartbeat{
					Heartbeat: &protocolv1.Heartbeat{
						T: uint64(time.Now().UnixMicro()),
					},
				},
			})

		default:
			return errors.New("payload not supported")
		}
	})
}
