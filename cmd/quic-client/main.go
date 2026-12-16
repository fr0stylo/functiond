package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"functiond/cmd/internal/quicdemo"
	"functiond/pkg/agent"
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
	agent.Start(ctx, *addr, *name, &cert, roots)
}
