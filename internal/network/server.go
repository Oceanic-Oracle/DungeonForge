package network

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"github.com/quic-go/quic-go"
)

type commandKind uint8

const (
	commandAdd commandKind = iota
	commandRemove
	commandInput
	commandAction
)

type command struct {
	kind   commandKind
	id     protocol.EntityID
	name   string
	class  protocol.ClassID
	input  protocol.Input
	action protocol.Action
	result chan error
}

type serverClient struct {
	id        protocol.EntityID
	conn      quic.Connection
	stream    quic.Stream
	reliable  chan protocol.Message
	lastSeen  atomic.Int64
	lastInput atomic.Int64
	actionMu  sync.Mutex
	actions   []time.Time
	closeOnce sync.Once
}

type Server struct {
	addr     string
	world    *simulation.World
	listener *quic.Listener
	commands chan command
	clients  map[protocol.EntityID]*serverClient
	mu       sync.RWMutex
	nextID   atomic.Uint64
	cancel   context.CancelFunc
}

func NewServer(addr string, seed int64) *Server {
	return &Server{addr: addr, world: simulation.NewWorld(seed), commands: make(chan command, 1024), clients: make(map[protocol.EntityID]*serverClient)}
}
func (s *Server) Addr() string {
	if s.listener == nil {
		return s.addr
	}
	return s.listener.Addr().String()
}
func (s *Server) World() *simulation.World { return s.world }

func (s *Server) Listen() error {
	tlsConfig, err := serverTLSConfig()
	if err != nil {
		return err
	}
	listener, err := quic.ListenAddr(s.addr, tlsConfig, &quic.Config{MaxIdleTimeout: 15 * time.Second, KeepAlivePeriod: 5 * time.Second, EnableDatagrams: true})
	if err != nil {
		return err
	}
	s.listener = listener
	return nil
}

func (s *Server) Serve(ctx context.Context) error {
	if s.listener == nil {
		if err := s.Listen(); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	defer cancel()
	go s.acceptLoop(ctx)
	ticker := time.NewTicker(time.Second / protocol.TickRate)
	defer ticker.Stop()
	timeoutTicker := time.NewTicker(2 * time.Second)
	defer timeoutTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.closeAll()
			return nil
		case <-ticker.C:
			s.processCommands(ctx)
			s.world.Step(1.0 / protocol.TickRate)
			s.broadcastEvents()
			if s.world.Tick%protocol.SnapshotEvery == 0 {
				s.broadcastSnapshot()
			}
		case <-timeoutTicker.C:
			s.removeTimedOut()
		}
	}
}

func (s *Server) Close() {
	if s.cancel != nil {
		s.cancel()
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	s.closeAll()
}

func (s *Server) acceptLoop(ctx context.Context) {
	for {
		conn, err := s.listener.Accept(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("QUIC accept: %v", err)
			}
			return
		}
		go s.handleConnection(ctx, conn)
	}
}

func (s *Server) handleConnection(ctx context.Context, conn quic.Connection) {
	stream, err := conn.AcceptStream(ctx)
	if err != nil {
		_ = conn.CloseWithError(1, "missing reliable stream")
		return
	}
	_ = stream.SetReadDeadline(time.Now().Add(5 * time.Second))
	message, err := protocol.ReadMessage(stream)
	_ = stream.SetReadDeadline(time.Time{})
	if err != nil || message.Kind != protocol.MessageHello || message.Hello == nil {
		_ = conn.CloseWithError(2, "invalid hello")
		return
	}
	hello := message.Hello
	if hello.Protocol != protocol.Version {
		_ = protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageError, Error: "protocol version mismatch"})
		_ = conn.CloseWithError(3, "protocol mismatch")
		return
	}
	class, err := protocol.ParseClass(hello.Class)
	if err != nil {
		_ = protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageError, Error: err.Error()})
		_ = conn.CloseWithError(4, "invalid class")
		return
	}
	id := protocol.EntityID(s.nextID.Add(1))
	result := make(chan error, 1)
	select {
	case s.commands <- command{kind: commandAdd, id: id, name: hello.Name, class: class, result: result}:
	case <-ctx.Done():
		return
	}
	select {
	case err = <-result:
	case <-time.After(2 * time.Second):
		err = errors.New("server busy")
	case <-ctx.Done():
		return
	}
	if err != nil {
		_ = protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageError, Error: err.Error()})
		_ = conn.CloseWithError(5, "join rejected")
		return
	}
	client := &serverClient{id: id, conn: conn, stream: stream, reliable: make(chan protocol.Message, 128)}
	client.lastSeen.Store(time.Now().UnixNano())
	if err = protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageWelcome, Welcome: &protocol.Welcome{ClientID: id, PlayerID: id, Tick: s.world.Tick, Seed: s.world.Seed()}}); err != nil {
		s.enqueue(command{kind: commandRemove, id: id})
		return
	}
	s.mu.Lock()
	s.clients[id] = client
	s.mu.Unlock()
	go s.reliableWriter(client)
	go s.reliableReader(client)
	go s.datagramReader(ctx, client)
}

