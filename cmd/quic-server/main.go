package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"functiond/cmd/internal/quicdemo"
	"functiond/pkg/gateway"
	"functiond/pkg/telemetry"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4443", "UDP listen address")
	credentials := quicdemo.CredentialFlags("server")
	flag.Parse()
	cert, roots, err := credentials.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	registrar := gateway.NewNodeRegistrar()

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

	if err := gateway.Start(
		ctx, *addr, &cert, roots, registrar,
	); err != nil {
		slog.ErrorContext(ctx, "gateway error", "error", err)
	}
}
