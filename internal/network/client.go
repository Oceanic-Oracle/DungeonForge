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
	connection, err := quic.DialAddr(ctx, address, clientTLSConfig(), &quic.Config{MaxIdleTimeout: 15 * time.Second, KeepAlivePeriod: 5 * time.Second, EnableDatagrams: true})
	if err != nil {
		return nil, fmt.Errorf("QUIC connect: %w", err)
	}
	stream, err := connection.OpenStreamSync(ctx)
	if err != nil {
		_ = connection.CloseWithError(1, "stream failed")
		return nil, err
	}
	if err = protocol.WriteMessage(stream, protocol.Message{Kind: protocol.MessageHello, Hello: &protocol.Hello{Protocol: protocol.Version, Name: name, Class: string(class)}}); err != nil {
		_ = connection.CloseWithError(2, "hello failed")
		return nil, err
	}
	_ = stream.SetReadDeadline(time.Now().Add(5 * time.Second))
	message, err := protocol.ReadMessage(stream)
	_ = stream.SetReadDeadline(time.Time{})
	if err != nil {
		_ = connection.CloseWithError(3, "welcome failed")
		return nil, fmt.Errorf("read welcome: %w", err)
	}
	if message.Kind == protocol.MessageError {
		_ = connection.CloseWithError(4, "rejected")
		return nil, errors.New(message.Error)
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
