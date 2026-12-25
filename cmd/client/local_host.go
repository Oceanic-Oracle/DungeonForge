package main

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"dungeonforge/internal/network"
)

// A client owns the normal local host in-process. No subprocess, console,
// command shell or independent server executable is launched. The server
// keeps running while the user visits remote parties; closing the client
// stops the listener, discovery responder and simulation loop together.
type localHost struct {
	Address string
	server  *network.Server
	cancel  context.CancelFunc
	done    chan struct{}
	once    sync.Once
}

func startLocalHost(parent context.Context) (*localHost, error) {
	return startLocalHostOn(parent, "0.0.0.0:7777")
}

func startLocalHostOn(parent context.Context, preferred string) (*localHost, error) {
	var s *network.Server
	var err error
	for _, address := range []string{preferred, "0.0.0.0:0"} {
		s = network.NewServer(address, time.Now().UnixNano())
		s.UseMaze(true)
		if err = s.Listen(); err == nil {
			break
		}
		s.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("start local host: %w", err)
	}
	_, port, err := net.SplitHostPort(s.Addr())
	if err != nil {
		s.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	h := &localHost{Address: net.JoinHostPort("127.0.0.1", port), server: s, cancel: cancel, done: make(chan struct{})}
	go func() { defer close(h.done); _ = s.Serve(ctx); s.Close() }()
	return h, nil
}

func (h *localHost) Close() {
	if h == nil {
		return
	}
	h.once.Do(func() { h.cancel(); h.server.Close(); <-h.done })
}
