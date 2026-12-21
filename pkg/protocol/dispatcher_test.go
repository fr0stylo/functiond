package protocol_test

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"testing"
	"time"

	"functiond/pkg/protocol"
	protocolv1 "functiond/pkg/protocol/gen/functiond/protocol/v1"
	transport "functiond/pkg/transport/quic"

	"github.com/quic-go/quic-go"
	"github.com/stretchr/testify/require"
)

type streamHandlerFunc func(context.Context, *quic.Stream) error

func (f streamHandlerFunc) Handle(ctx context.Context, stream *quic.Stream) error {
	return f(ctx, stream)
}

func TestProtocolDispatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	sender, receiver := newTestSessions(t, ctx)

	dispatcher := protocol.NewDispatcher()
	echo := streamHandlerFunc(func(_ context.Context, stream *quic.Stream) error {
		var request protocolv1.Envelope
		if err := protocol.ReadMessage(bufio.NewReader(stream), &request); err != nil {
			return err
		}
		return protocol.WriteMessage(stream, &protocolv1.Envelope{
			RequestId: request.RequestId,
			Payload:   &protocolv1.Envelope_Ack{Ack: &protocolv1.Ack{}},
		})
	})
	wantErr := errors.New("handler failed")
	fail := streamHandlerFunc(func(context.Context, *quic.Stream) error { return wantErr })
	require.NoError(t, dispatcher.Register(protocol.Incoming, protocol.StreamControl, echo))
	require.NoError(t, dispatcher.Register(protocol.Incoming, protocol.StreamExecution, fail))
	require.ErrorIs(t, dispatcher.Register(protocol.Incoming, protocol.StreamControl, fail), protocol.ErrorHandlerAlreadyRegistered)

	deadline, _ := ctx.Deadline()
	open := func(t *testing.T, kind protocol.StreamKind) *quic.Stream {
		t.Helper()
		stream, err := protocol.OpenStream(ctx, sender, kind)
		require.NoError(t, err)
		require.NoError(t, stream.SetDeadline(deadline))
		t.Cleanup(func() {
			stream.CancelRead(0)
			stream.CancelWrite(0)
		})
		return stream
	}

	t.Run("routes framed message and closes response", func(t *testing.T) {
		out := open(t, protocol.StreamControl)
		require.NoError(t, protocol.WriteMessage(out, &protocolv1.Envelope{
			RequestId: 42,
			Payload:   &protocolv1.Envelope_Heartbeat{Heartbeat: &protocolv1.Heartbeat{}},
		}))
		require.NoError(t, out.Close())
		in, err := receiver.AcceptStream(ctx)
		require.NoError(t, err)
		require.NoError(t, in.SetDeadline(deadline))
		require.NoError(t, dispatcher.Dispatch(ctx, in))

		reader := bufio.NewReader(out)
		var reply protocolv1.Envelope
		require.NoError(t, protocol.ReadMessage(reader, &reply))
		require.EqualValues(t, 42, reply.RequestId)
		require.NotNil(t, reply.GetAck())
		require.ErrorIs(t, protocol.ReadMessage(reader, &protocolv1.Envelope{}), io.EOF)
	})

	t.Run("returns handler error", func(t *testing.T) {
		open(t, protocol.StreamExecution)
		in, err := receiver.AcceptStream(ctx)
		require.NoError(t, err)
		require.ErrorIs(t, dispatcher.Dispatch(ctx, in), wantErr)
	})

	t.Run("rejects unregistered stream kind", func(t *testing.T) {
		out := open(t, protocol.StreamMonitor)
		in, err := receiver.AcceptStream(ctx)
		require.NoError(t, err)
		require.ErrorContains(t, dispatcher.Dispatch(ctx, in), "unknown stream kind: 3")
		_, err = out.Read(make([]byte, 1))
		var streamErr *quic.StreamError
		require.ErrorAs(t, err, &streamErr)
		require.EqualValues(t, 1, streamErr.ErrorCode)
	})

	t.Run("returns EOF for missing header", func(t *testing.T) {
		out, err := sender.OpenStream(ctx)
		require.NoError(t, err)
		require.NoError(t, out.Close())
		in, err := receiver.AcceptStream(ctx)
		require.NoError(t, err)
		require.ErrorIs(t, dispatcher.Dispatch(ctx, in), io.EOF)
	})

	t.Run("serves streams until canceled", func(t *testing.T) {
		serveCtx, stop := context.WithCancel(ctx)
		defer stop()
		done := make(chan error, 1)
		go func() { done <- dispatcher.Serve(serveCtx, receiver) }()

		out := open(t, protocol.StreamControl)
		require.NoError(t, protocol.WriteMessage(out, &protocolv1.Envelope{RequestId: 7}))
		require.NoError(t, out.Close())
		var reply protocolv1.Envelope
		require.NoError(t, protocol.ReadMessage(bufio.NewReader(out), &reply))
		require.EqualValues(t, 7, reply.RequestId)

		stop()
		select {
		case err := <-done:
			require.ErrorIs(t, err, context.Canceled)
		case <-ctx.Done():
			t.Fatal("dispatcher did not stop after cancellation")
		}
	})
}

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

func newTestSessions(t *testing.T, ctx context.Context) (*transport.Session, *transport.Session) {
	t.Helper()
	ca := makeAuthority(t)
	listener, err := transport.Listen("127.0.0.1:0", ca.issue(t, "server.test", x509.ExtKeyUsageServerAuth), ca.pool)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	client := transport.NewClient(listener.Addr().String(), "server.test", ca.issue(t, "worker.test", x509.ExtKeyUsageClientAuth), ca.pool)
	sender, err := client.Dial(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sender.Close() })
	receiver, err := listener.Accept(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = receiver.Close() })
	return sender, receiver
}
