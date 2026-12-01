package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type testPeer struct {
	conn   net.Conn
	reader *bufio.Reader
}

func newReadyChannel(t *testing.T) (*Channel, *testPeer, func()) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	channel := NewChannel(bufio.NewReader(clientConn), clientConn, DefaultAllowlist())
	peer := &testPeer{conn: serverConn, reader: bufio.NewReader(serverConn)}

	go func() {
		_ = peer.send([]any{int32(contracts.ResponseTypeInitialize)}, Undefined)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("wait initialize: %v", err)
	}
	cleanup := func() {
		_ = channel.Close()
		_ = clientConn.Close()
		_ = serverConn.Close()
	}
	return channel, peer, cleanup
}

func (p *testPeer) send(header []any, body any) error {
	payload, err := encodeMessage(header, body)
	if err != nil {
		return err
	}
	return writeFrame(p.conn, payload)
}

func (p *testPeer) read() ([]any, any, error) {
	payload, err := readFrame(p.reader)
	if err != nil {
		return nil, nil, err
	}
	return decodeMessage(payload)
}

type callResult struct {
	raw json.RawMessage
	err error
}

func TestChannelCallAndErrorFidelity(t *testing.T) {
	channel, peer, cleanup := newReadyChannel(t)
	defer cleanup()
	ctx := context.Background()

	resultCh := make(chan callResult, 1)
	go func() {
		raw, err := channel.Call(ctx, ChannelSystem, "info", nil)
		resultCh <- callResult{raw: raw, err: err}
	}()

	header, body, err := peer.read()
	if err != nil {
		t.Fatalf("read request: %v", err)
	}
	if header[0] != int32(contracts.RequestTypePromise) || header[2] != ChannelSystem || header[3] != "info" {
		t.Fatalf("request header = %#v", header)
	}
	args, ok := body.([]any)
	if !ok || len(args) != 0 {
		t.Fatalf("request body = %#v, want empty args", body)
	}
	id := header[1]
	if err := peer.send([]any{int32(contracts.ResponseTypePromiseOK), id}, JSONValue{Raw: []byte(`{"platform":"win32","homedir":"C:\\"}`)}); err != nil {
		t.Fatalf("send response: %v", err)
	}
	select {
	case result := <-resultCh:
		if result.err != nil {
			t.Fatalf("call error: %v", result.err)
		}
		if string(result.raw) != `{"platform":"win32","homedir":"C:\\"}` {
			t.Fatalf("call result = %s", result.raw)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("call did not return")
	}

	resultCh = make(chan callResult, 1)
	go func() {
		raw, err := channel.Call(ctx, ChannelSystem, "missing", []any{})
		resultCh <- callResult{raw: raw, err: err}
	}()
	header, _, err = peer.read()
	if err != nil {
		t.Fatalf("read second request: %v", err)
	}
	id = header[1]
	if err := peer.send([]any{int32(contracts.ResponseTypePromiseError), id}, JSONValue{Raw: []byte(`{"message":"Method not found: missing","name":"Error","code":-32601}`)}); err != nil {
		t.Fatalf("send error: %v", err)
	}
	result := <-resultCh
	var bridgeErr *contracts.BridgeError
	if !errors.As(result.err, &bridgeErr) {
		t.Fatalf("error = %v, want BridgeError", result.err)
	}
	if !errors.Is(result.err, contracts.ErrService) {
		t.Fatalf("error is not service kind: %v", result.err)
	}
	if bridgeErr.Code != -32601 || bridgeErr.Message != "Method not found: missing" {
		t.Fatalf("service error = %+v", bridgeErr)
	}
	if string(bridgeErr.Data) != `{"message":"Method not found: missing","name":"Error","code":-32601}` {
		t.Fatalf("service error data = %s", bridgeErr.Data)
	}
}

func TestChannelCancelSendsPromiseCancel(t *testing.T) {
	channel, peer, cleanup := newReadyChannel(t)
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())

	resultCh := make(chan callResult, 1)
	go func() {
		raw, err := channel.Call(ctx, ChannelSystem, "info", nil)
		resultCh <- callResult{raw: raw, err: err}
	}()
	header, _, err := peer.read()
	if err != nil {
		t.Fatalf("read request: %v", err)
	}
	id := header[1]
	cancel()

	cancelHeader, cancelBody, err := peer.read()
	if err != nil {
		t.Fatalf("read cancel: %v", err)
	}
	if cancelHeader[0] != int32(contracts.RequestTypePromiseCancel) || cancelHeader[1] != id {
		t.Fatalf("cancel header = %#v", cancelHeader)
	}
	if _, ok := cancelBody.(UndefinedValue); !ok {
		t.Fatalf("cancel body = %#v, want undefined", cancelBody)
	}
	result := <-resultCh
	if !errors.Is(result.err, contracts.ErrCanceled) {
		t.Fatalf("cancel error = %v, want ErrCanceled", result.err)
	}
}

