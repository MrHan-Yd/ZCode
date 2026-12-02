package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// TerminalClient 只映射 Node terminal 服务的公开方法；PTY 与 shell 由服务拥有。
type TerminalClient struct {
	conn   ports.ChannelConn
	source ports.ChannelSource
}

func NewTerminalClient(conn ports.ChannelConn) (*TerminalClient, error) {
	if conn == nil {
		return nil, fmt.Errorf("terminal client 需要已握手的 channel")
	}
	return &TerminalClient{conn: conn}, nil
}

// NewTerminalClientFrom 每次调用重新解析窗口 Host；重连后不复用旧连接。
func NewTerminalClientFrom(source ports.ChannelSource) (*TerminalClient, error) {
	if source == nil {
		return nil, fmt.Errorf("terminal client 需要 Host 连接来源")
	}
	return &TerminalClient{source: source}, nil
}

func (c *TerminalClient) channel() (ports.ChannelConn, error) {
	if c == nil {
		return nil, fmt.Errorf("terminal client 未初始化")
	}
	if c.conn != nil {
		return c.conn, nil
	}
	if c.source == nil {
		return nil, fmt.Errorf("terminal client 缺少 Host 连接来源")
	}
	conn, err := c.source.Channel()
	if err != nil {
		return nil, fmt.Errorf("解析 terminal 连接失败: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("终端 Host 尚未连接")
	}
	return conn, nil
}

func (c *TerminalClient) call(ctx context.Context, method string, args []any) (json.RawMessage, error) {
	conn, err := c.channel()
	if err != nil {
		return nil, err
	}
	raw, err := conn.Call(ctx, ChannelTerminal, method, args)
	if err != nil {
		return nil, fmt.Errorf("terminal.%s 失败: %w", method, err)
	}
	return raw, nil
}

func (c *TerminalClient) Create(ctx context.Context, params contracts.TerminalCreateParams) (contracts.TerminalSessionProfile, error) {
	if err := params.Validate(); err != nil {
		return contracts.TerminalSessionProfile{}, err
	}
	fields := map[string]any{"cols": params.Cols, "rows": params.Rows}
	if params.Cwd != "" {
		fields["cwd"] = params.Cwd
	}
	raw, err := c.call(ctx, "create", []any{fields})
	if err != nil {
		return contracts.TerminalSessionProfile{}, err
	}
	profile, err := decodeTerminalProfile(raw)
	if err != nil {
		return contracts.TerminalSessionProfile{}, err
	}
	return profile, nil
}

func (c *TerminalClient) Write(ctx context.Context, id string, data []byte) error {
	if err := terminalSessionID(id); err != nil {
		return err
	}
	raw, err := c.call(ctx, "write", []any{map[string]any{"id": id, "data": string(data)}})
	if err != nil {
		return err
	}
	return terminalDecodeVoid(raw)
}

func (c *TerminalClient) Resize(ctx context.Context, id string, cols, rows int) error {
	if err := terminalSessionID(id); err != nil {
		return err
	}
	if err := (contracts.TerminalCreateParams{Cols: cols, Rows: rows}).Validate(); err != nil {
		return err
	}
	raw, err := c.call(ctx, "resize", []any{map[string]any{"id": id, "cols": cols, "rows": rows}})
	if err != nil {
		return err
	}
	return terminalDecodeVoid(raw)
}

func (c *TerminalClient) Dispose(ctx context.Context, id string) error {
	if err := terminalSessionID(id); err != nil {
		return err
	}
	raw, err := c.call(ctx, "dispose", []any{map[string]any{"id": id}})
	if err != nil {
		return err
	}
	return terminalDecodeVoid(raw)
}

func (c *TerminalClient) Data(ctx context.Context, id string) (ports.TerminalDataStream, error) {
	if err := terminalSessionID(id); err != nil {
		return nil, err
	}
	conn, err := c.channel()
	if err != nil {
		return nil, err
	}
	stream, err := conn.Listen(ctx, ChannelTerminal, "onDynamicData", id)
	if err != nil {
		return nil, fmt.Errorf("订阅终端输出失败: %w", err)
	}
	return newTerminalDataStream(ctx, stream), nil
}

func (c *TerminalClient) Exit(ctx context.Context, id string) (ports.TerminalExitStream, error) {
	if err := terminalSessionID(id); err != nil {
		return nil, err
	}
	conn, err := c.channel()
	if err != nil {
		return nil, err
	}
	stream, err := conn.Listen(ctx, ChannelTerminal, "onDynamicExit", id)
	if err != nil {
		return nil, fmt.Errorf("订阅终端退出失败: %w", err)
	}
	return newTerminalExitStream(ctx, stream), nil
}

func terminalSessionID(id string) error {
	if id == "" || len(id) > 512 || bytes.IndexByte([]byte(id), 0) >= 0 {
		return fmt.Errorf("终端会话 id 无效")
	}
	return nil
}

func terminalDecodeVoid(raw json.RawMessage) error {
	// Channel 把 Promise<void> 的 undefined 规范为 null。
	if !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("%w: terminal void RPC 返回了非 null 结果", contracts.ErrProtocol)
	}
	return nil
}

