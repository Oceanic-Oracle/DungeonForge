package network

import (
	"context"
	"crypto/sha256"
	"dungeonforge/internal/dungeon"
	"errors"
	"fmt"
	"sync"
	"time"

	"dungeonforge/internal/protocol"
	"github.com/quic-go/quic-go"
)

type Client struct {
	Run           protocol.Welcome
	Map           *dungeon.Dungeon
	conn          quic.Connection
	stream        quic.Stream
	playerID      protocol.EntityID
	outgoing      chan protocol.Message
	snapshots     chan protocol.Snapshot
	events        chan protocol.Event
	errors        chan error
	done          chan struct{}
	cancel        context.CancelFunc
	assembler     protocol.SnapshotAssembler
	snapshotMu    sync.Mutex
	snapshotSeen  bool
	snapshotTick  uint64
	snapshotEpoch uint64
	closeOnce     sync.Once
}

func Connect(ctx context.Context, address, name string, class protocol.ClassID) (*Client, error) {
	lobby, err := Dial(ctx, address)
	if err != nil {
		return nil, err
	}
	client, err := lobby.Join(ctx, name, class)
	if err != nil {
		lobby.Close()
	}
	return client, err
}

// Lobby holds the live transport until the player chooses a class.
type Lobby struct {
	conn        quic.Connection
	stream      quic.Stream
	current     protocol.EntityID
	address     string
	expectedRun uint64
}

func (l *Lobby) Done() <-chan struct{} { return l.conn.Context().Done() }
func (l *Lobby) Close()                { _ = l.conn.CloseWithError(0, "left lobby") }

// Address is the actual peer endpoint, not an untrusted lobby payload.
func (l *Lobby) Address() string { return l.address }

func Dial(ctx context.Context, address string) (*Lobby, error) {
	connection, err := quic.DialAddr(ctx, address, clientTLSConfig(), &quic.Config{MaxIdleTimeout: 15 * time.Second, KeepAlivePeriod: 5 * time.Second, EnableDatagrams: true})
	if err != nil {
		return nil, fmt.Errorf("QUIC connect: %w", err)
	}
	stream, err := connection.OpenStreamSync(ctx)
	if err != nil {
		_ = connection.CloseWithError(1, "stream failed")
		return nil, err
	}
	return &Lobby{conn: connection, stream: stream, address: connection.RemoteAddr().String()}, nil
}

// Request and Join run serially on one reliable stream. Rejections leave it usable.
func (l *Lobby) Request(ctx context.Context, kind protocol.MessageKind, name string, info protocol.LobbyInfo, class protocol.ClassID) (protocol.Message, error) {
	if kind == protocol.MessageEnter && info.ServerID != "" {
		// A manually selected browser row identifies a particular server
		// instance, not merely an address and a locally reused lobby number.
		// Verify the real identity on this same established transport before
		// asking to reserve a slot. A freshly selected row (or a deliberate
		// direct request without an identity) still enters normally.
		current, err := l.request(ctx, protocol.MessageList, "", protocol.LobbyInfo{}, "", 0)
		if err != nil {
			return current, err
		}
		if current.Kind != protocol.MessageLobbies || current.Settings.ServerID != info.ServerID {
			return protocol.Message{}, errors.New("Lobby unavailable")
		}
	}
	reply, err := l.request(ctx, kind, name, info, class, 0)
	if err == nil && (kind == protocol.MessageCreate || kind == protocol.MessageEnter || kind == protocol.MessageLeave) {
		l.expectedRun = 0
	}
	return reply, err
}

// Reenter reserves only the specific previous run, even if its lobby number
// has since been reused. Request(MessageEnter) deliberately has no such
// condition when the player chooses a fresh lobby.
func (l *Lobby) Reenter(ctx context.Context, name string, info protocol.LobbyInfo, runID uint64) (protocol.Message, error) {
	if runID == 0 || info.ID == 0 {
		return protocol.Message{}, errors.New("Lobby unavailable")
	}
	reply, err := l.request(ctx, protocol.MessageEnter, name, info, "", runID)
	if err == nil {
		l.expectedRun = runID
	}
	return reply, classifyReenterError(reply, err, runID)
}

