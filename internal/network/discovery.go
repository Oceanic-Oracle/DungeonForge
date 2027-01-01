package network

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dungeonforge/internal/protocol"
	"golang.org/x/net/ipv4"
)

// A small fixed set of game discovery ports allows several client-hosted or
// dedicated servers on the same PC. We only send these protocol-specific
// queries to local link broadcasts, a TTL=1 multicast group, and loopback.
// Never enumerate arbitrary peer/IP addresses or probe other services.
const (
	DiscoveryFirstPort = 7778
	DiscoverySlots     = 8
	discoveryInterval  = 2 * time.Second
	discoveryWindow    = 650 * time.Millisecond
	discoveryTTL       = 7 * time.Second
	discoveryLimit     = 64
	discoveryMagic     = "DFLAN001"
	discoveryQuery     = 1
	discoveryReply     = 2
	querySize          = 27 // magic + version + kind + per-query nonce
	replySize          = 45 // query prefix + game port + server identity
)

var discoveryGroup = net.IPv4(239, 255, 77, 77)

type discoveryID [16]byte

func (id discoveryID) String() string {
	if id == (discoveryID{}) {
		return ""
	}
	return hex.EncodeToString(id[:])
}

func defaultDiscoveryPorts() []int {
	ports := make([]int, 0, DiscoverySlots)
	for i := 0; i < DiscoverySlots; i++ {
		ports = append(ports, DiscoveryFirstPort+i)
	}
	return ports
}

func encodeDiscovery(kind byte, nonce discoveryID, port int, id discoveryID) []byte {
	size := querySize
	if kind == discoveryReply {
		size = replySize
	}
	b := make([]byte, size)
	copy(b, discoveryMagic)
	binary.BigEndian.PutUint16(b[8:10], uint16(protocol.Version))
	b[10] = kind
	copy(b[11:27], nonce[:])
	if kind == discoveryReply {
		binary.BigEndian.PutUint16(b[27:29], uint16(port))
		copy(b[29:45], id[:])
	}
	return b
}

func decodeDiscovery(b []byte, kind byte) (nonce discoveryID, port int, id discoveryID, ok bool) {
	size := querySize
	if kind == discoveryReply {
		size = replySize
	}
	if len(b) != size || string(b[:8]) != discoveryMagic || binary.BigEndian.Uint16(b[8:10]) != uint16(protocol.Version) || b[10] != kind {
		return
	}
	copy(nonce[:], b[11:27])
	if nonce == (discoveryID{}) {
		return
	}
	if kind == discoveryReply {
		port = int(binary.BigEndian.Uint16(b[27:29]))
		copy(id[:], b[29:45])
		if port < 1 || id == (discoveryID{}) {
			return
		}
	}
	return nonce, port, id, true
}

// One local IPv4 link/address. A /31 or /32 link has no usable directed
// broadcast; multicast and limited broadcast are still available if the
// adapter supplies them. A default /0 route is never a discovery target.
type discoveryLink struct {
	iface     net.Interface
	ip        net.IP
	subnet    net.IPNet
	broadcast net.IP
}

func directedBroadcast(ip net.IP, mask net.IPMask) net.IP {
	v := ip.To4()
	ones, bits := mask.Size()
	if v == nil || bits != 32 || ones <= 0 || ones >= 31 {
		return nil
	}
	out := make(net.IP, net.IPv4len)
	for i := range out {
		out[i] = v[i] | ^mask[i]
	}
	return out
}

// Permit only private/link-local LAN addresses and an actual active Radmin
// virtual link (Radmin uses 26/8 addresses). No public Internet interface
// is probed, and even the VPN's large subnet is never enumerated.
func eligibleDiscoveryIP(ip net.IP) bool {
	v := ip.To4()
	return v != nil && !v.IsLoopback() && (v.IsPrivate() || v.IsLinkLocalUnicast() || v[0] == 26)
}

