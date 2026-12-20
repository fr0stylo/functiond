package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"

	transport "functiond/pkg/transport/quic"
	"log/slog"
	"sync"
)

type Handler interface {
	Register(ctx context.Context, con *transport.Session) (*protocol.Channel[*protocolv1.Envelope], error)
	Handle(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error
}

func Start(ctx context.Context, addr string, cert *tls.Certificate, roots *x509.CertPool, handler ...Handler) error {
	server, err := transport.Listen(addr, *cert, roots)
	if err != nil {
		return err
	}
	defer server.Close()
	var sessions sync.WaitGroup
	defer sessions.Wait()
	for {
		if err := ctx.Err(); err != nil {
			break
		}

		con, err := server.Accept(ctx)
		if err != nil {
			return err
		}

		slog.Info("client connected", "id", con.PeerCertificate().Subject)
		sessions.Go(func() {
			defer con.Close()
			var handlers sync.WaitGroup
			defer handlers.Wait()
			for _, h := range handler {
				con, err := h.Register(ctx, con)
				if err != nil {
					slog.Error("stream ended with error", "error", err.Error())
				}
				handlers.Go(func() {
					if err := con.Run(h.Handle); err != nil {
						slog.Error("fatal error while handling session", "error", err)
					}
				})
			}
		})
	}

	return nil
}
