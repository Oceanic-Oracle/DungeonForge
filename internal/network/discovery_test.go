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

// A server can restart at the exact same UDP endpoint, and the next lobby
// number starts from one again. A verified row explicitly selected before
// that restart must not reserve a place in the replacement party.
func TestSelectedRoomRejectsReusedServer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	first, stop := identityServer(t, "127.0.0.1:0", 42)
	original, err := Dial(ctx, first.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	if _, err = original.Request(ctx, protocol.MessageCreate, "Original host", protocol.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	d := &Discovery{endpoints: map[string]discoveredEndpoint{}}
	rows, err := d.Lobbies(ctx, "", first.Addr())
	if err != nil || len(rows) != 1 || rows[0].ServerID != first.discoveryIdentity.String() {
		t.Fatal("original verified row", rows, err)
	}
	selected := rows[0]
	address := first.Addr()
	stop()
	second, _ := identityServer(t, address, 43)
	replacement, err := Dial(ctx, second.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	created, err := replacement.Request(ctx, protocol.MessageCreate, "Replacement host", protocol.LobbyInfo{Limit: 2}, "")
	if err != nil || created.Lobby.ID != selected.ID || created.Lobby.ServerID == selected.ServerID {
		t.Fatal("fixture did not reuse room id with a different server", created, err)
	}
	stale, err := Dial(ctx, selected.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer stale.Close()
	if reply, err := stale.Request(ctx, protocol.MessageEnter, "Visitor", selected, ""); err == nil || err.Error() != "Lobby unavailable" {
		t.Errorf("stale verified row was not rejected before admission: %+v, %v", reply.Lobby, err)
	}
	if current, err := replacement.Request(ctx, protocol.MessageList, "Replacement host", protocol.LobbyInfo{}, ""); err != nil || current.Lobby.Count != 1 {
		t.Fatal("stale row reserved a slot in another party", current.Lobby, err)
	}
	// The same transport is still usable: deliberately refresh/select the
	// real replacement rather than silently accepting it on stale selection.
	rows, err = d.Lobbies(ctx, "", address)
	if err != nil || len(rows) != 1 || rows[0].ServerID != created.Lobby.ServerID {
		t.Fatal("replacement verified row", rows, err)
	}
	if reply, err := stale.Request(ctx, protocol.MessageEnter, "Visitor", rows[0], ""); err != nil || reply.Lobby.Count != 2 || reply.Lobby.ServerID != created.Lobby.ServerID {
		t.Fatal("fresh deliberate selection was blocked", reply.Lobby, err)
	}
	t.Logf("old selected server %s rejected; fresh server %s entered on the same connection", selected.ServerID, created.Lobby.ServerID)
}

func TestSelectedRoomConcurrentFreshAndDirect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, _ := identityServer(t, "127.0.0.1:0", 42)
	host, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	if _, err = host.Request(ctx, protocol.MessageCreate, "Stable host", protocol.LobbyInfo{Limit: 3}, ""); err != nil {
		t.Fatal(err)
	}
	d := &Discovery{endpoints: map[string]discoveredEndpoint{}}
	rows, err := d.Lobbies(ctx, "", s.Addr())
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	selected := rows[0]
	type enterResult struct {
		reply protocol.Message
		err   error
	}
	results := make(chan enterResult, 2)
	peers := make([]*Lobby, 2)
	names := []string{"First browser", "Second browser"}
	for i, name := range names {
		l, err := Dial(ctx, selected.Endpoint)
		if err != nil {
			t.Fatal(err)
		}
		peers[i] = l
		defer l.Close()
		go func(l *Lobby, name string) {
			reply, err := l.Request(ctx, protocol.MessageEnter, name, selected, "")
			results <- enterResult{reply: reply, err: err}
		}(l, name)
	}
	for range peers {
		r := <-results
		if r.err != nil || r.reply.Lobby.ServerID != selected.ServerID || r.reply.Lobby.ID != selected.ID {
			t.Fatal("concurrent stable selected entry rejected", r.reply.Lobby, r.err)
		}
	}
	if current, err := host.Request(ctx, protocol.MessageList, "Stable host", protocol.LobbyInfo{}, ""); err != nil || current.Lobby.Count != 3 {
		t.Fatal("incorrect roster after concurrent verified entry", current.Lobby, err)
	}
	if _, err := peers[0].Request(ctx, protocol.MessageLeave, names[0], protocol.LobbyInfo{}, ""); err != nil {
		t.Fatal(err)
	}
	// An intentional direct request with no selected browser identity retains
	// its old behavior. This is not an implicit auto-rejoin or stale row.
	direct, err := Dial(ctx, selected.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer direct.Close()
	if reply, err := direct.Request(ctx, protocol.MessageEnter, "Direct guest", protocol.LobbyInfo{ID: selected.ID}, ""); err != nil || reply.Lobby.Count != 3 || reply.Lobby.ServerID != selected.ServerID {
		t.Fatal("legacy/direct fresh entry changed", reply.Lobby, err)
	}
}

func TestBrowserLobbiesKeepsManualFeedbackSeparate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	healthy, _ := identityServer(t, "127.0.0.1:0", 42)
	l, err := Dial(ctx, healthy.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err = l.Request(ctx, protocol.MessageCreate, "Healthy primary", protocol.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	// Occupy a local UDP port without serving QUIC. The explicit manual
	// target is valid, but cannot reply to a game connection.
	unavailable, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer unavailable.Close()
	manual := unavailable.LocalAddr().String()
	d := &Discovery{endpoints: map[string]discoveredEndpoint{}}
	rooms, searchErr, manualErr := d.BrowserLobbies(ctx, healthy.Addr(), " "+manual+" ")
	if searchErr != nil || manualErr == nil || len(rooms) != 1 || rooms[0].Host != "Healthy primary" {
		t.Fatal("explicit manual failure masked or healthy room discarded", rooms, searchErr, manualErr)
	}
	t.Logf("healthy rooms=%d, aggregate err=%v, explicit manual err=%v", len(rooms), searchErr, manualErr)
	// Preserve the existing partial-success behavior for old callers.
	if rooms, err := d.Lobbies(ctx, "", healthy.Addr(), manual); err != nil || len(rooms) != 1 {
		t.Fatal("legacy partial discovery changed", rooms, err)
	}
	// A failed opportunistic discovered task cannot be mistaken for the
	// explicitly searched healthy address. Also check that using the same
	// normalized primary/manual endpoint performs one actual connection.
	d.record(discoveryID{99}.String(), manual)
	before := healthy.nextID.Load()
	rooms, searchErr, manualErr = d.BrowserLobbies(ctx, healthy.Addr(), " "+healthy.Addr()+" ")
	if searchErr != nil || manualErr != nil || len(rooms) != 1 || healthy.nextID.Load()-before != 1 {
		t.Fatal("background failure mislabeled or duplicate manual dial", rooms, searchErr, manualErr, healthy.nextID.Load()-before)
	}
	// A reachable explicit server with no public rooms is not an error.
	empty, _ := identityServer(t, "127.0.0.1:0", 43)
	clean := &Discovery{endpoints: map[string]discoveredEndpoint{}}
	rooms, searchErr, manualErr = clean.BrowserLobbies(ctx, healthy.Addr(), empty.Addr())
	if searchErr != nil || manualErr != nil || len(rooms) != 1 || rooms[0].Host != "Healthy primary" {
		t.Fatal("reachable empty manual address labeled unavailable", rooms, searchErr, manualErr)
	}
	rooms, searchErr, manualErr = clean.BrowserLobbies(ctx, healthy.Addr(), "bad host")
	if searchErr != nil || manualErr == nil || len(rooms) != 1 {
		t.Fatal("invalid explicit address lost the healthy result", rooms, searchErr, manualErr)
	}
}

func TestBrowserLobbiesManualIPv6(t *testing.T) {
	probe, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		t.Skip("environment has no IPv6 loopback", err)
	}
	probe.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	primary, _ := identityServer(t, "127.0.0.1:0", 42)
	local, err := Dial(ctx, primary.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	if _, err = local.Request(ctx, protocol.MessageCreate, "IPv4 primary", protocol.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	v6, stopV6 := identityServer(t, "[::1]:0", 43)
	ipv6, err := Dial(ctx, v6.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer ipv6.Close()
	if _, err = ipv6.Request(ctx, protocol.MessageCreate, "IPv6 manual", protocol.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	manual := v6.Addr()
	d := &Discovery{endpoints: map[string]discoveredEndpoint{}}
	rooms, searchErr, manualErr := d.BrowserLobbies(ctx, primary.Addr(), manual)
	if searchErr != nil || manualErr != nil || len(rooms) != 2 {
		t.Fatal("reachable IPv6 manual target failed", rooms, searchErr, manualErr)
	}
	stopV6()
	address, err := net.ResolveUDPAddr("udp6", manual)
	if err != nil {
		t.Fatal(err)
	}
	unavailable, err := net.ListenUDP("udp6", address)
	if err != nil {
		t.Fatal("IPv6 port not released", err)
	}
	defer unavailable.Close()
	rooms, searchErr, manualErr = d.BrowserLobbies(ctx, primary.Addr(), manual)
	if searchErr != nil || manualErr == nil || len(rooms) != 1 || rooms[0].Host != "IPv4 primary" {
		t.Fatal("failed IPv6 manual search lost separate status/healthy row", rooms, searchErr, manualErr)
	}
}