func discoveryLinks() []discoveryLink {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var links []discoveryLink
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			ones, bits := ipnet.Mask.Size()
			if !eligibleDiscoveryIP(ip) || bits != 32 || ones <= 0 {
				continue
			}
			links = append(links, discoveryLink{iface: iface, ip: append(net.IP(nil), ip...), subnet: net.IPNet{IP: ip.Mask(ipnet.Mask), Mask: append(net.IPMask(nil), ipnet.Mask...)}, broadcast: directedBroadcast(ip, ipnet.Mask)})
		}
	}
	// Keep the game probe bounded even on a machine with many virtual
	// switches; the intended Radmin adapter is always considered first.
	sort.SliceStable(links, func(i, j int) bool {
		a, b := links[i].ip[0] == 26, links[j].ip[0] == 26
		if a != b {
			return a
		}
		return links[i].iface.Index < links[j].iface.Index
	})
	if len(links) > 32 {
		links = links[:32]
	}
	return links
}

func localDiscoverySource(ip net.IP, links []discoveryLink) bool {
	ip = ip.To4()
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if !eligibleDiscoveryIP(ip) {
		return false
	}
	for _, link := range links {
		ones, _ := link.subnet.Mask.Size()
		if link.subnet.Contains(ip) && !ip.Equal(link.broadcast) && (ones >= 31 || !ip.Equal(link.subnet.IP)) {
			return true
		}
		// Radmin's point-to-point adapters may report /32 routes. A source
		// actually received through the local VPN can use its network's 26/8
		// address; the query remains link multicast/broadcast, never unicast
		// enumeration of that range.
		if link.ip.To4() != nil && link.ip.To4()[0] == 26 && ip[0] == 26 {
			return true
		}
		// With a host-only /32 mask, the adapter's own address is still
		// a legitimate local process. We never infer a wider subnet.
		if ip.Equal(link.ip) {
			return true
		}
	}
	return false
}

// A responder publishes only an observed endpoint. No lobby names, player
// data, arbitrary addresses, or large payloads are sent via UDP; the client
// must use the existing versioned QUIC lobby protocol to read actual rooms.
type discoveryResponder struct {
	conn   *net.UDPConn
	done   chan struct{}
	once   sync.Once
	gameIP net.IP // specific game bind, nil for wildcard
}

func startDiscoveryResponder(bind net.IP, ports []int, gamePort int, id discoveryID, links func() []discoveryLink, specificGameIP ...net.IP) (*discoveryResponder, error) {
	if gamePort < 1 || gamePort > 65535 || id == (discoveryID{}) {
		return nil, errors.New("invalid discovery endpoint")
	}
	var conn *net.UDPConn
	var err error
	for _, port := range ports {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: bind, Port: port})
		if err == nil {
			break
		}
	}
	if conn == nil {
		if err == nil {
			err = errors.New("no discovery ports")
		}
		return nil, err
	}
	r := &discoveryResponder{conn: conn, done: make(chan struct{})}
	if len(specificGameIP) > 0 {
		r.gameIP = specificGameIP[0].To4()
	}
	go r.serve(gamePort, id, links)
	return r, nil
}

func (r *discoveryResponder) Close() {
	if r == nil {
		return
	}
	r.once.Do(func() { _ = r.conn.Close() })
	<-r.done
}

