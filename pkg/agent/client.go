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

	"github.com/quic-go/quic-go"
)

func Start(ctx context.Context, addr string,
	name string,
	cert *tls.Certificate,
	roots *x509.CertPool,
) error {
	con := transport.NewClient(addr, name, *cert, roots)
	sess, err := con.Dial(ctx)
	if err != nil {
		return err
	}
	d := protocol.NewDispatcher()

	d.Register(protocol.StreamExecution, protocol.HandlerFunc(HandleExecutionStream))

	return d.Serve(ctx, sess)
}

func HandleExecutionStream(ctx context.Context, s *quic.Stream) error {
	c := protocol.NewChannel[*protocolv1.Envelope](ctx, s, func() *protocolv1.Envelope {
		return &protocolv1.Envelope{}
	})

	return c.Run(func(ctx context.Context, msg *protocolv1.Envelope) error {
		switch msg.Payload.(type) {
		case *protocolv1.Envelope_Heartbeat:
			slog.Info("heartbeat received")
			return nil
		default:
			return errors.New("payload not supported")
		}
	})
}
