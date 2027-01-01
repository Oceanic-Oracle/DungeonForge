package protocol

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"io"
	"sync"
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
	// Keep the declared frame boundary visible after gob decodes one value;
	// gob alone can accept a complete value before the declared payload ends.
	limited := &io.LimitedReader{R: r, N: int64(size)}
	payload := bufio.NewReader(limited)
	if err := gob.NewDecoder(payload).Decode(&message); err != nil {
		return message, err
	}
	if remaining := limited.N + int64(payload.Buffered()); remaining != 0 {
		return Message{}, fmt.Errorf("reliable frame has %d unconsumed declared bytes", remaining)
	}
	return message, nil
}

// Compression workspaces are large at BestSpeed. Reuse only the writer's
// private scratch space; each self-contained datagram still uses a fresh
// gob stream and owns its returned compressed bytes.
var datagramWriters sync.Pool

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
	var zw *zlib.Writer
	if cached := datagramWriters.Get(); cached != nil {
		zw = cached.(*zlib.Writer)
		zw.Reset(&compressed)
	} else {
		var err error
		zw, err = zlib.NewWriterLevel(&compressed, zlib.BestSpeed)
		if err != nil {
			return nil, err
		}
	}
	defer func() {
		// Detach the prior datagram's owned output buffer before pooling.
		zw.Reset(io.Discard)
		datagramWriters.Put(zw)
	}()
	if _, err := zw.Write(raw.Bytes()); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return compressed.Bytes(), nil
}

// A pooled reader retains its decompression scratch space, never a
// previously received packet. bytes.Reader implements flate.Reader, so
// Resetting our owned source to nil detaches the input before storage.
type datagramReadWorkspace struct {
	source bytes.Reader
	reader io.ReadCloser
	limit  io.LimitedReader
	gob    bufio.Reader
}

var datagramReaders sync.Pool

func DecodeDatagram(data []byte) (Datagram, error) {
	var datagram Datagram
	if fragment, ok, err := decodeSnapshotFragment(data); ok {
		datagram.Fragment = fragment
		return datagram, err
	}
	var work *datagramReadWorkspace
	if cached := datagramReaders.Get(); cached != nil {
		work = cached.(*datagramReadWorkspace)
	} else {
		work = &datagramReadWorkspace{}
	}
	work.source.Reset(data)
	var err error
	if work.reader == nil {
		work.reader, err = zlib.NewReader(&work.source)
	} else {
		// The standard zlib.NewReader result implements zlib.Resetter.
		err = work.reader.(zlib.Resetter).Reset(&work.source, nil)
	}
	if err != nil {
		work.source.Reset(nil)
		return datagram, err
	}
	// One extra byte lets us distinguish the exact limit from trailing
	// decompressed data. Reuse the buffered reader as well as zlib's scratch.
	work.limit = io.LimitedReader{R: work.reader, N: MaxFrameSize + 1}
	work.gob.Reset(&work.limit)
	err = gob.NewDecoder(&work.gob).Decode(&datagram)
	if err == nil {
		consumed := int64(MaxFrameSize+1) - work.limit.N - int64(work.gob.Buffered())
		if consumed > MaxFrameSize {
			err = fmt.Errorf("datagram payload exceeds frame limit")
		} else if _, endErr := work.gob.ReadByte(); endErr != io.EOF {
			// Reading through EOF is what verifies the zlib checksum. Close
			// alone does not detect truncated or corrupt checksum bytes.
			if endErr == nil {
				err = fmt.Errorf("trailing decompressed datagram data")
			} else {
				err = endErr
			}
		} else if work.source.Len() != 0 {
			err = fmt.Errorf("trailing compressed datagram data")
		}
	}
	closeErr := work.reader.Close()
	work.gob.Reset(nil)
	work.limit = io.LimitedReader{}
	work.source.Reset(nil)
	if err == nil {
		err = closeErr
	}
	// Do not return an invalid or partially failed stream to the pool.
	if err == nil {
		datagramReaders.Put(work)
	} else {
		datagram = Datagram{}
	}
	return datagram, err
}