func (s *Server) reliableWriter(client *serverClient) {
	for message := range client.reliable {
		if err := protocol.WriteMessage(client.stream, message); err != nil {
			client.closeOnce.Do(func() {
				s.enqueue(command{kind: commandRemove, id: client.id})
				_ = client.conn.CloseWithError(6, "write failed")
			})
			return
		}
	}
}

func (s *Server) reliableReader(client *serverClient) {
	for {
		message, err := protocol.ReadMessage(client.stream)
		if err != nil {
			client.closeOnce.Do(func() {
				s.enqueue(command{kind: commandRemove, id: client.id})
				_ = client.conn.CloseWithError(0, "closed")
			})
			return
		}
		client.lastSeen.Store(time.Now().UnixNano())
		if message.Kind == protocol.MessageAction && message.Action != nil && client.allowAction() {
			s.enqueue(command{kind: commandAction, id: client.id, action: *message.Action})
		}
	}
}

func (s *Server) datagramReader(ctx context.Context, client *serverClient) {
	for {
		data, err := client.conn.ReceiveDatagram(ctx)
		if err != nil {
			return
		}
		datagram, err := protocol.DecodeDatagram(data)
		if err != nil || datagram.Input == nil {
			continue
		}
		now := time.Now()
		previous := time.Unix(0, client.lastInput.Load())
		if now.Sub(previous) < 5*time.Millisecond {
			continue
		}
		client.lastInput.Store(now.UnixNano())
		client.lastSeen.Store(now.UnixNano())
		s.enqueue(command{kind: commandInput, id: client.id, input: *datagram.Input})
	}
}

func (c *serverClient) allowAction() bool {
	c.actionMu.Lock()
	defer c.actionMu.Unlock()
	now := time.Now()
	cutoff := now.Add(-time.Second)
	kept := c.actions[:0]
	for _, at := range c.actions {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	c.actions = kept
	if len(c.actions) >= 24 {
		return false
	}
	c.actions = append(c.actions, now)
	return true
}

func (s *Server) enqueue(command command) {
	select {
	case s.commands <- command:
	default:
	}
}

func (s *Server) processCommands(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case command := <-s.commands:
			switch command.kind {
			case commandAdd:
				command.result <- s.world.AddPlayer(command.id, command.name, command.class)
			case commandRemove:
				s.world.RemovePlayer(command.id)
				s.forgetClient(command.id)
			case commandInput:
				_ = s.world.ApplyInput(command.id, command.input)
			case commandAction:
				_ = s.world.ApplyAction(command.id, command.action)
			}
		default:
			return
		}
	}
}

func (s *Server) forgetClient(id protocol.EntityID) {
	s.mu.Lock()
	delete(s.clients, id)
	s.mu.Unlock()
}

func (s *Server) broadcastEvents() {
	for _, event := range s.world.DrainEvents() {
		if event.TargetID != 0 {
			s.sendTo(event.TargetID, protocol.Message{Kind: protocol.MessageEvent, Event: &event})
		} else {
			s.broadcast(protocol.Message{Kind: protocol.MessageEvent, Event: &event})
		}
	}
}

func (s *Server) broadcastSnapshot() {
	snapshot := s.world.Snapshot()
	data, err := protocol.EncodeDatagram(protocol.Datagram{Snapshot: &snapshot})
	if err != nil {
		return
	}
	message := protocol.Message{Kind: protocol.MessageSnapshot, Snapshot: &snapshot}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, client := range s.clients {
		if len(data) <= protocol.MaxDatagramSize {
			if err = client.conn.SendDatagram(data); err == nil {
				continue
			}
		}
		select {
		case client.reliable <- message:
		default:
			go s.disconnect(client, 7, "slow client")
		}
	}
}

func (s *Server) broadcast(message protocol.Message) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, client := range s.clients {
		select {
		case client.reliable <- message:
		default:
			go s.disconnect(client, 7, "slow client")
		}
	}
}
func (s *Server) sendTo(id protocol.EntityID, message protocol.Message) {
	s.mu.RLock()
	client := s.clients[id]
	s.mu.RUnlock()
	if client != nil {
		select {
		case client.reliable <- message:
		default:
			go s.disconnect(client, 7, "slow client")
		}
	}
}

func (s *Server) disconnect(client *serverClient, code quic.ApplicationErrorCode, reason string) {
	client.closeOnce.Do(func() {
		s.enqueue(command{kind: commandRemove, id: client.id})
		_ = client.conn.CloseWithError(code, reason)
	})
}
func (s *Server) removeTimedOut() {
	now := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, client := range s.clients {
		if now.Sub(time.Unix(0, client.lastSeen.Load())) > 12*time.Second {
			go s.disconnect(client, 8, "timeout")
		}
	}
}
func (s *Server) closeAll() {
	s.mu.Lock()
	clients := s.clients
	s.clients = make(map[protocol.EntityID]*serverClient)
	s.mu.Unlock()
	for _, client := range clients {
		_ = client.conn.CloseWithError(0, "server closed")
	}
}

func (s *Server) String() string { return fmt.Sprintf("DungeonForge server %s", s.Addr()) }