func (r *discoveryResponder) serve(gamePort int, id discoveryID, links func() []discoveryLink) {
	defer close(r.done)
	pc := ipv4.NewPacketConn(r.conn)
	joined := map[int]bool{}
	var current []discoveryLink
	refresh := func() {
		current = links()
		available := map[int]bool{}
		for _, link := range current {
			if link.iface.Flags&net.FlagMulticast == 0 {
				continue
			}
			available[link.iface.Index] = true
			if !joined[link.iface.Index] {
				if err := pc.JoinGroup(&link.iface, &net.UDPAddr{IP: discoveryGroup}); err == nil {
					joined[link.iface.Index] = true
				}
			}
		}
		for index := range joined {
			if !available[index] {
				if iface, err := net.InterfaceByIndex(index); err == nil {
					_ = pc.LeaveGroup(iface, &net.UDPAddr{IP: discoveryGroup})
				}
				delete(joined, index)
			}
		}
	}
	refresh()
	lastRefresh := time.Now()
	lastReply := map[string]time.Time{}
	buffer := make([]byte, 128)
	for {
		if time.Since(lastRefresh) > 3*time.Second {
			refresh()
			lastRefresh = time.Now()
		}
		_ = r.conn.SetReadDeadline(time.Now().Add(time.Second))
		n, src, err := r.conn.ReadFromUDP(buffer)
		if err != nil {
			if e, ok := err.(net.Error); ok && e.Timeout() {
				continue
			}
			return
		}
		nonce, _, _, ok := decodeDiscovery(buffer[:n], discoveryQuery)
		if !ok || src.Port == 0 || !localDiscoverySource(src.IP, current) || r.gameIP != nil && src.IP.IsLoopback() {
			continue
		}
		now := time.Now()
		// Several independent client browsers may share a PC. Suppress
		// duplicate copies from one query socket, not every local browser
		// just because they have the same source IP.
		key := src.String()
		if last, ok := lastReply[key]; ok && now.Sub(last) < 180*time.Millisecond {
			continue
		}
		// Bound memory and query amplification, including malformed/flooded
		// LAN inputs. A reply is only 45 bytes to a valid 27-byte protocol query.
		if len(lastReply) >= 256 {
			for ip, stamp := range lastReply {
				if now.Sub(stamp) > time.Second {
					delete(lastReply, ip)
				}
			}
			if len(lastReply) >= 256 {
				continue
			}
		}
		lastReply[key] = now
		answer := encodeDiscovery(discoveryReply, nonce, gamePort, id)
		if r.gameIP != nil {
			// Specific IPv4 dedicated binds still receive broadcasts through
			// the wildcard discovery socket. Prefer the actual game address
			// on systems supporting per-packet source selection; other systems
			// use the routing interface for this directly connected subnet.
			if _, err := pc.WriteTo(answer, &ipv4.ControlMessage{Src: r.gameIP}, src); err == nil {
				continue
			}
		}
		_, _ = r.conn.WriteToUDP(answer, src)
	}
}

type discoveredEndpoint struct {
	id, address string
	seen        time.Time
}

// Discovery maintains a short-lived endpoint cache on a background goroutine.
// It is safe to query from a UI worker while interfaces join/leave a VPN.
type Discovery struct {
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	mu        sync.RWMutex
	endpoints map[string]discoveredEndpoint // identity + observed endpoint
	ports     []int
	links     func() []discoveryLink
}

func StartDiscovery(ctx context.Context) (*Discovery, error) {
	return startDiscovery(ctx, defaultDiscoveryPorts(), discoveryLinks), nil
}

func startDiscovery(ctx context.Context, ports []int, links func() []discoveryLink) *Discovery {
	ctx, cancel := context.WithCancel(ctx)
	d := &Discovery{ctx: ctx, cancel: cancel, done: make(chan struct{}), endpoints: map[string]discoveredEndpoint{}, ports: append([]int(nil), ports...), links: links}
	go d.run()
	return d
}

func (d *Discovery) Close() {
	if d == nil {
		return
	}
	d.cancel()
	<-d.done
}

