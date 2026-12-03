package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dungeonforge/internal/network"
	"dungeonforge/internal/protocol"
)

func main() {
	address := flag.String("addr", "0.0.0.0", "listen address")
	port := flag.Int("port", 7777, "UDP port")
	seed := flag.Int64("seed", time.Now().UnixNano(), "deterministic simulation seed")
	flag.Parse()
	server := network.NewServer(fmt.Sprintf("%s:%d", *address, *port), *seed)
	if err := server.Listen(); err != nil {
		log.Fatalf("listen: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("%s; protocol %d; 30 ticks/s", server.String(), protocol.Version)
	if err := server.Serve(ctx); err != nil {
		log.Printf("server: %v", err)
	}
	server.Close()
}
