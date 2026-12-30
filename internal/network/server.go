package network

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"github.com/quic-go/quic-go"
)

type commandKind uint8

const (
	commandLobby commandKind = iota
	commandRemove
	commandInput
	commandAction
)

type command struct {
	prepared *party
	kind     commandKind
	id       protocol.EntityID
	request  protocol.Message
	input    protocol.Input
	action   protocol.Action
	result   chan protocol.Message
}

type serverClient struct {
	runID     uint64
	id        protocol.EntityID
	conn      quic.Connection
	stream    quic.Stream
	reliable  chan protocol.Message
	done      chan struct{}
	lastSeen  atomic.Int64
	lastInput atomic.Int64
	actionMu  sync.Mutex
	actions   []time.Time
	closeOnce sync.Once
}

type Server struct {
	maze, graph, generated, autoSeed bool
	nextSeed                         atomic.Int64
	loadTimeout                      time.Duration
	layout                           dungeon.Layout
	addr                             string
	seed                             int64
	curse                            string
	trait                            string
	rooms                            map[protocol.EntityID]*party
	membership                       map[protocol.EntityID]*party
	nextLobby                        protocol.EntityID
	listener                         *quic.Listener
	packetConn                       net.PacketConn
	discoveryIdentity                discoveryID
	discovery                        *discoveryResponder
	commands                         chan command
	clients                          map[protocol.EntityID]*serverClient
	mu                               sync.RWMutex
	nextID                           atomic.Uint64
	cancel                           context.CancelFunc
}

func NewServer(addr string, seed int64) *Server {
	return &Server{loadTimeout: 15 * time.Second, layout: dungeon.StandardLayout(), addr: addr, seed: seed, rooms: make(map[protocol.EntityID]*party), membership: make(map[protocol.EntityID]*party), commands: make(chan command, 1024), clients: make(map[protocol.EntityID]*serverClient)}
}

// UseTestEncounter configures a private roster before Listen.
func (s *Server) UseTestEncounter(name string) error {
	if name == "" {
		return nil
	}
	if name != "swarm" {
		return fmt.Errorf("unknown -test-encounter %q (expected swarm)", name)
	}
	if s.generated || s.graph || s.maze {
		return fmt.Errorf("-test-encounter swarm requires -map standard, incompatible with generated, graph or maze")
	}
	l, err := dungeon.SwarmLayout()
	if err != nil {
		return err
	}
	s.layout = l
	return nil
}

func (s *Server) UseCurse(mode string) error {
	if mode != "" && (!s.generated && !s.maze || (mode != "off" && mode != "deal" && mode != "on")) {
		return fmt.Errorf("-curse requires generated or maze and on, deal or off")
	}
	s.curse = mode
	return nil
}

func (s *Server) UseTrait(mode string) error {
	switch mode {
	case "auto":
	case "off", string(protocol.BurningTrail), string(protocol.ThunderMark), string(protocol.Commander):
		if !s.generated {
			return fmt.Errorf("-trait requires -map generated")
		}
	default:
		return fmt.Errorf("unknown trait %q", mode)
	}
	s.trait = mode
	return nil
}

// UseGenerated selects the server mode before Listen.
func (s *Server) UseGenerated(autoSeed bool) {
	s.generated, s.autoSeed = true, autoSeed
	s.nextSeed.Store(time.Now().UnixNano())
}

func (s *Server) Addr() string {
	if s.listener == nil {
		return s.addr
	}
	return s.listener.Addr().String()
}

func (s *Server) Listen() error {
	if s.discoveryIdentity == (discoveryID{}) {
		if _, err := rand.Read(s.discoveryIdentity[:]); err != nil {
			return err
		}
	}
	tlsConfig, err := serverTLSConfig()
	if err != nil {
		return err
	}
	cfg := &quic.Config{MaxIdleTimeout: 15 * time.Second, KeepAlivePeriod: 5 * time.Second, EnableDatagrams: true}
	var listener *quic.Listener
	if host, _, _ := net.SplitHostPort(s.addr); host == "0.0.0.0" {
		// Honour an explicit IPv4 bind. A dual-stack socket on Windows can
		// otherwise claim an occupied UDP4 port and miss loopback clients.
		conn, bindErr := net.ListenPacket("udp4", s.addr)
		if bindErr != nil {
			return bindErr
		}
		listener, err = quic.Listen(conn, tlsConfig, cfg)
		if err != nil {
			_ = conn.Close()
			return err
		}
		s.packetConn = conn
	} else {
		listener, err = quic.ListenAddr(s.addr, tlsConfig, cfg)
	}
	if err != nil {
		return err
	}
	s.listener = listener
	// Advertising is best effort, and only on a real LAN-capable bind.
	// Explicit loopback/private test servers still work normally without
	// occupying an unrelated discovery slot. Wildcard binds support the
	// host's current VPN/LAN adapters; a custom IPv4 bind is limited to it.
	if addr, ok := listener.Addr().(*net.UDPAddr); ok && (addr.IP.IsUnspecified() || eligibleDiscoveryIP(addr.IP)) {
		var gameIP net.IP
		links := discoveryLinks
		if !addr.IP.IsUnspecified() {
			gameIP = addr.IP.To4()
			links = func() []discoveryLink {
				var out []discoveryLink
				for _, link := range discoveryLinks() {
					if link.ip.Equal(gameIP) {
						out = append(out, link)
					}
				}
				return out
			}
		}
		// Always receive on wildcard: several kernels do not deliver a
		// broadcast to a socket bound to a specific unicast adapter IP.
		if responder, e := startDiscoveryResponder(net.IPv4zero, defaultDiscoveryPorts(), addr.Port, s.discoveryIdentity, links, gameIP); e == nil {
			s.discovery = responder
		} else {
			log.Printf("LAN discovery unavailable: %v (direct connection still works)", e)
		}
	}
	return nil
}