func (l *Lobby) request(ctx context.Context, kind protocol.MessageKind, name string, info protocol.LobbyInfo, class protocol.ClassID, expectedRun uint64) (protocol.Message, error) {
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = l.stream.SetDeadline(deadline)
	defer l.stream.SetDeadline(time.Time{})
	// Endpoint/identity are client-side labels of verified transport; they
	// must not influence the server's admission decision.
	info.Endpoint, info.ServerID = "", ""
	req := protocol.Message{Kind: kind, Lobby: info, RunID: expectedRun, Hello: &protocol.Hello{Protocol: protocol.Version, Name: name, Class: string(class)}}
	if err := protocol.WriteMessage(l.stream, req); err != nil {
		l.Close()
		return protocol.Message{}, err
	}
	reply, err := protocol.ReadMessage(l.stream)
	if err != nil {
		l.Close()
		return protocol.Message{}, err
	}
	if reply.Kind == protocol.MessageError {
		return reply, errors.New(reply.Error)
	}
	if reply.Kind == protocol.MessageLobbies {
		l.current = reply.Lobby.ID
		if reply.Lobby.ID != 0 {
			reply.Lobby.Endpoint, reply.Lobby.ServerID = l.Address(), reply.Settings.ServerID
		}
		for i := range reply.Lobbies {
			reply.Lobbies[i].Endpoint, reply.Lobbies[i].ServerID = l.Address(), reply.Settings.ServerID
		}
	}
	return reply, nil
}

func (l *Lobby) Join(ctx context.Context, name string, class protocol.ClassID) (*Client, error) {
	var view *dungeon.Dungeon
	c, err := l.JoinWithInstaller(ctx, name, class, func(_ context.Context, _ protocol.Welcome, d *dungeon.Dungeon) error { view = d; return nil })
	if err == nil {
		c.Map = view
	}
	return c, err
}

type Installer func(context.Context, protocol.Welcome, *dungeon.Dungeon) error

func (l *Lobby) JoinWithInstaller(ctx context.Context, name string, class protocol.ClassID, install Installer) (*Client, error) {
	stop := context.AfterFunc(ctx, l.Close)
	defer stop()
	// Direct callers without a menu use the first available party.
	if l.current == 0 {
		list, err := l.Request(ctx, protocol.MessageList, name, protocol.LobbyInfo{}, "")
		if err != nil {
			return nil, err
		}
		kind, info := protocol.MessageCreate, protocol.LobbyInfo{Limit: protocol.MaxParty}
		for _, room := range list.Lobbies {
			if room.Count < room.Limit {
				kind, info = protocol.MessageEnter, protocol.LobbyInfo{ID: room.ID}
				break
			}
		}
		if _, err = l.Request(ctx, kind, name, info, ""); err != nil {
			return nil, err
		}
	}
	connection, stream := l.conn, l.stream
	message, err := l.Request(ctx, protocol.MessageHello, name, protocol.LobbyInfo{}, class)
	if err != nil {
		return nil, err
	}
	if message.Kind != protocol.MessageWelcome || message.Welcome == nil {
		_ = connection.CloseWithError(5, "invalid welcome")
		return nil, errors.New("server sent invalid welcome")
	}
	meta := *message.Welcome
	success := false
	defer func() {
		if !success {
			l.Close()
		}
	}()
	// Older servers may ignore RunID in Enter. Do not install their map,
	// send Ready, or attach a hero if Welcome is not the previous run.
	if l.expectedRun != 0 && meta.RunID != l.expectedRun {
		return nil, errors.New("Lobby unavailable")
	}
	if meta.Schema != dungeon.SchemaVersion || meta.RunID == 0 || meta.Seed == 0 || meta.Generator < 1 || meta.Attempt < 0 || meta.Attempt > 15 || install == nil {
		return nil, errors.New("unsupported dungeon description")
	}
	deadline := time.Now().Add(15 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = stream.SetDeadline(deadline)
	defer stream.SetDeadline(time.Time{})
	for attempt := 0; ; attempt++ {
		frame, err := protocol.ReadMessage(stream)
		if err != nil {
			return nil, err
		}
		if frame.Kind != protocol.MessageMap || frame.RunID != meta.RunID {
			return nil, errors.New("unexpected map or run")
		}
		hash := sha256.Sum256(frame.Map)
		if hash == meta.MapHash {
			d, err := dungeon.DecodeMap(frame.Map)
			if err != nil {
				return nil, fmt.Errorf("invalid map: %w", err)
			}
			if err = install(ctx, meta, d); err != nil {
				return nil, err
			}
		} else if attempt == 1 {
			return nil, errors.New("map hash mismatch after retry")
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if err = protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageReady, RunID: meta.RunID, MapHash: hash}); err != nil {
			return nil, err
		}
		if hash == meta.MapHash {
			break
		}
	}
	initial, err := protocol.ReadMessage(stream)
	if err != nil {
		return nil, err
	}
	if initial.Kind != protocol.MessageSnapshot || initial.Snapshot == nil || initial.Snapshot.RunID != meta.RunID {
		return nil, fmt.Errorf("missing initial snapshot: %s", initial.Error)
	}
	if !stop() {
		return nil, ctx.Err()
	}
	success = true
	ctx, cancel := context.WithCancel(context.Background())
	client := &Client{Run: meta, conn: connection, stream: stream, playerID: message.Welcome.PlayerID, outgoing: make(chan protocol.Message, 64), snapshots: make(chan protocol.Snapshot, 4), events: make(chan protocol.Event, 64), errors: make(chan error, 1), done: make(chan struct{}), cancel: cancel}
	client.offerSnapshot(*initial.Snapshot)
	go client.writer()
	go client.reliableReader()
	go client.datagramReader(ctx)
	return client, nil
}

