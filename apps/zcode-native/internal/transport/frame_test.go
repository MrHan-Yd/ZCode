package transport

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"zcode-native/internal/contracts"
)

func TestFrameRoundTrip(t *testing.T) {
	payload := []byte{0x04, 0x04, 0x06, 0x64}
	var buf bytes.Buffer
	if err := writeFrame(&buf, payload); err != nil {
		t.Fatalf("write frame: %v", err)
	}
	raw := buf.Bytes()
	if len(raw) != contracts.FrameHeaderSize+len(payload) {
		t.Fatalf("frame length = %d", len(raw))
	}
	if raw[0] != protocolMessageRegular {
		t.Fatalf("frame type = %d, want %d", raw[0], protocolMessageRegular)
	}
	if got := binary.BigEndian.Uint32(raw[9:13]); got != uint32(len(payload)) {
		t.Fatalf("frame length field = %d, want %d", got, len(payload))
	}

	got, err := readFrame(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %v, want %v", got, payload)
	}
}

func TestReadFrameSkipsNonRegular(t *testing.T) {
	var buf bytes.Buffer
	if err := writeRawFrame(&buf, 3, []byte("ack")); err != nil {
		t.Fatalf("write ack frame: %v", err)
	}
	if err := writeFrame(&buf, []byte("regular")); err != nil {
		t.Fatalf("write regular frame: %v", err)
	}

	got, err := readFrame(bufio.NewReader(bytes.NewReader(buf.Bytes())))
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	if string(got) != "regular" {
		t.Fatalf("payload = %q, want regular", got)
	}
}

func TestReadFrameRejectsOversizedLength(t *testing.T) {
	var buf bytes.Buffer
	header := contracts.EncodeFrameHeader(contracts.FrameHeader{
		Type:   protocolMessageRegular,
		Length: contracts.MaxChannelFrameBytes + 1,
	})
	buf.Write(header)

	_, err := readFrame(bufio.NewReader(bytes.NewReader(buf.Bytes())))
	if !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("oversized frame error = %v, want ErrProtocol", err)
	}
}

func writeRawFrame(buf *bytes.Buffer, msgType byte, payload []byte) error {
	buf.Write(contracts.EncodeFrameHeader(contracts.FrameHeader{
		Type:   msgType,
		Length: uint32(len(payload)),
	}))
	buf.Write(payload)
	return nil
}
