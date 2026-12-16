package network

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"dungeonforge/internal/protocol"
	"github.com/quic-go/quic-go"
)

type Client struct {
	conn      quic.Connection
	stream    quic.Stream
	playerID  protocol.EntityID
	outgoing  chan protocol.Message
	snapshots chan protocol.Snapshot
	events    chan protocol.Event
	errors    chan error
	done      chan struct{}
	cancel    context.CancelFunc
	assembler protocol.SnapshotAssembler
	closeOnce sync.Once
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
	conn    quic.Connection
	stream  quic.Stream
	current protocol.EntityID
}

func (l *Lobby) Done() <-chan struct{} { return l.conn.Context().Done() }
func (l *Lobby) Close()                { _ = l.conn.CloseWithError(0, "left lobby") }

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
	return &Lobby{conn: connection, stream: stream}, nil
}

// Request and Join run serially on one reliable stream. Rejections leave it usable.
func (l *Lobby) Request(ctx context.Context, kind protocol.MessageKind, name string, info protocol.LobbyInfo, class protocol.ClassID) (protocol.Message, error) {
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = l.stream.SetDeadline(deadline)
	defer l.stream.SetDeadline(time.Time{})
	req := protocol.Message{Kind: kind, Lobby: info, Hello: &protocol.Hello{Protocol: protocol.Version, Name: name, Class: string(class)}}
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
	}
	return reply, nil
}

func (l *Lobby) Join(ctx context.Context, name string, class protocol.ClassID) (*Client, error) {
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
	ctx, cancel := context.WithCancel(context.Background())
	client := &Client{conn: connection, stream: stream, playerID: message.Welcome.PlayerID, outgoing: make(chan protocol.Message, 64), snapshots: make(chan protocol.Snapshot, 4), events: make(chan protocol.Event, 64), errors: make(chan error, 1), done: make(chan struct{}), cancel: cancel}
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
	data, err := protocol.EncodeDatagram(protocol.Datagram{Input: &input})
	if err != nil {
		return err
	}
	return c.conn.SendDatagram(data)
}
func (c *Client) SendAction(action protocol.Action) error {
	select {
	case c.outgoing <- protocol.Message{Kind: protocol.MessageAction, Action: &action}:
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
			if message.Event != nil {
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
		if datagram.Fragment != nil {
			snapshot, complete, assemblyErr := c.assembler.Push(*datagram.Fragment)
			if assemblyErr == nil && complete {
				c.offerSnapshot(*snapshot)
			}
		}
	}
}
func (c *Client) offerSnapshot(snapshot protocol.Snapshot) {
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
