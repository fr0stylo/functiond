package quic

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"

	wire "github.com/quic-go/quic-go"
)

type Server struct{ listener *wire.Listener }

// Listen accepts reverse connections from clients signed by clientCAs.
func Listen(addr string, cert tls.Certificate, clientCAs *x509.CertPool) (*Server, error) {
	if clientCAs == nil {
		return nil, errors.New("quic: client CA pool required")
	}
	cfg := credentials(cert)
	cfg.ClientAuth = tls.RequireAndVerifyClientCert
	cfg.ClientCAs = clientCAs
	listener, err := wire.ListenAddr(addr, cfg, transportConfig())
	if err != nil {
		return nil, err
	}
	return &Server{listener: listener}, nil
}

func (s *Server) Addr() net.Addr { return s.listener.Addr() }

// Accept returns after mutual TLS authentication completes.
func (s *Server) Accept(ctx context.Context) (*Session, error) {
	conn, err := s.listener.Accept(ctx)
	if err != nil {
		return nil, err
	}
	return &Session{conn: conn}, nil
}

// Close stops listening and terminates sessions accepted by this server.
func (s *Server) Close() error { return s.listener.Close() }
