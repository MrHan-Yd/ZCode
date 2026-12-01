package transport

import (
	"bufio"
	"bytes"
	"fmt"

	"zcode-native/internal/contracts"
)

// encodeMessage 复刻 channelClient.sendRequest：header 与 body 各序列化一次。
func encodeMessage(header []any, body any) ([]byte, error) {
	var buf bytes.Buffer
	if err := EncodeValue(&buf, header); err != nil {
		return nil, err
	}
	if err := EncodeValue(&buf, body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decodeMessage 解析两个连续序列化值，并拒绝尾随字节。
func decodeMessage(payload []byte) ([]any, any, error) {
	reader := bufio.NewReader(bytes.NewReader(payload))
	headerValue, err := DecodeValue(reader)
	if err != nil {
		return nil, nil, err
	}
	body, err := DecodeValue(reader)
	if err != nil {
		return nil, nil, err
	}
	if reader.Buffered() != 0 {
		return nil, nil, fmt.Errorf("%w: %d trailing bytes after message", contracts.ErrProtocol, reader.Buffered())
	}
	header, ok := headerValue.([]any)
	if !ok {
		return nil, nil, fmt.Errorf("%w: message header is %T, want array", contracts.ErrProtocol, headerValue)
	}
	return header, body, nil
}

func headerInt(header []any, index int) (int32, error) {
	if index >= len(header) {
		return 0, fmt.Errorf("%w: message header missing index %d", contracts.ErrProtocol, index)
	}
	value, ok := header[index].(int32)
	if !ok {
		return 0, fmt.Errorf("%w: message header[%d] is %T, want int", contracts.ErrProtocol, index, header[index])
	}
	return value, nil
}

func headerString(header []any, index int) (string, error) {
	if index >= len(header) {
		return "", fmt.Errorf("%w: message header missing index %d", contracts.ErrProtocol, index)
	}
	value, ok := header[index].(string)
	if !ok {
		return "", fmt.Errorf("%w: message header[%d] is %T, want string", contracts.ErrProtocol, index, header[index])
	}
	return value, nil
}
