package quic_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"math/big"
	"testing"
	"time"

	"functiond/pkg/transport/quic"

	"github.com/stretchr/testify/require"
)

type authority struct {
	cert *x509.Certificate
	key  ed25519.PrivateKey
	pool *x509.CertPool
}

func makeAuthority(t *testing.T) authority {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return authority{cert, key, pool}
}

func (a authority) issue(t *testing.T, name string, usage x509.ExtKeyUsage) tls.Certificate {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(int64(usage) + 2), DNSNames: []string{name}, ExtKeyUsage: []x509.ExtKeyUsage{usage}, NotBefore: a.cert.NotBefore, NotAfter: a.cert.NotAfter}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, pub, a.key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestReverseSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	ca := makeAuthority(t)
	server, err := quic.Listen("127.0.0.1:0", ca.issue(t, "server.test", x509.ExtKeyUsageServerAuth), ca.pool)
	require.NoError(t, err)
	defer server.Close()
	client := quic.NewClient(server.Addr().String(), "server.test", ca.issue(t, "worker.test", x509.ExtKeyUsageClientAuth), ca.pool)
	sessions := make(chan *quic.Session)
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, sessions) }()
	accept := func() (*quic.Session, *quic.Session) {
		t.Helper()
		s, err := server.Accept(ctx)
		require.NoError(t, err)
		require.NoError(t, s.PeerCertificate().VerifyHostname("worker.test"))
		select {
		case peer := <-sessions:
			return s, peer
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return nil, nil
		}
	}
	s, peer := accept()
	// Keep every request open until all streams have reached the client.
	const count = 8
	type exchange struct {
		request, response io.ReadWriteCloser
	}
	var streams []exchange
	for i := range count {
		out, err := s.OpenStream(ctx)
		require.NoError(t, err)
		_, err = out.Write([]byte{byte(i)})
		require.NoError(t, err)
		in, err := peer.AcceptStream(ctx)
		require.NoError(t, err)
		deadline, _ := ctx.Deadline()
		require.NoError(t, in.SetDeadline(deadline))
		require.NoError(t, out.SetDeadline(deadline))
		streams = append(streams, exchange{out, in})
	}
	for i, stream := range streams {
		var b [1]byte
		_, err := io.ReadFull(stream.response, b[:])
		require.NoError(t, err)
		require.Equal(t, byte(i), b[0])
		_, err = fmt.Fprintf(stream.response, "ack%d", i)
		require.NoError(t, err)
		require.NoError(t, stream.response.Close())
		reply, err := io.ReadAll(stream.request)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("ack%d", i), string(reply))
		require.NoError(t, stream.request.Close())
	}
	pending, err := peer.OpenStream(ctx)
	require.NoError(t, err)
	_, err = pending.Write([]byte("pending"))
	require.NoError(t, err)
	_, err = s.AcceptStream(ctx)
	require.NoError(t, err)
	require.NoError(t, s.Close())
	select {
	case <-peer.Context().Done():
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err = pending.Read(make([]byte, 1))
	require.Error(t, err)
	next, _ := accept()
	require.NotSame(t, s, next)
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("client still running")
	}
}

func TestAuthentication(t *testing.T) {
	ca := makeAuthority(t)
	server, err := quic.Listen("127.0.0.1:0", ca.issue(t, "server.test", x509.ExtKeyUsageServerAuth), ca.pool)
	require.NoError(t, err)
	defer server.Close()
	worker := ca.issue(t, "worker.test", x509.ExtKeyUsageClientAuth)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	_, err = quic.NewClient(server.Addr().String(), "wrong.test", worker, ca.pool).Dial(ctx)
	require.Error(t, err)
	// TLS 1.3 may finish the client's handshake before the server rejects it.
	foreign := makeAuthority(t).issue(t, "worker.test", x509.ExtKeyUsageClientAuth)
	session, err := quic.NewClient(server.Addr().String(), "server.test", foreign, ca.pool).Dial(ctx)
	if err == nil {
		select {
		case <-session.Context().Done():
		case <-ctx.Done():
			t.Fatal("untrusted session stayed connected")
		}
	}
	wait, stop := context.WithTimeout(ctx, 150*time.Millisecond)
	defer stop()
	_, err = server.Accept(wait)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
