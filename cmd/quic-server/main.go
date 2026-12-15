package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"functiond/cmd/internal/quicdemo"
	"functiond/pkg/transport/quic"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4443", "UDP listen address")
	credentials := quicdemo.CredentialFlags("server")
	flag.Parse()
	cert, roots, err := credentials.Load()
	if err != nil {
		log.Fatal(err)
	}
	server, err := quic.Listen(*addr, cert, roots)
	if err != nil {
		log.Fatal(err)
	}
	defer server.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var sessions sync.WaitGroup
	log.Printf("listening on %s", server.Addr())
	for {
		session, err := server.Accept(ctx)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		sessions.Go(func() {
			defer session.Close()
			name := session.PeerCertificate().Subject.String()
			if err := ping(session); err != nil {
				log.Printf("ping to %s failed: %v", name, err)
				return
			}
			log.Printf("received pong from %s", name)
			select {
			case <-ctx.Done():
			case <-session.Context().Done():
			}
		})
	}
	sessions.Wait()
}

func ping(session *quic.Session) error {
	ctx, cancel := context.WithTimeout(session.Context(), 5*time.Second)
	defer cancel()
	stream, err := session.OpenStream(ctx)
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	if err := stream.SetDeadline(deadline); err != nil {
		return err
	}
	if _, err := io.WriteString(stream, "ping"); err != nil {
		return err
	}
	if err := stream.Close(); err != nil {
		return err
	}
	reply, err := io.ReadAll(io.LimitReader(stream, 5))
	if err != nil {
		return err
	}
	if string(reply) != "pong" {
		return fmt.Errorf("unexpected reply %q", reply)
	}
	return nil
}
