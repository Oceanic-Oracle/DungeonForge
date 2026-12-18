package protocol

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"io"
)

const (
	MaxFrameSize    = 4 << 20
	MaxDatagramSize = 1200
)

func WriteMessage(w io.Writer, message Message) error {
	var payload bytes.Buffer
	if err := gob.NewEncoder(&payload).Encode(message); err != nil {
		return err
	}
	if payload.Len() > MaxFrameSize {
		return fmt.Errorf("frame too large: %d", payload.Len())
	}
	if err := binary.Write(w, binary.BigEndian, uint32(payload.Len())); err != nil {
		return err
	}
	_, err := w.Write(payload.Bytes())
	return err
}

func ReadMessage(r io.Reader) (Message, error) {
	var message Message
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return message, err
	}
	if size == 0 || size > MaxFrameSize {
		return message, fmt.Errorf("invalid frame size %d", size)
	}
	if err := gob.NewDecoder(io.LimitReader(r, int64(size))).Decode(&message); err != nil {
		return message, err
	}
	return message, nil
}

func EncodeDatagram(datagram Datagram) ([]byte, error) {
	var raw bytes.Buffer
	// Gob includes type descriptors even for nil fields. Input must fit
	// one QUIC datagram regardless of how large the snapshot schema grows.
	var payload any = datagram
	if datagram.Input != nil && datagram.Snapshot == nil && datagram.Fragment == nil {
		payload = struct {
			RunID uint64
			Input *Input
		}{datagram.RunID, datagram.Input}
	}
	if err := gob.NewEncoder(&raw).Encode(payload); err != nil {
		return nil, err
	}
	var compressed bytes.Buffer
	zw, err := zlib.NewWriterLevel(&compressed, zlib.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err = zw.Write(raw.Bytes()); err != nil {
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return compressed.Bytes(), nil
}

func DecodeDatagram(data []byte) (Datagram, error) {
	var datagram Datagram
	if fragment, ok, err := decodeSnapshotFragment(data); ok {
		datagram.Fragment = fragment
		return datagram, err
	}
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return datagram, err
	}
	defer zr.Close()
	if err = gob.NewDecoder(io.LimitReader(zr, MaxFrameSize)).Decode(&datagram); err != nil {
		return datagram, err
	}
	return datagram, nil
}
