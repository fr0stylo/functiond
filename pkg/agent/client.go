package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"sync"

	"functiond/pkg/protocol"
	transport "functiond/pkg/transport/quic"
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
	d.Register(protocol.Outgoing, protocol.StreamControl, &ControlHandler{})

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
