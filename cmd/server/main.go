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
	mode := flag.String("map", "maze", "maze, standard, graph or generated")
	encounter := flag.String("test-encounter", "", "optional standard test encounter: swarm")
	trait := flag.String("trait", "auto", "generated fight 6: auto, off, trail, thunder, commander")
	curse := flag.String("curse", "", "maze dead end or generated fight 2: on (default), deal or off")
	flag.Parse()
	server := network.NewServer(fmt.Sprintf("%s:%d", *address, *port), *seed)
	switch *mode {
	case "standard":
	case "graph", "maze":
		explicit := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "trait" || f.Name == "curse" && *mode == "graph" || f.Name == "test-encounter" {
				log.Fatalf("-%s incompatible with -map %s", f.Name, *mode)
			}
			if f.Name == "seed" {
				explicit = true
			}
		})
		if *mode == "graph" {
			server.UseGraph()
		} else {
			server.UseMaze(!explicit)
		}
	case "generated":
		explicit := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "seed" {
				explicit = true
			}
		})
		server.UseGenerated(!explicit)
	default:
		log.Fatalf("unknown map mode %q", *mode)
	}
	if err := server.UseCurse(*curse); err != nil {
		log.Fatal(err)
	}
	if err := server.UseTrait(*trait); err != nil {
		log.Fatal(err)
	}
	if err := server.UseTestEncounter(*encounter); err != nil {
		log.Fatal(err)
	}
	if err := server.Listen(); err != nil {
		log.Fatalf("listen: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("%s; map=%s; protocol %d; 30 ticks/s", server.String(), *mode, protocol.Version)
	if err := server.Serve(ctx); err != nil {
		log.Printf("server: %v", err)
	}
	server.Close()
}