func (d *Discovery) run() {
	defer close(d.done)
	for {
		if d.ctx.Err() != nil {
			return
		}
		d.probe()
		timer := time.NewTimer(discoveryInterval)
		select {
		case <-d.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (d *Discovery) probe() {
	links := d.links()
	// Always include same-PC hosts; source-bound sockets send each active
	// interface's actual directed broadcast, with limited broadcast and
	// link-local multicast as complementary paths on virtual adapters.
	var wg sync.WaitGroup
	launch := func(ip net.IP, iface *net.Interface, broadcast net.IP) {
		wg.Add(1)
		go func() { defer wg.Done(); d.probeLink(ip, iface, broadcast, links) }()
	}
	launch(net.IPv4(127, 0, 0, 1), nil, nil)
	for i := range links {
		link := links[i]
		launch(link.ip, &link.iface, link.broadcast)
	}
	wg.Wait()
	d.mu.Lock()
	now := time.Now()
	for k, e := range d.endpoints {
		if now.Sub(e.seen) > discoveryTTL {
			delete(d.endpoints, k)
		}
	}
	d.mu.Unlock()
}

func (d *Discovery) probeLink(ip net.IP, iface *net.Interface, broadcast net.IP, links []discoveryLink) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		return
	}
	defer conn.Close()
	stop := context.AfterFunc(d.ctx, func() { _ = conn.Close() })
	defer stop()
	var nonce discoveryID
	if _, err = rand.Read(nonce[:]); err != nil {
		return
	}
	query := encodeDiscovery(discoveryQuery, nonce, 0, discoveryID{})
	var destinations []net.IP
	if iface == nil {
		destinations = []net.IP{net.IPv4(127, 0, 0, 1)}
	} else {
		if broadcast != nil {
			destinations = append(destinations, broadcast)
		}
		destinations = append(destinations, net.IPv4bcast)
		if iface.Flags&net.FlagMulticast != 0 {
			pc := ipv4.NewPacketConn(conn)
			if pc.SetMulticastInterface(iface) == nil && pc.SetMulticastTTL(1) == nil {
				destinations = append(destinations, discoveryGroup)
			}
		}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(150 * time.Millisecond))
	for _, dest := range destinations {
		for _, port := range d.ports {
			if port > 0 {
				_, _ = conn.WriteToUDP(query, &net.UDPAddr{IP: dest, Port: port})
			}
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(discoveryWindow))
	buffer := make([]byte, 128)
	for {
		n, src, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		got, port, id, ok := decodeDiscovery(buffer[:n], discoveryReply)
		if !ok || got != nonce || !localDiscoverySource(src.IP, links) {
			continue
		}
		validPort := false
		for _, p := range d.ports {
			if src.Port == p {
				validPort = true
				break
			}
		}
		if !validPort {
			continue
		}
		endpoint := net.JoinHostPort(src.IP.To4().String(), strconv.Itoa(port))
		d.record(id.String(), endpoint)
	}
}

func (d *Discovery) record(id, address string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	key := id + "@" + address
	if _, ok := d.endpoints[key]; !ok && len(d.endpoints) >= discoveryLimit {
		var oldest string
		var stamp time.Time
		for k, e := range d.endpoints {
			if oldest == "" || e.seen.Before(stamp) {
				oldest, stamp = k, e.seen
			}
		}
		delete(d.endpoints, oldest)
	}
	d.endpoints[key] = discoveredEndpoint{id: id, address: address, seen: time.Now()}
}

type discoveryTask struct {
	id        string
	endpoints []string
}

func (d *Discovery) tasks(primary ...string) []discoveryTask {
	var tasks []discoveryTask
	explicit := map[string]bool{}
	for _, raw := range primary {
		if raw == "" {
			continue
		}
		address, err := NormalizeAddress(raw)
		if err != nil || explicit[address] {
			continue
		}
		explicit[address] = true
		tasks = append(tasks, discoveryTask{endpoints: []string{address}})
	}
	if d == nil {
		return tasks
	}
	d.mu.RLock()
	now := time.Now()
	groups := map[string][]discoveredEndpoint{}
	for _, e := range d.endpoints {
		if now.Sub(e.seen) <= discoveryTTL && !explicit[e.address] {
			groups[e.id] = append(groups[e.id], e)
		}
	}
	d.mu.RUnlock()
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		group := groups[id]
		sort.Slice(group, func(i, j int) bool {
			// Prefer same-PC when present, then freshly heard stable endpoints.
			a, b := strings.HasPrefix(group[i].address, "127."), strings.HasPrefix(group[j].address, "127.")
			if a != b {
				return a
			}
			if !group[i].seen.Equal(group[j].seen) {
				return group[i].seen.After(group[j].seen)
			}
			return group[i].address < group[j].address
		})
		task := discoveryTask{id: id}
		for _, e := range group {
			task.endpoints = append(task.endpoints, e.address)
		}
		tasks = append(tasks, task)
	}
	return tasks
}

// NormalizeAddress accepts a manually entered host/IP (default game port),
// or a full host:port, without searching beyond the user's single endpoint.
func NormalizeAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n/\\") {
		return "", errors.New("enter a server IP or host:port")
	}
	if ip := net.ParseIP(strings.Trim(raw, "[]")); ip != nil {
		return net.JoinHostPort(ip.String(), "7777"), nil
	}
	if !strings.Contains(raw, ":") {
		return net.JoinHostPort(raw, "7777"), nil
	}
	host, port, err := net.SplitHostPort(raw)
	if err != nil || host == "" {
		return "", errors.New("invalid server address")
	}
	n, e := strconv.Atoi(port)
	if e != nil || n < 1 || n > 65535 {
		return "", errors.New("invalid server port")
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

// Lobbies retrieves actual, current QUIC lobby lists in a cancellable
// background worker. The UDP responses are NOT lobby data. Verify any
// discovered identity against the serving endpoint and deduplicate by
// logical server + lobby ID, preferring explicit/local addresses. Failed
// hosts never contribute stale or invented results. Only public pre-start
// co-op lobbies are advertised, including full rooms for a disabled row; solo/training and already-started runs
// retain their existing private/direct reconnect path.
func (d *Discovery) Lobbies(ctx context.Context, _ string, primary ...string) ([]protocol.LobbyInfo, error) {
	rooms, err, _ := d.lobbies(ctx, "", primary...)
	return rooms, err
}

// BrowserLobbies also reports the outcome of the user's explicitly searched
// address. It uses the same deduplicated tasks (no extra connection) and
// keeps the successful room rows even if that separate manual target fails.
func (d *Discovery) BrowserLobbies(ctx context.Context, primary, manual string) (rooms []protocol.LobbyInfo, searchErr, manualErr error) {
	return d.lobbies(ctx, manual, primary, manual)
}

func (d *Discovery) lobbies(ctx context.Context, manual string, primary ...string) ([]protocol.LobbyInfo, error, error) {
	var manualAddress string
	var manualErr error
	if strings.TrimSpace(manual) != "" {
		manualAddress, manualErr = NormalizeAddress(manual)
	}
	tasks := d.tasks(primary...)
	if len(tasks) == 0 {
		return nil, nil, manualErr
	}
	type result struct {
		rooms []protocol.LobbyInfo
		err   error
	}
	results := make([]result, len(tasks))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, task := range tasks {
		wg.Add(1)
		go func(i int, task discoveryTask) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i].err = ctx.Err()
				return
			}
			for _, address := range task.endpoints {
				aCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
				lobby, err := Dial(aCtx, address)
				if err != nil {
					cancel()
					results[i].err = err
					continue
				}
				// Public room discovery needs no player name or private rejoin query.
				reply, err := lobby.Request(aCtx, protocol.MessageList, "", protocol.LobbyInfo{}, "")
				lobby.Close()
				cancel()
				if err != nil || reply.Kind != protocol.MessageLobbies || reply.Settings.ServerID == "" || (task.id != "" && reply.Settings.ServerID != task.id) {
					if err == nil {
						err = errors.New("discovery server identity mismatch")
					}
					results[i].err = err
					continue
				}
				for _, room := range reply.Lobbies {
					if room.ID != 0 && !room.Training && !room.Started && room.Limit >= 2 && room.Limit <= protocol.MaxParty && room.Count >= 1 && room.Count <= room.Limit {
						results[i].rooms = append(results[i].rooms, room)
					}
				}
				results[i].err = nil
				return
			}
		}(i, task)
	}
	wg.Wait()
	var rooms []protocol.LobbyInfo
	seen := map[string]bool{}
	success := false
	var failure error
	for i, res := range results {
		task := tasks[i]
		if manualAddress != "" && task.id == "" && len(task.endpoints) == 1 && task.endpoints[0] == manualAddress {
			manualErr = res.err
		}
		if res.err != nil {
			failure = res.err
			continue
		}
		success = true
		for _, room := range res.rooms {
			key := fmt.Sprintf("%s/%d", room.ServerID, room.ID)
			if !seen[key] {
				seen[key] = true
				rooms = append(rooms, room)
			}
		}
	}
	sort.SliceStable(rooms, func(i, j int) bool {
		if rooms[i].Host != rooms[j].Host {
			return rooms[i].Host < rooms[j].Host
		}
		if rooms[i].ServerID != rooms[j].ServerID {
			return rooms[i].ServerID < rooms[j].ServerID
		}
		return rooms[i].ID < rooms[j].ID
	})
	if !success {
		return nil, failure, manualErr
	}
	return rooms, nil, manualErr
}