func TestChannelCloseFailsPending(t *testing.T) {
	channel, peer, cleanup := newReadyChannel(t)
	defer cleanup()
	ctx := context.Background()

	resultCh := make(chan callResult, 1)
	go func() {
		raw, err := channel.Call(ctx, ChannelSystem, "info", nil)
		resultCh <- callResult{raw: raw, err: err}
	}()
	peer.read()
	_ = channel.Close()
	result := <-resultCh
	if !errors.Is(result.err, contracts.ErrClosed) {
		t.Fatalf("close error = %v, want ErrClosed", result.err)
	}
}

func TestChannelDeniedChannel(t *testing.T) {
	channel, _, cleanup := newReadyChannel(t)
	defer cleanup()
	_, err := channel.Call(context.Background(), "credential", "read", nil)
	if !errors.Is(err, contracts.ErrDenied) {
		t.Fatalf("denied error = %v, want ErrDenied", err)
	}
}

func TestChannelEventStream(t *testing.T) {
	channel, peer, cleanup := newReadyChannel(t)
	defer cleanup()

	type listenResult struct {
		stream ports.EventStream
		err    error
	}
	listenCh := make(chan listenResult, 1)
	go func() {
		stream, err := channel.Listen(context.Background(), ChannelFileWatcher, "onDynamicChange", "watch-1")
		listenCh <- listenResult{stream: stream, err: err}
	}()
	header, body, err := peer.read()
	if err != nil {
		t.Fatalf("read listen: %v", err)
	}
	if header[0] != int32(contracts.RequestTypeEventListen) || header[2] != ChannelFileWatcher || header[3] != "onDynamicChange" {
		t.Fatalf("listen header = %#v", header)
	}
	if body != "watch-1" {
		t.Fatalf("listen body = %#v, want watch-1", body)
	}
	listen := <-listenCh
	if listen.err != nil {
		t.Fatalf("listen: %v", listen.err)
	}
	stream := listen.stream
	id := header[1]
	if err := peer.send([]any{int32(contracts.ResponseTypeEventFire), id}, JSONValue{Raw: []byte(`{"type":"change","path":"a.txt"}`)}); err != nil {
		t.Fatalf("send event: %v", err)
	}
	select {
	case event := <-stream.Events():
		if event.Channel != ChannelFileWatcher || event.Event != "onDynamicChange" {
			t.Fatalf("event = %+v", event)
		}
		if string(event.Data) != `{"type":"change","path":"a.txt"}` {
			t.Fatalf("event data = %s", event.Data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("event not received")
	}

	closeCh := make(chan error, 1)
	go func() { closeCh <- stream.Close() }()
	disposeHeader, disposeBody, err := peer.read()
	if err != nil {
		t.Fatalf("read dispose: %v", err)
	}
	if disposeHeader[0] != int32(contracts.RequestTypeEventDispose) || disposeHeader[1] != id {
		t.Fatalf("dispose header = %#v", disposeHeader)
	}
	if _, ok := disposeBody.(UndefinedValue); !ok {
		t.Fatalf("dispose body = %#v, want undefined", disposeBody)
	}
	if err := <-closeCh; err != nil {
		t.Fatalf("stream close: %v", err)
	}
}
