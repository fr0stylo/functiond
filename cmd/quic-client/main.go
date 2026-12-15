package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"functiond/cmd/internal/quicdemo"
	"functiond/pkg/transport/quic"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4443", "server UDP address")
	name := flag.String("server-name", "", "expected server certificate name (defaults to address host)")
	credentials := quicdemo.CredentialFlags("client")
	flag.Parse()
	cert, roots, err := credentials.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := quic.NewClient(*addr, *name, cert, roots)
	sessions := make(chan *quic.Session)
	go func() {
		_ = client.Run(ctx, sessions)
		close(sessions)
	}()
	log.Printf("connecting to %s", *addr)
	for session := range sessions {
		log.Printf("connected to %s", session.PeerCertificate().Subject)
		if err := serve(session); err != nil && ctx.Err() == nil {
			log.Printf("session ended: %v", err)
		}
		_ = session.Close()
	}
}

func serve(session *quic.Session) error {
	for {
		stream, err := session.AcceptStream(session.Context())
		if err != nil {
			return err
		}
		if err := stream.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		request, err := io.ReadAll(io.LimitReader(stream, 5))
		if err != nil {
			return err
		}
		if string(request) != "ping" {
			return fmt.Errorf("unexpected request %q", request)
		}
		if _, err := io.WriteString(stream, "pong"); err != nil {
			return err
		}
		if err := stream.Close(); err != nil {
			return err
		}
	}
}
