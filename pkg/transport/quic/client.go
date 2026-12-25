package quic

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"math/rand/v2"
	"time"

	wire "github.com/quic-go/quic-go"
)

// Client dials a fixed server using its own certificate for authentication.
type Client struct {
	addr      string
	tlsConfig *tls.Config
}

// NewClient verifies the server against roots (system roots when nil).
// An empty serverName uses the host in addr.
func NewClient(addr, serverName string, cert tls.Certificate, roots *x509.CertPool) *Client {
	cfg := credentials(cert)
	cfg.ServerName = serverName
	cfg.RootCAs = roots
	return &Client{addr: addr, tlsConfig: cfg}
}

// Dial makes one connection attempt and returns any handshake or network error.
func (c *Client) Dial(ctx context.Context) (*Session, error) {
	conn, err := wire.DialAddr(ctx, c.addr, c.tlsConfig, transportConfig())
	if err != nil {
		return nil, err
	}
	return &Session{conn: conn}, nil
}

// Run maintains one outbound connection until ctx ends. It sends each new
// session to sessions, which belongs to the caller. Streams from a previous
// session end on disconnect and are never replayed.
func (c *Client) Run(ctx context.Context, sessions chan<- *Session) error {
	const initialDelay = 200 * time.Millisecond
	delay := initialDelay
	for ctx.Err() == nil {
		s, err := c.Dial(ctx)
		if err == nil {
			select {
			case sessions <- s:
				select {
				case <-ctx.Done():
				case <-s.Context().Done():
				}
			case <-s.Context().Done():
			case <-ctx.Done():
			}
			_ = s.Close()
			delay = initialDelay
		} else if ctx.Err() == nil {
			slog.WarnContext(ctx, "QUIC connection attempt failed", "addr", c.addr, "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay/2 + rand.N(delay/2)):
		}
		delay = min(2*delay, 5*time.Second)
	}
	return ctx.Err()
}
