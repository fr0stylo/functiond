package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"functiond/cmd/internal/quicdemo"
	"functiond/pkg/gateway"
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

	if err := gateway.Start(
		ctx, *addr, &cert, roots, registrar,
	); err != nil {
		slog.ErrorContext(ctx, "gateway error", "error", err)
	}
}
