package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"functiond/cmd/internal/quicdemo"
	"functiond/pkg/agent"
	"functiond/pkg/telemetry"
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

	shutdown, err := telemetry.InitTracing(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(flushCtx); err != nil {
			log.Printf("trace shutdown: %v", err)
		}
	}()

	agent.Start(ctx, *addr, *name, &cert, roots)
}
