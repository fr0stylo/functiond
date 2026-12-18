package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	"functiond/pkg/transport/quic"
	"log/slog"
	"sync"
)

func Start(ctx context.Context, addr string, cert *tls.Certificate, roots *x509.CertPool) error {
	server, err := quic.Listen(addr, *cert, roots)
	if err != nil {
		return err
	}
	var sessions sync.WaitGroup

	for {
		if err := ctx.Err(); err != nil {
			break
		}

		con, err := server.Accept(ctx)
		if err != nil {
			return err
		}

		sessions.Go(func() {
			stream, err := protocol.OpenStream(ctx, con, protocol.StreamExecution)
			if err != nil {
				slog.Error("failed to open stream", "err", err.Error())
			}

			exec := protocol.NewChannel(ctx, stream, func() *protocolv1.Envelope {
				return &protocolv1.Envelope{}
			})

			if err := exec.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
				return nil
			}); err != nil {
				slog.Error("failed to run chan", "err", err.Error())
			}
		})
	}

	sessions.Wait()

	return nil
}
