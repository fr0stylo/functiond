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

	go func() {
		var wg sync.WaitGroup
		defer wg.Wait()

		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case sess := <-sessions:
				wg.Go(func() {
					d := protocol.NewDispatcher(sess)
					d.Start(protocol.StreamControl, &ControlHandler{})
					d.Serve(ctx)
				})
			}
		}
	}()

	return con.Run(ctx, sessions)
}