const terminalMaxChunkBytes = 4 << 20

func decodeTerminalProfile(raw json.RawMessage) (contracts.TerminalSessionProfile, error) {
	var wire struct {
		ID               string                          `json:"id"`
		Shell            string                          `json:"shell"`
		FontFamily       string                          `json:"fontFamily"`
		FontSize         *float64                        `json:"fontSize"`
		Theme            *contracts.TerminalThemeProfile `json:"theme"`
		FontFamilySource string                          `json:"fontFamilySource"`
		WindowsPty       *struct {
			Backend     string `json:"backend"`
			BuildNumber *int   `json:"buildNumber"`
		} `json:"windowsPty"`
	}
	if err := decodeTerminalJSON(raw, &wire); err != nil {
		return contracts.TerminalSessionProfile{}, err
	}
	profile := contracts.TerminalSessionProfile{
		ID: wire.ID, Shell: wire.Shell, FontFamily: wire.FontFamily, FontSize: wire.FontSize,
		Theme: wire.Theme, FontFamilySource: contracts.TerminalFontFamilySource(wire.FontFamilySource),
	}
	if wire.WindowsPty != nil {
		profile.WindowsPty = &contracts.TerminalWindowsPty{
			Backend: wire.WindowsPty.Backend, BuildNumber: wire.WindowsPty.BuildNumber,
		}
	}
	if err := profile.Validate(); err != nil {
		return contracts.TerminalSessionProfile{}, err
	}
	return profile, nil
}

func decodeTerminalJSON(raw json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("%w: 解析 terminal DTO 失败: %v", contracts.ErrProtocol, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("%w: terminal DTO 包含尾随数据", contracts.ErrProtocol)
	}
	return nil
}

type terminalDataStream struct {
	events ports.EventStream
	out    chan []byte
	done   chan struct{}
	once   sync.Once
	mu     sync.Mutex
	err    error
}

func newTerminalDataStream(ctx context.Context, events ports.EventStream) *terminalDataStream {
	stream := &terminalDataStream{events: events, out: make(chan []byte, 64), done: make(chan struct{})}
	go stream.run(ctx)
	return stream
}

func (s *terminalDataStream) run(ctx context.Context) {
	defer close(s.out)
	for {
		select {
		case <-ctx.Done():
			s.setErr(ctx.Err())
			return
		case <-s.done:
			return
		case event, ok := <-s.events.Events():
			if !ok {
				s.setErr(s.events.Err())
				return
			}
			var data string
			if err := decodeTerminalJSON(event.Data, &data); err != nil {
				s.setErr(err)
				return
			}
			if len(data) > terminalMaxChunkBytes {
				s.setErr(fmt.Errorf("%w: 终端输出块超出边界", contracts.ErrProtocol))
				return
			}
			select {
			case s.out <- []byte(data):
			case <-s.done:
				return
			case <-ctx.Done():
				s.setErr(ctx.Err())
				return
			}
		}
	}
}

func (s *terminalDataStream) Data() <-chan []byte { return s.out }
func (s *terminalDataStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
func (s *terminalDataStream) Close() error {
	s.once.Do(func() {
		close(s.done)
		_ = s.events.Close()
	})
	return nil
}
func (s *terminalDataStream) setErr(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
}

type terminalExitStream struct {
	events ports.EventStream
	out    chan int
	done   chan struct{}
	once   sync.Once
	mu     sync.Mutex
	err    error
}

func newTerminalExitStream(ctx context.Context, events ports.EventStream) *terminalExitStream {
	stream := &terminalExitStream{events: events, out: make(chan int, 1), done: make(chan struct{})}
	go stream.run(ctx)
	return stream
}

func (s *terminalExitStream) run(ctx context.Context) {
	defer close(s.out)
	for {
		select {
		case <-ctx.Done():
			s.setErr(ctx.Err())
			return
		case <-s.done:
			return
		case event, ok := <-s.events.Events():
			if !ok {
				s.setErr(s.events.Err())
				return
			}
			var code int
			if err := decodeTerminalJSON(event.Data, &code); err != nil {
				s.setErr(err)
				return
			}
			select {
			case s.out <- code:
			case <-s.done:
			case <-ctx.Done():
				s.setErr(ctx.Err())
			}
			return
		}
	}
}

func (s *terminalExitStream) Exit() <-chan int { return s.out }
func (s *terminalExitStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
func (s *terminalExitStream) Close() error {
	s.once.Do(func() {
		close(s.done)
		_ = s.events.Close()
	})
	return nil
}
func (s *terminalExitStream) setErr(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
}

var _ ports.TerminalService = (*TerminalClient)(nil)
