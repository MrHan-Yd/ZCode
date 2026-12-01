package transport

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"

	"zcode-native/internal/contracts"
)

// SocketProtocol 的帧：type(1)+id(4 BE)+ack(4 BE)+length(4 BE)+payload。
// 客户端对 zcode-server 只需要 Regular；id/ack 由 SocketProtocol 忽略。

const protocolMessageRegular byte = 1

// writeFrame 写出一帧 Regular。
func writeFrame(w io.Writer, payload []byte) error {
	if len(payload) > contracts.MaxChannelFrameBytes {
		return fmt.Errorf("%w: frame length %d exceeds limit", contracts.ErrProtocol, len(payload))
	}
	header := contracts.EncodeFrameHeader(contracts.FrameHeader{
		Type:   protocolMessageRegular,
		Length: uint32(len(payload)),
	})
	if err := writeAll(w, header); err != nil {
		return err
	}
	return writeAll(w, payload)
}

// readFrame 读取下一帧 Regular；非 Regular 帧消费后丢弃。
func readFrame(r *bufio.Reader) ([]byte, error) {
	for {
		header, err := r.Peek(contracts.FrameHeaderSize)
		if err != nil {
			return nil, fmt.Errorf("%w: read frame header: %v", contracts.ErrTransport, err)
		}
		msgType := header[0]
		length := binary.BigEndian.Uint32(header[9:13])
		if length > contracts.MaxChannelFrameBytes {
			return nil, fmt.Errorf("%w: frame length %d exceeds limit", contracts.ErrProtocol, length)
		}
		frame := make([]byte, contracts.FrameHeaderSize+int(length))
		if _, err := io.ReadFull(r, frame); err != nil {
			return nil, fmt.Errorf("%w: read frame body: %v", contracts.ErrTransport, err)
		}
		if msgType != protocolMessageRegular {
			continue
		}
		payload := make([]byte, length)
		copy(payload, frame[contracts.FrameHeaderSize:])
		return payload, nil
	}
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return fmt.Errorf("%w: write frame: %v", contracts.ErrTransport, err)
		}
		data = data[n:]
	}
	return nil
}
