package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The relay can only bind and forward to loopback. It operates on actual UDP
// packets of real QUIC connections, without parsing their encrypted payloads.
// Each direction holds at most one packet to exercise reordering.
type faultOrder struct {
	count uint64
	held  []byte
}

type faultRoute struct {
	relay      *loopbackFaultRelay
	client     net.UDPAddr
	upstream   *net.UDPConn
	blocked    atomic.Bool
	toServer   faultOrder
	fromServer faultOrder
}

type loopbackFaultRelay struct {
	socket     *net.UDPConn
	backend    *net.UDPAddr
	mu         sync.Mutex
	routes     map[string]*faultRoute
	closed     bool
	wg         sync.WaitGroup
	armed      atomic.Bool
	dropped    atomic.Uint64
	reordered  atomic.Uint64
	blackholed atomic.Uint64
}

func newLoopbackFaultRelay(t *testing.T, backend string) *loopbackFaultRelay {
	t.Helper()
	addr, err := net.ResolveUDPAddr("udp4", backend)
	if err != nil || addr == nil || !addr.IP.IsLoopback() {
		t.Fatal("fault relay requires a loopback backend", backend, err)
	}
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	r := &loopbackFaultRelay{socket: sock, backend: addr, routes: make(map[string]*faultRoute)}
	r.wg.Add(1)
	go r.readClients()
	t.Cleanup(r.Close)
	return r
}

func (r *loopbackFaultRelay) Addr() string { return r.socket.LocalAddr().String() }

func (r *loopbackFaultRelay) Close() {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		_ = r.socket.Close()
		for _, route := range r.routes {
			_ = route.upstream.Close()
		}
	}
	r.mu.Unlock()
	r.wg.Wait()
}

func (r *loopbackFaultRelay) route(addr *net.UDPAddr) *faultRoute {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !addr.IP.IsLoopback() {
		return nil
	}
	key := addr.String()
	if route := r.routes[key]; route != nil {
		return route
	}
	conn, err := net.DialUDP("udp4", nil, r.backend)
	if err != nil {
		return nil
	}
	client := *addr
	client.IP = append(net.IP(nil), addr.IP...)
	route := &faultRoute{relay: r, client: client, upstream: conn}
	r.routes[key] = route
	r.wg.Add(1)
	go route.readServer()
	return route
}

func (r *loopbackFaultRelay) blockPort(port int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, route := range r.routes {
		if route.client.Port == port {
			route.blocked.Store(true)
			return true
		}
	}
	return false
}

func (r *loopbackFaultRelay) readClients() {
	defer r.wg.Done()
	buf := make([]byte, 65535)
	for {
		n, addr, err := r.socket.ReadFromUDP(buf)
		if err != nil {
			return
		}
		route := r.route(addr)
		if route != nil {
			route.forward(&route.toServer, buf[:n], func(b []byte) { _, _ = route.upstream.Write(b) })
		}
	}
}

func (route *faultRoute) readServer() {
	defer route.relay.wg.Done()
	buf := make([]byte, 65535)
	for {
		n, err := route.upstream.Read(buf)
		if err != nil {
			return
		}
		route.forward(&route.fromServer, buf[:n], func(b []byte) {
			_, _ = route.relay.socket.WriteToUDP(b, &route.client)
		})
	}
}

func (route *faultRoute) forward(order *faultOrder, packet []byte, write func([]byte)) {
	r := route.relay
	if route.blocked.Load() {
		r.blackholed.Add(1)
		return
	}
	if !r.armed.Load() {
		if order.held != nil {
			write(order.held)
			order.held = nil
		}
		write(packet)
		return
	}
	order.count++
	if order.count%31 == 0 {
		r.dropped.Add(1)
		return
	}
	if order.held != nil {
		write(packet)
		write(order.held)
		order.held = nil
		r.reordered.Add(1)
		return
	}
	if order.count%13 == 0 {
		// Copy this datagram: the UDP receive buffer is reused on the
		// next read and each direction keeps only one held packet.
		order.held = append([]byte(nil), packet...)
		return
	}
	write(packet)
}

func faultConnect(t *testing.T, ctx context.Context, address string, kind protocol.MessageKind, info protocol.LobbyInfo, name string, class protocol.ClassID) (*Client, protocol.LobbyInfo) {
	t.Helper()
	l, err := Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	reply, err := l.Request(ctx, kind, name, info, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := l.Join(ctx, name, class)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, reply.Lobby
}

func faultInputPulse(ctx context.Context, c *Client, move protocol.Vec2) func() {
	pulseCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second / protocol.TickRate)
		defer ticker.Stop()
		var seq uint32
		for {
			select {
			case <-pulseCtx.Done():
				return
			case <-ticker.C:
				seq++
				if c.SendInput(protocol.Input{Sequence: seq, Move: move, Aim: protocol.Vec2{Y: 1}}) != nil {
					return
				}
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { cancel(); <-done }) }
}

