package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	"functiond/pkg/transport/quic"
	"io"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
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
			go func() {
				t := time.NewTicker(10 * time.Second)
				defer t.Stop()

				for {
					select {
					case <-t.C:
						exec.Send(ctx, &protocolv1.Envelope{
							RequestId: rand.Uint64(),
							Payload: &protocolv1.Envelope_Heartbeat{
								Heartbeat: &protocolv1.Heartbeat{
									T: uint64(time.Now().UnixMilli()),
								},
							},
						})
					case <-ctx.Done():
						return
					case <-stream.Context().Done():
						return
					}
				}
			}()

			if err := exec.Run(func(ctx context.Context, sender protocol.Sender[*protocolv1.Envelope], msg *protocolv1.Envelope) error {
				switch msg.GetPayload().(type) {
				case *protocolv1.Envelope_Heartbeat:
					t := time.Now()
					hb := msg.GetHeartbeat()
					lag := t.Sub(time.UnixMicro(int64(hb.GetT())))
					slog.InfoContext(ctx, "heartbeat", "latency", lag)
				}
				return nil
			}); err != nil && !errors.Is(err, io.EOF) {
				slog.Error("failed to run chan", "err", err.Error())
			}
		})
	}

	sessions.Wait()

	return nil
}
