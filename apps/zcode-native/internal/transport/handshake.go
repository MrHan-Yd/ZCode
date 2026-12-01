package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"zcode-native/internal/contracts"
)

type helloLineResult struct {
	line []byte
	err  error
}

// PerformHandshake 读取 Host 的 zcode-hello 行并写回 zcode-hello-ack。
//
// reader 必须是后续 Channel 读取所用的同一个 bufio.Reader，以保留 ack 之后
// 可能已被缓冲的二进制字节。
func PerformHandshake(
	ctx context.Context,
	reader *bufio.Reader,
	writer io.Writer,
	nativeVersion, clientID string,
) (contracts.HelloMessage, error) {
	resultCh := make(chan helloLineResult, 1)
	go func() {
		line, err := readLine(reader, contracts.MaxHandshakeLineBytes)
		resultCh <- helloLineResult{line: line, err: err}
	}()

	var result helloLineResult
	select {
	case result = <-resultCh:
	case <-ctx.Done():
		return contracts.HelloMessage{}, contextError(ctx)
	}
	if result.err != nil {
		return contracts.HelloMessage{}, result.err
	}

	var hello contracts.HelloMessage
	if err := json.Unmarshal(result.line, &hello); err != nil {
		return contracts.HelloMessage{}, fmt.Errorf("%w: parse hello: %v", contracts.ErrProtocol, err)
	}
	if err := contracts.ValidateHello(hello); err != nil {
		return contracts.HelloMessage{}, err
	}
	if err := contracts.ValidateHandshakeVersions(hello.Version, nativeVersion); err != nil {
		return contracts.HelloMessage{}, err
	}
	if hello.Platform != platformName() || hello.Arch != archName() {
		return contracts.HelloMessage{}, fmt.Errorf(
			"%w: host platform %s/%s does not match native %s/%s",
			contracts.ErrProtocol, hello.Platform, hello.Arch, platformName(), archName(),
		)
	}

	ack := contracts.HelloAckMessage{
		Type:     contracts.HelloAckMessageType,
		Version:  nativeVersion,
		ClientID: clientID,
	}
	payload, err := json.Marshal(ack)
	if err != nil {
		return contracts.HelloMessage{}, fmt.Errorf("%w: encode hello-ack: %v", contracts.ErrProtocol, err)
	}
	payload = append(payload, '\n')
	if err := writeAll(writer, payload); err != nil {
		return contracts.HelloMessage{}, err
	}
	return hello, nil
}

func readLine(reader *bufio.Reader, limit int) ([]byte, error) {
	line := make([]byte, 0, 256)
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return nil, fmt.Errorf("%w: read handshake line: %v", contracts.ErrTransport, err)
		}
		if b == '\n' {
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			if len(line) == 0 {
				return nil, fmt.Errorf("%w: empty handshake line", contracts.ErrProtocol)
			}
			return line, nil
		}
		if len(line) >= limit {
			return nil, fmt.Errorf("%w: handshake line exceeds %d bytes", contracts.ErrProtocol, limit)
		}
		line = append(line, b)
	}
}
