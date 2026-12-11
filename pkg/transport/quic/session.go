// Package quic provides mutually authenticated QUIC sessions. The client
// initiates the connection. Either peer can then open bidirectional streams.
package quic

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"time"

	wire "github.com/quic-go/quic-go"
)

const protocol = "functiond-quic/1"

func transportConfig() *wire.Config {
	return &wire.Config{
		KeepAlivePeriod:       10 * time.Second,
		MaxIdleTimeout:        30 * time.Second,
		MaxIncomingUniStreams: -1,
	}
}

func credentials(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{protocol},
		Certificates: []tls.Certificate{cert},
	}
}

// Session represents one handshake. A reconnect always creates a new Session.
type Session struct{ conn *wire.Conn }

// PeerCertificate returns the verified leaf certificate for this peer.
func (s *Session) PeerCertificate() *x509.Certificate {
	return s.conn.ConnectionState().TLS.PeerCertificates[0]
}

// Context ends when the connection closes. context.Cause reports the reason.
func (s *Session) Context() context.Context { return s.conn.Context() }

// OpenStream waits for stream capacity. Write or close the stream to make it
// visible to the peer. Close finishes the sending half of the stream.
func (s *Session) OpenStream(ctx context.Context) (*wire.Stream, error) {
	return s.conn.OpenStreamSync(ctx)
}

func (s *Session) AcceptStream(ctx context.Context) (*wire.Stream, error) {
	return s.conn.AcceptStream(ctx)
}

// Close terminates the connection and interrupts its streams.
func (s *Session) Close() error { return s.conn.CloseWithError(0, "") }
