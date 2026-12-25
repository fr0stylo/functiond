package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"sync"

	"functiond/pkg/protocol"
	transport "functiond/pkg/transport/quic"
)

func Start(ctx context.Context, addr string, cert *tls.Certificate, roots *x509.CertPool, registrar *NodeRegistrar) error {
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
			d := protocol.NewDispatcher(con)

			exec := NewExecutionClient(d)
			control := NewControlStream()
			if err := d.Handle(protocol.StreamControl, control); err != nil {
				slog.ErrorContext(ctx, "handler error", "err", err)
				return
			}

			control.OnRegistration(func(ctx context.Context, node *Node) error {
				if err := ctx.Err(); err != nil {
					return err
				}

				node.Control = control
				node.Execution = exec

				return registrar.Register(ctx, node)
			})

			if err := d.Serve(ctx); err != nil {
				slog.ErrorContext(ctx, "error while serving stream", "err", err)
			}
			return
		})
	}

	return nil
}
