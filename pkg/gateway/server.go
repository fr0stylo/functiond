package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log/slog"

	"functiond/pkg/protocol"
	transport "functiond/pkg/transport/quic"

	"golang.org/x/sync/errgroup"
)

func Start(ctx context.Context, addr string, cert *tls.Certificate, roots *x509.CertPool, registrar *NodeRegistrar) error {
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

			control := NewControlStream(registrar, con)
			d.Register(protocol.Incoming, protocol.StreamControl, control)

			return d.Serve(ctx, con)
		})
	}

	return sessions.Wait()
}