func (s *Server) Serve(ctx context.Context) error {
	if s.listener == nil {
		if err := s.Listen(); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	defer cancel()
	defer s.discovery.Close()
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
			for _, p := range s.rooms {
				if len(p.members) == 0 || len(p.world.Players) == 0 {
					if len(p.members) == 0 && time.Since(p.emptySince) > 5*time.Minute {
						delete(s.rooms, p.id)
					}
					continue
				}
				p.world.Step(1.0 / protocol.TickRate)
				s.broadcastEvents(p)
				if p.world.Tick%protocol.SnapshotEvery == 0 {
					s.broadcastSnapshot(p)
				}
			}
		case <-timeoutTicker.C:
			s.removeTimedOut()
		}
	}
}

func (s *Server) Close() {
	s.mu.RLock()
	cancel := s.cancel
	s.mu.RUnlock()
	if cancel != nil {
		cancel()
	}
	if s.listener != nil {
		_ = s.listener.Close()
		if s.packetConn != nil {
			_ = s.packetConn.Close()
		}
	}
	s.discovery.Close()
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
	id := protocol.EntityID(1<<32 + s.nextID.Add(1))
	defer func() {
		select {
		case s.commands <- command{kind: commandRemove, id: id}:
		case <-ctx.Done():
		}
		_ = conn.CloseWithError(0, "closed")
	}()
	request := func(req protocol.Message, prepared *party) protocol.Message {
		result := make(chan protocol.Message, 1)
		select {
		case s.commands <- command{kind: commandLobby, id: id, request: req, result: result, prepared: prepared}:
		case <-ctx.Done():
			return reject("server closed")
		}
		select {
		case reply := <-result:
			return reply
		case <-ctx.Done():
			return reject("server closed")
		}
	}
	var run uint64
	for {
		req, err := protocol.ReadMessage(stream)
		if err != nil {
			return
		}
		if req.Kind == protocol.MessageReady {
			return
		}
		var prepared *party
		if req.Kind == protocol.MessageCreate && req.Hello != nil && req.Hello.Protocol == protocol.Version && req.Lobby.Limit >= 1 && req.Lobby.Limit <= protocol.MaxParty {
			prepared, err = s.prepareLobby(req.Lobby)
			if err != nil {
				if protocol.WriteMessage(stream, reject("Invalid dungeon: "+err.Error())) != nil {
					return
				}
				continue
			}
		}
		reply := request(req, prepared)
		data := reply.Map
		reply.Map = nil
		if reply.Kind == protocol.MessageWelcome {
			_ = stream.SetDeadline(time.Now().Add(s.loadTimeout))
		}
		if protocol.WriteMessage(stream, reply) != nil {
			return
		}
		if reply.Kind != protocol.MessageWelcome {
			continue
		}
		run = reply.Welcome.RunID
		for attempt := 0; ; attempt++ {
			if protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageMap, RunID: run, Map: data}) != nil {
				return
			}
			ack, err := protocol.ReadMessage(stream)
			if err != nil {
				return
			}
			if ack.Kind != protocol.MessageReady || ack.RunID != run {
				_ = protocol.WriteMessage(stream, reject("invalid run acknowledgement"))
				return
			}
			if ack.MapHash == reply.Welcome.MapHash {
				initial := request(ack, nil)
				if protocol.WriteMessage(stream, initial) != nil || initial.Kind != protocol.MessageSnapshot {
					return
				}
				break
			}
			if attempt == 1 {
				_ = protocol.WriteMessage(stream, reject("map hash mismatch after retry"))
				return
			}
		}
		_ = stream.SetDeadline(time.Time{})
		break
	}
	client := &serverClient{runID: run, id: id, conn: conn, stream: stream, reliable: make(chan protocol.Message, 128), done: make(chan struct{})}
	client.lastSeen.Store(time.Now().UnixNano())
	s.mu.Lock()
	s.clients[id] = client
	s.mu.Unlock()
	go s.reliableWriter(client)
	go s.reliableReader(client)
	go s.datagramReader(ctx, client)
	select {
	case <-client.done:
	case <-ctx.Done():
		s.disconnect(client, 0, "closed")
	}
}