func faultSnapshot(t *testing.T, ctx context.Context, client *Client, limit time.Duration, check func(protocol.Snapshot) bool) protocol.Snapshot {
	t.Helper()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	var last uint64
	for {
		select {
		case s := <-client.Snapshots():
			if s.Tick < last {
				t.Fatalf("snapshot tick reversed under disorder: %d after %d", s.Tick, last)
			}
			last = s.Tick
			if check(s) {
				return s
			}
		case err := <-client.Errors():
			t.Fatalf("fault test client: %v", err)
		case <-timer.C:
			t.Fatalf("fault scenario timed out at snapshot tick %d", last)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func faultPosition(s protocol.Snapshot, id protocol.EntityID) (protocol.Vec2, bool) {
	for _, h := range s.Players {
		if h.ID == id {
			return h.Position, true
		}
	}
	return protocol.Vec2{}, false
}

func TestLoopbackQUICBlackholeRejoin(t *testing.T) {
	if os.Getenv("DF_NETWORK_FAULT") != "1" {
		t.Skip("DF_NETWORK_FAULT=1 enables real loopback loss/reordering and idle timeout scenario")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	s, _ := identityServer(t, "127.0.0.1:0", 42)
	relay := newLoopbackFaultRelay(t, s.Addr())
	host, info := faultConnect(t, ctx, relay.Addr(), protocol.MessageCreate, protocol.LobbyInfo{Limit: 3}, "Host", protocol.Guardian)
	peer, _ := faultConnect(t, ctx, relay.Addr(), protocol.MessageEnter, info, "Returning", protocol.Ranger)
	third, _ := faultConnect(t, ctx, relay.Addr(), protocol.MessageEnter, info, "Third", protocol.Cleric)
	oldRun, oldID := peer.Run.RunID, peer.PlayerID()
	// Wait for an ordinary published snapshot before capturing the
	// server-side peer; the handshake itself precedes worker creation.
	waitSnapshot(t, peer, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
	s.mu.RLock()
	serverPeer := s.clients[oldID]
	s.mu.RUnlock()
	if serverPeer == nil {
		t.Fatal("missing peer snapshot worker")
	}
	hostStop := faultInputPulse(ctx, host, protocol.Vec2{})
	defer hostStop()
	thirdStop := faultInputPulse(ctx, third, protocol.Vec2{})
	defer thirdStop()

	// Switch on moderate reproducible loss and reordering after the
	// ordinary handshakes; Start must still arrive via reliable QUIC.
	relay.armed.Store(true)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	first := faultSnapshot(t, ctx, host, 6*time.Second, func(s protocol.Snapshot) bool {
		return s.WaitingHost == 0 && len(s.Players) == 3
	})
	origin, ok := faultPosition(first, oldID)
	if !ok {
		t.Fatal("peer missing from started party")
	}
	peerStop := faultInputPulse(ctx, peer, protocol.Vec2{X: 1})
	defer peerStop()
	moving := faultSnapshot(t, ctx, host, 6*time.Second, func(s protocol.Snapshot) bool {
		pos, ok := faultPosition(s, oldID)
		return ok && pos.X > origin.X+.4
	})

	// Drop both directions for one existing transport; its local close
	// cannot reach the server. Other members keep ordinary heartbeats.
	addr, ok := peer.conn.LocalAddr().(*net.UDPAddr)
	if !ok || !relay.blockPort(addr.Port) {
		t.Fatal("could not blackhole the actual peer route")
	}
	blackholeStart := time.Now()
	deadline := time.Now().Add(time.Second)
	for relay.blackholed.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("blackhole fixture did not drop any real packets")
		}
		time.Sleep(5 * time.Millisecond)
	}
	peerStop()
	peer.Close()

	// A new transport genuinely reaches the original run at the GUI's
	// normal first retry interval while its old slot has not timed out.
	// The server must not steal the slot or join another run.
	if delay := time.Until(blackholeStart.Add(3 * time.Second)); delay > 0 {
		time.Sleep(delay)
	}
	back, err := Dial(ctx, relay.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer back.Close()
	reply, err := back.Reenter(ctx, "Returning", info, oldRun)
	if err == nil || reply.Kind != protocol.MessageError {
		t.Fatal("old peer slot was not protected before timeout", reply, err)
	}
	t.Logf("early rejoin at %v rejected: %s", time.Since(blackholeStart), err)
	if !IsRejoinPending(err) || reply.RunID != oldRun || err.Error() != "Lobby full" && err.Error() != "name is already in use" {
		t.Fatalf("temporary rejection did not verify original run: %v, %x", err, reply.RunID)
	}

	// Server inactivity expiry is 12 seconds, checked every 2 seconds.
	// Keep the other real clients active and allow only this stage a
	// corresponding bound rather than extending ordinary snapshot waits.
	expired := faultSnapshot(t, ctx, host, 16*time.Second, func(s protocol.Snapshot) bool {
		return len(s.Players) == 2
	})
	elapsed := time.Since(blackholeStart)
	simulated := expired.Tick - moving.Tick
	rate := float64(simulated) / elapsed.Seconds()
	t.Logf("old peer removed after %v; other peers advanced %d→%d (%d ticks, %.2f/s)", elapsed, moving.Tick, expired.Tick, simulated, rate)
	if rate < .8*protocol.TickRate {
		t.Errorf("one unreachable peer stalled the shared simulation: %.2f ticks/s", rate)
	}
	select {
	case <-serverPeer.snapshotDone:
	case <-time.After(time.Second):
		t.Fatal("disconnected peer's snapshot writer did not terminate")
	}
	if _, err := back.Reenter(ctx, "Returning", info, oldRun); err != nil {
		t.Fatal("rejoin after timeout failed", err)
	}
	returned, err := back.Join(ctx, "Returning", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer returned.Close()
	if returned.Run.RunID != oldRun || returned.PlayerID() == oldID {
		t.Fatalf("wrong reconnect identity: run=%x id=%d", returned.Run.RunID, returned.PlayerID())
	}
	faultSnapshot(t, ctx, host, 6*time.Second, func(s protocol.Snapshot) bool {
		return len(s.Players) == 3
	})
	if relay.dropped.Load() == 0 || relay.reordered.Load() == 0 || relay.blackholed.Load() == 0 {
		t.Fatal("fault relay did not exercise every impairment")
	}
	t.Logf("relay drops=%d reorders=%d blackholed=%d", relay.dropped.Load(), relay.reordered.Load(), relay.blackholed.Load())
}

func TestLoopbackClientInputReturnsDuringBlackhole(t *testing.T) {
	if os.Getenv("DF_NETWORK_FAULT") != "1" {
		t.Skip("DF_NETWORK_FAULT=1 enables real loopback client input outage")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
	defer cancel()
	s, _ := identityServer(t, "127.0.0.1:0", 42)
	relay := newLoopbackFaultRelay(t, s.Addr())
	host, _ := faultConnect(t, ctx, relay.Addr(), protocol.MessageCreate, protocol.LobbyInfo{Limit: 1}, "Host", protocol.Guardian)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	faultSnapshot(t, ctx, host, 6*time.Second, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 })
	addr, ok := host.conn.LocalAddr().(*net.UDPAddr)
	if !ok || !relay.blockPort(addr.Port) {
		t.Fatal("could not blackhole input route")
	}

	// Model the normal GUI thread's 30Hz calls, not a packet flood. The
	// renderer and window processing must be able to keep running even
	// when no QUIC packets can reach the server.
	var returned atomic.Uint64
	done := make(chan struct{})
	pulseCtx, halt := context.WithCancel(ctx)
	defer halt()
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second / protocol.TickRate)
		defer ticker.Stop()
		var seq uint32
		for {
			select {
			case <-pulseCtx.Done():
				return
			case <-ticker.C:
				seq++
				if err := host.SendInput(protocol.Input{Sequence: seq, Move: protocol.Vec2{X: 1}, Aim: protocol.Vec2{Y: 1}}); err != nil {
					return
				}
				returned.Add(1)
			}
		}
	}()
	const measure = 8 * time.Second
	time.Sleep(measure)
	calls := returned.Load()
	t.Logf("%d of ~%d normal input calls returned in %v blackhole", calls, int(measure/time.Second)*protocol.TickRate, measure)
	// Allow generous scheduler jitter, but not a full send queue blocking
	// the caller for most of a eight-second outage.
	if calls < 6*protocol.TickRate {
		t.Errorf("client input caller stalled on congested QUIC: %d calls", calls)
	}
	if relay.blackholed.Load() == 0 {
		t.Fatal("no real packets reached the blackhole")
	}
	// Keep the physical relay blackholed until QUIC reports the actual
	// ordinary transport error. This must not masquerade as an explicit
	// host exit; the desktop should retain its same-run reconnect path.
	select {
	case err := <-host.Errors():
		t.Logf("ordinary blackhole actual error: %T %v", err, err)
		if err == nil || IsHostShutdown(err) {
			t.Fatal("ordinary blackhole reported explicit host shutdown", err)
		}
	case <-ctx.Done():
		t.Fatal("blackholed client did not report disconnect", ctx.Err())
	}
	halt()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("client input caller did not exit after connection close")
	}
}
