package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestPerformHandshake(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	hello := fmt.Sprintf(
		`{"type":"zcode-hello","version":"4.1.3","platform":%q,"arch":%q,"pid":123}`,
		platformName(), archName(),
	)
	ackCh := make(chan string, 1)
	go func() {
		_, _ = serverConn.Write([]byte(hello + "\r\n"))
	}()
	go func() {
		line, _ := bufio.NewReader(serverConn).ReadString('\n')
		ackCh <- line
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, err := PerformHandshake(ctx, bufio.NewReader(clientConn), clientConn, "4.1.3", "native-1")
	if err != nil {
		t.Fatalf("handshake: %v", err)
	}
	if got.Version != "4.1.3" || got.PID != 123 {
		t.Fatalf("hello = %+v", got)
	}

	line := <-ackCh
	var ack contracts.HelloAckMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &ack); err != nil {
		t.Fatalf("parse ack %q: %v", line, err)
	}
	if ack.Type != contracts.HelloAckMessageType || ack.Version != "4.1.3" || ack.ClientID != "native-1" {
		t.Fatalf("ack = %+v", ack)
	}
}

func TestPerformHandshakeRejectsMismatch(t *testing.T) {
	cases := []struct {
		name    string
		version string
	}{
		{"version", "9.9.9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clientConn, serverConn := net.Pipe()
			defer clientConn.Close()
			defer serverConn.Close()
			hello := fmt.Sprintf(
				`{"type":"zcode-hello","version":%q,"platform":%q,"arch":%q,"pid":1}`,
				tc.version, platformName(), archName(),
			)
			go func() { _, _ = serverConn.Write([]byte(hello + "\n")) }()
			_, err := PerformHandshake(
				context.Background(), bufio.NewReader(clientConn), clientConn, "4.1.3", "native-1",
			)
			if !errors.Is(err, contracts.ErrProtocol) {
				t.Fatalf("error = %v, want ErrProtocol", err)
			}
		})
	}
}

func TestPerformHandshakeRejectsPlatformMismatch(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	hello := fmt.Sprintf(
		`{"type":"zcode-hello","version":"4.1.3","platform":"plan9","arch":%q,"pid":1}`,
		archName(),
	)
	go func() { _, _ = serverConn.Write([]byte(hello + "\n")) }()
	_, err := PerformHandshake(
		context.Background(), bufio.NewReader(clientConn), clientConn, "4.1.3", "native-1",
	)
	if !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("error = %v, want ErrProtocol", err)
	}
}

func TestReadLineRejectsOversized(t *testing.T) {
	data := strings.Repeat("x", contracts.MaxHandshakeLineBytes+1)
	_, err := readLine(bufio.NewReader(strings.NewReader(data)), contracts.MaxHandshakeLineBytes)
	if !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("error = %v, want ErrProtocol", err)
	}
}