func (s *Server) reliableWriter(client *serverClient) {
	for {
		select {
		case message := <-client.reliable:
			if err := protocol.WriteMessage(client.stream, message); err != nil {
				s.disconnect(client, 6, "write failed")
				return
			}
		case <-client.done:
			return
		}
	}
}

func (s *Server) reliableReader(client *serverClient) {
	for {
		message, err := protocol.ReadMessage(client.stream)
		if err != nil {
			s.disconnect(client, 0, "closed")
			return
		}
		client.lastSeen.Store(time.Now().UnixNano())
		if message.RunID == client.runID && message.Kind == protocol.MessageAction && message.Action != nil && client.allowAction() {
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
		if err != nil || datagram.RunID != client.runID || datagram.Input == nil {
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
			p := s.membership[command.id]
			switch command.kind {
			case commandLobby:
				command.result <- s.admit(command.id, command.request, command.prepared)
			case commandRemove:
				s.leave(command.id)
				s.forgetClient(command.id)
			case commandInput:
				if p != nil {
					_ = p.world.ApplyInput(command.id, command.input)
				}
			case commandAction:
				if p == nil {
					continue
				}
				if command.action.Kind == protocol.ActionStart {
					if command.id == p.host && !p.started && len(p.pending) == 0 {
						p.started = true
						p.world.StartRunStats()
						p.world.LockExpeditionParty()
						p.world.Dungeon.SetStartLocked(false)
					}
				} else {
					if !p.started && command.action.Kind == protocol.ActionUpgrade {
						if hero := p.world.Players[command.id]; hero != nil && hero.Offer.Fountain == protocol.StartingLoadout {
							continue // lobby roster is still forming; the draft opens at Start
						}
					}
					if p.meta.Mode != "training" || p.started {
						if err := p.world.ApplyAction(command.id, command.action); err == nil && p.meta.Mode == "training" && command.action.Kind == protocol.ActionTraining {
							hero := p.world.Players[command.id]
							p.roster[hero.Name] = hero.Class
						}
					}
				}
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

func (s *Server) broadcastEvents(p *party) {
	for _, event := range p.world.DrainEvents() {
		if event.Kind == protocol.EventClassCompleted {
			if event.TargetID == 0 || event.TargetID != event.PlayerID || event.CompletedClass == "" || p.completedClass(event.TargetID) != event.CompletedClass {
				continue
			}
			event.RunID = p.meta.RunID
		}
		if event.TargetID != 0 {
			s.sendTo(event.TargetID, protocol.Message{RunID: p.meta.RunID, Kind: protocol.MessageEvent, Event: &event})
		} else {
			s.broadcast(p, protocol.Message{RunID: p.meta.RunID, Kind: protocol.MessageEvent, Event: &event})
		}
	}
}

func (p *party) snapshot() protocol.Snapshot {
	snapshot := p.world.Snapshot()
	snapshot.RunID = p.meta.RunID
	if !p.started {
		snapshot.WaitingHost = p.host
		snapshot.LobbyLimit = p.limit
	}
	return snapshot
}
func (s *Server) broadcastSnapshot(p *party) {
	snapshot := p.snapshot()
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id := range p.world.Players {
		client := s.clients[id]
		if client == nil {
			continue
		}
		personal := personalSnapshot(snapshot, id)
		personal.CompletedClass = p.completedClass(id)
		packets, err := protocol.EncodeSnapshotPackets(personal)
		if err != nil {
			continue
		}
		message := protocol.Message{Kind: protocol.MessageSnapshot, Snapshot: &personal}
		sent := true
		for _, packet := range packets {
			if err = client.conn.SendDatagram(packet); err != nil {
				sent = false
				break
			}
		}
		if sent {
			continue
		}
		select {
		case client.reliable <- message:
		default:
			go s.disconnect(client, 7, "slow client")
		}
	}
}

func (s *Server) broadcast(p *party, message protocol.Message) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id := range p.world.Players {
		client := s.clients[id]
		if client == nil {
			continue
		}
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
		close(client.done)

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
		s.disconnect(client, 0, "server closed")
	}
}

func (s *Server) String() string { return fmt.Sprintf("DungeonForge server %s", s.Addr()) }
func personalSnapshot(s protocol.Snapshot, id protocol.EntityID) protocol.Snapshot {
	// Completion is filled only from the actual party/player evidence after
	// this generic copy, never forwarded from an existing personal packet.
	s.CompletedClass = ""
	s.Players = append([]protocol.PlayerState(nil), s.Players...)
	for i, p := range s.Players {
		if p.ID != id {
			s.Players[i].Offer = protocol.Offer{}
			s.Players[i].Deal = protocol.Deal{}
			s.Players[i].Used = nil
			s.Players[i].SpringExhausted = false
			s.Players[i].RewardHistory = nil
			s.Players[i].Relics = nil
			s.Players[i].Awakening = nil
		}
	}
	return s
}

func (s *Server) UseMaze(autoSeed bool) {
	s.maze, s.autoSeed = true, autoSeed
	s.nextSeed.Store(time.Now().UnixNano())
}

func (s *Server) UseGraph() { s.graph = true; s.layout = dungeon.GraphLayout() }
