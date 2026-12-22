package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"functiond/pkg/protocol"

	transport "functiond/pkg/transport/quic"
	"log/slog"

	"golang.org/x/sync/errgroup"
)

func Start(ctx context.Context, addr string, cert *tls.Certificate, roots *x509.CertPool, handler ...protocol.StreamHandler) error {
	server, err := transport.Listen(addr, *cert, roots)
	if err != nil {
		return err
	}
	defer server.Close()
	var sessions errgroup.Group

	for {
		if err := ctx.Err(); err != nil {
			break
		}

		con, err := server.Accept(ctx)
		if err != nil {
			return err
		}

		slog.Info("client connected", "id", con.PeerCertificate().Subject)
		sessions.Go(func() error {
			defer con.Close()
			d := protocol.NewDispatcher()
			for _, h := range handler {
				d.Register(protocol.Incoming, protocol.StreamControl, h)
			}

			return d.Serve(ctx, con)
		})
	}

	return sessions.Wait()
}