func (c *Client) PlayerID() protocol.EntityID         { return c.playerID }
func (c *Client) Snapshots() <-chan protocol.Snapshot { return c.snapshots }
func (c *Client) Events() <-chan protocol.Event       { return c.events }
func (c *Client) Errors() <-chan error                { return c.errors }
func (c *Client) Done() <-chan struct{}               { return c.done }

func (c *Client) SendInput(input protocol.Input) error {
	data, err := protocol.EncodeDatagram(protocol.Datagram{RunID: c.Run.RunID, Input: &input})
	if err != nil {
		return err
	}
	return c.conn.SendDatagram(data)
}
func (c *Client) SendAction(action protocol.Action) error {
	// Do not report a queued action on an already closed client just
	// because there happens to be room in its outgoing channel.
	select {
	case <-c.done:
		return errors.New("connection closed")
	default:
	}
	select {
	case c.outgoing <- protocol.Message{RunID: c.Run.RunID, Kind: protocol.MessageAction, Action: &action}:
		return nil
	case <-c.done:
		return errors.New("connection closed")
	default:
		return errors.New("action queue is full")
	}
}

func (c *Client) writer() {
	for {
		select {
		case message := <-c.outgoing:
			if err := protocol.WriteMessage(c.stream, message); err != nil {
				c.fail(err)
				return
			}
		case <-c.done:
			return
		}
	}
}
func (c *Client) reliableReader() {
	for {
		message, err := protocol.ReadMessage(c.stream)
		if err != nil {
			c.fail(err)
			return
		}
		switch message.Kind {
		case protocol.MessageSnapshot:
			if message.Snapshot != nil {
				c.offerSnapshot(*message.Snapshot)
			}
		case protocol.MessageEvent:
			if message.RunID == c.Run.RunID && message.Event != nil {
				select {
				case c.events <- *message.Event:
				case <-c.done:
					return
				}
			}
		case protocol.MessageError:
			c.fail(errors.New(message.Error))
			return
		}
	}
}
func (c *Client) datagramReader(ctx context.Context) {
	for {
		data, err := c.conn.ReceiveDatagram(ctx)
		if err != nil {
			c.fail(err)
			return
		}
		datagram, err := protocol.DecodeDatagram(data)
		if err != nil {
			continue
		}
		if datagram.Snapshot != nil {
			c.offerSnapshot(*datagram.Snapshot)
		}
		if datagram.Fragment != nil && datagram.Fragment.RunID == c.Run.RunID {
			snapshot, complete, assemblyErr := c.assembler.Push(*datagram.Fragment)
			if assemblyErr == nil && complete {
				c.offerSnapshot(*snapshot)
			}
		}
	}
}
func (c *Client) offerSnapshot(snapshot protocol.Snapshot) {
	if snapshot.RunID != c.Run.RunID {
		return
	}
	// A reliable fallback can arrive after newer datagrams (or vice
	// versa). Serialize both producers so stale frames cannot fill the
	// bounded queue, evict fresher state, or revive a prior training
	// epoch. A new epoch is meaningful even at the same tick.
	c.snapshotMu.Lock()
	defer c.snapshotMu.Unlock()
	epoch := snapshot.Training.Epoch
	if c.snapshotSeen && (epoch < c.snapshotEpoch || epoch == c.snapshotEpoch && snapshot.Tick <= c.snapshotTick) {
		return
	}
	c.snapshotSeen, c.snapshotEpoch, c.snapshotTick = true, epoch, snapshot.Tick
	select {
	case c.snapshots <- snapshot:
	default:
		select {
		case <-c.snapshots:
		default:
			{
			}
		}
		select {
		case c.snapshots <- snapshot:
		default:
			{
			}
		}
	}
}
func (c *Client) fail(err error) {
	c.closeOnce.Do(func() {
		c.cancel()
		_ = c.conn.CloseWithError(0, "closed")
		close(c.done)
		select {
		case c.errors <- err:
		default:
			{
			}
		}
	})
}
func (c *Client) Close() {
	c.closeOnce.Do(func() { c.cancel(); _ = c.stream.Close(); _ = c.conn.CloseWithError(0, "client closed"); close(c.done) })
}
