package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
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
			return errors.Join(err, sessions.Wait())
		}

		slog.Info("client connected", "id", con.PeerCertificate().Subject)
		sessions.Go(func() error {
			defer con.Close()
			d := protocol.NewDispatcher(con)

			exec := NewExecutionClient(d)
			control := NewControlStream()
			if err := d.Handle(protocol.StreamControl, control); err != nil {
				return err
			}

			control.OnRegistration(func(ctx context.Context, node *Node) error {
				if err := ctx.Err(); err != nil {
					return err
				}

				node.Control = control
				node.Execution = exec

				return registrar.Register(ctx, node)
			})

			return d.Serve(ctx)
		})
	}

	return sessions.Wait()
}
