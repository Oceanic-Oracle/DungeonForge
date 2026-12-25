package network

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	"dungeonforge/internal/protocol"
)

func TestDiscoveryWireAndLocalAdapters(t *testing.T) {
	nonce, id := discoveryID{1, 2, 3}, discoveryID{4, 5, 6}
	q := encodeDiscovery(discoveryQuery, nonce, 0, discoveryID{})
	if got, _, _, ok := decodeDiscovery(q, discoveryQuery); !ok || got != nonce {
		t.Fatal("bad discovery query")
	}
	b := encodeDiscovery(discoveryReply, nonce, 49152, id)
	got, port, key, ok := decodeDiscovery(b, discoveryReply)
	if !ok || got != nonce || port != 49152 || key != id {
		t.Fatal("bad discovery reply")
	}
	for _, bad := range [][]byte{b[:len(b)-1], append(append([]byte(nil), b...), 1), encodeDiscovery(discoveryReply, nonce, 0, id), encodeDiscovery(discoveryReply, nonce, 1, discoveryID{}), encodeDiscovery(discoveryReply, discoveryID{}, 1, id)} {
		if _, _, _, ok := decodeDiscovery(bad, discoveryReply); ok {
			t.Fatal("malformed reply accepted")
		}
	}
	b[9] ^= 1
	if _, _, _, ok := decodeDiscovery(b, discoveryReply); ok {
		t.Fatal("wrong protocol version accepted")
	}
	for _, tc := range []struct {
		ip     string
		prefix int
		want   string
	}{{"192.168.2.33", 24, "192.168.2.255"}, {"26.123.45.6", 8, "26.255.255.255"}, {"169.254.2.9", 16, "169.254.255.255"}, {"10.0.0.1", 32, "<nil>"}, {"10.0.0.1", 0, "<nil>"}} {
		if got := directedBroadcast(net.ParseIP(tc.ip), net.CIDRMask(tc.prefix, 32)).String(); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	for _, ip := range []string{"192.168.1.1", "10.10.4.3", "172.16.4.5", "169.254.3.2", "26.21.15.3"} {
		if !eligibleDiscoveryIP(net.ParseIP(ip)) {
			t.Fatal("local/VPN adapter omitted", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "0.0.0.0", "127.0.0.1", "224.0.0.1"} {
		if eligibleDiscoveryIP(net.ParseIP(ip)) {
			t.Fatal("public/invalid adapter queried", ip)
		}
	}
	link := func(ip string, prefix int) discoveryLink {
		v := net.ParseIP(ip).To4()
		m := net.CIDRMask(prefix, 32)
		return discoveryLink{ip: v, subnet: net.IPNet{IP: v.Mask(m), Mask: m}, broadcast: directedBroadcast(v, m)}
	}
	links := []discoveryLink{link("192.168.4.30", 24), link("26.2.3.4", 32)}
	for _, ip := range []string{"127.0.0.1", "192.168.4.2", "26.99.4.2"} {
		if !localDiscoverySource(net.ParseIP(ip), links) {
			t.Fatal("local source rejected", ip)
		}
	}
	for _, ip := range []string{"192.168.4.255", "192.168.5.2", "8.8.8.8", "255.255.255.255", "0.0.0.0"} {
		if localDiscoverySource(net.ParseIP(ip), links) {
			t.Fatal("nonlocal/invalid source accepted", ip)
		}
	}
	for _, tc := range []struct{ raw, want string }{{"26.1.2.3", "26.1.2.3:7777"}, {" 26.1.2.3:9999 ", "26.1.2.3:9999"}, {"[::1]:7777", "[::1]:7777"}} {
		if got, err := NormalizeAddress(tc.raw); err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
	for _, bad := range []string{"", "1.2.3.4:0", "1.2.3.4:65536", "https://radmin.invalid", "bad host"} {
		if _, err := NormalizeAddress(bad); err == nil {
			t.Fatal("bad endpoint accepted", bad)
		}
	}
}

func TestDiscoveryRealQUICMultipleHosts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	noLinks := func() []discoveryLink { return nil }
	start := func() (*Server, int) {
		t.Helper()
		s := NewServer("127.0.0.1:0", 19)
		s.UseMaze(true)
		if err := s.Listen(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		_, portString, err := net.SplitHostPort(s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		port, err := strconv.Atoi(portString)
		if err != nil {
			t.Fatal(err)
		}
		// Use two OS-assigned *game discovery* ports on loopback. These are
		// actual responder sockets, not synthetic advertised addresses.
		s.discovery, err = startDiscoveryResponder(net.IPv4(127, 0, 0, 1), []int{0}, port, s.discoveryIdentity, noLinks)
		if err != nil {
			t.Fatal(err)
		}
		go func() { _ = s.Serve(ctx) }()
		return s, s.discovery.conn.LocalAddr().(*net.UDPAddr).Port
	}
	a, portA := start()
	b, portB := start()
	if a.discoveryIdentity == b.discoveryIdentity || portA == portB {
		t.Fatal("duplicate host identity")
	}
	create := func(s *Server, name string, info protocol.LobbyInfo) (*Lobby, protocol.LobbyInfo) {
		t.Helper()
		l, err := Dial(ctx, s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		reply, err := l.Request(ctx, protocol.MessageCreate, name, info, "")
		if err != nil {
			t.Fatal(err)
		}
		if reply.Lobby.Endpoint != s.Addr() || reply.Lobby.ServerID != s.discoveryIdentity.String() {
			t.Fatal("unverified endpoint labels", reply.Lobby, s.Addr())
		}
		return l, reply.Lobby
	}
	la, roomA := create(a, "Alpha", protocol.LobbyInfo{Limit: 2})
	_, roomB := create(b, "Beta", protocol.LobbyInfo{Limit: 3})
	_, _ = create(a, "private solo", protocol.LobbyInfo{Limit: 1})
	_, _ = create(b, "private practice", protocol.LobbyInfo{Limit: 1, HasSeed: true, Seed: protocol.TrainingSeed})
	if roomA.ID != roomB.ID {
		t.Fatal("expected local ID collision fixture")
	}
	d := startDiscovery(ctx, []int{portA, portB}, noLinks)
	defer d.Close()
	deadline := time.Now().Add(4 * time.Second)
	for len(d.tasks()) < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if len(d.tasks()) != 2 {
		t.Fatal("wire discovery failed to find both actual servers", d.tasks())
	}
	rooms, err := d.Lobbies(ctx, "not shared", a.Addr(), a.Addr())
	if err != nil || len(rooms) != 2 {
		t.Fatal("missing/double counted joinable public lobbies", rooms, err)
	}
	if rooms[0].ID != rooms[1].ID || rooms[0].ServerID == rooms[1].ServerID || rooms[0].Endpoint == rooms[1].Endpoint {
		t.Fatal("dedup keyed only by local room ID", rooms)
	}
	var selected protocol.LobbyInfo
	for _, room := range rooms {
		if room.Host == "Alpha" {
			selected = room
		}
	}
	if selected.Endpoint != a.Addr() || selected.ID != roomA.ID {
		t.Fatal("wrong actual join endpoint", selected)
	}
	guest, err := Dial(ctx, selected.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer guest.Close()
	reply, err := guest.Request(ctx, protocol.MessageEnter, "Guest", selected, "")
	if err != nil || reply.Lobby.Count != 2 || reply.Lobby.ServerID != roomA.ServerID {
		t.Fatal("joining discovered peer failed", reply, err)
	}
	rooms, err = d.Lobbies(ctx, "not shared", a.Addr())
	if err != nil || len(rooms) != 2 {
		t.Fatal("full room should remain visible but disabled", rooms, err)
	}
	var full bool
	for _, room := range rooms {
		if room.ServerID == roomA.ServerID {
			full = room.Count == room.Limit
		}
	}
	if !full {
		t.Fatal("full room count not accurately published", rooms)
	}
	if _, err = guest.Request(ctx, protocol.MessageLeave, "Guest", protocol.LobbyInfo{}, ""); err != nil {
		t.Fatal(err)
	}
	rooms, err = d.Lobbies(ctx, "not shared", a.Addr())
	if err != nil || len(rooms) != 2 {
		t.Fatal("vacancy not refreshed", rooms, err)
	}
	// Close one host without waiting for UDP TTL. The next actual QUIC
	// refresh must remove the stale room rather than showing cached rows.
	b.Close()
	rooms, err = d.Lobbies(ctx, "not shared", a.Addr())
	if err != nil || len(rooms) != 1 || rooms[0].ServerID != roomA.ServerID {
		t.Fatal("stale host/lobby shown", rooms, err)
	}
	// Read-only refreshes and remote discovery must never create a member.
	current, err := la.Request(ctx, protocol.MessageList, "Alpha", protocol.LobbyInfo{}, "")
	if err != nil || current.Lobby.Count != 1 {
		t.Fatal("discovery changed party membership", current, err)
	}
}

func TestDiscoveryTTLAndIdentityVerification(t *testing.T) {
	// A UDP endpoint with the wrong advertised identity cannot contribute
	// somebody else's actual lobby. Expiration also removes stale endpoints.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := NewServer("127.0.0.1:0", 2)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	go func() { _ = s.Serve(ctx) }()
	l, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err = l.Request(ctx, protocol.MessageCreate, "Actual", protocol.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	d := &Discovery{endpoints: map[string]discoveredEndpoint{}}
	d.record(discoveryID{99}.String(), s.Addr())
	if rooms, err := d.Lobbies(ctx, "ignored"); err == nil || len(rooms) != 0 {
		t.Fatal("mismatched discovery identity accepted", rooms, err)
	}
	d.mu.Lock()
	for key, entry := range d.endpoints {
		entry.seen = time.Now().Add(-discoveryTTL - time.Second)
		d.endpoints[key] = entry
	}
	d.mu.Unlock()
	if len(d.tasks()) != 0 {
		t.Fatal("stale endpoint survived TTL")
	}
	rooms, err := d.Lobbies(ctx, "ignored", s.Addr())
	if err != nil || len(rooms) != 1 || rooms[0].Host != "Actual" {
		t.Fatal("manual direct endpoint fallback failed", rooms, err)
	}
}

// Two browsers on the same PC must both get real responses, even when their
// query datagrams arrive within the responder's duplicate-suppression gap.
func TestDiscoveryConcurrentSameAddressBrowsers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	noLinks := func() []discoveryLink { return nil }
	id := discoveryID{7, 8, 9}
	r, err := startDiscoveryResponder(net.IPv4(127, 0, 0, 1), []int{0}, 7777, id, noLinks)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	port := r.conn.LocalAddr().(*net.UDPAddr).Port
	a := startDiscovery(ctx, []int{port}, noLinks)
	defer a.Close()
	b := startDiscovery(ctx, []int{port}, noLinks)
	defer b.Close()
	deadline := time.Now().Add(1400 * time.Millisecond)
	for time.Now().Before(deadline) {
		if len(a.tasks()) == 1 && len(b.tasks()) == 1 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("same-machine browsers were not both discovered on the first query", a.tasks(), b.tasks())
}
