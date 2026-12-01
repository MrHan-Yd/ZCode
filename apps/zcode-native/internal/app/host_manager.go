package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

var (
	// ErrHostNotReady 表示窗口 Host 尚未就绪。
	ErrHostNotReady = errors.New("窗口 Host 尚未就绪")
	// ErrHostFailed 表示窗口 Host 已失败，不再接受启动。
	ErrHostFailed = errors.New("窗口 Host 已失败")
	// ErrHostClosing 表示窗口 Host 正在或已经关闭。
	ErrHostClosing = errors.New("窗口 Host 正在关闭")
)

// DefaultMaxHostRestarts 是 ready 后意外退出的重启上限。
const DefaultMaxHostRestarts = 1

// HostManager 是每窗口唯一 Host 的生命周期所有者。
//
// 唯一拥有 Host 子进程与握手后的连接；Call/Listen 经 LaneGate 区分交互面与控制面。
type HostManager struct {
	launcher      ports.HostLauncher
	gate          *LaneGate
	nativeVersion string
	clientID      string
	maxRestarts   int

	mu         sync.Mutex
	state      contracts.HostState
	host       ports.HostProcess
	channel    ports.ChannelConn
	generation int
	restarts   int
	stopping   bool

	stopOnce   sync.Once
	stopResult contracts.ExitStatus
	stopErr    error
}

// NewHostManager 构造处于 starting 状态的 Host 管理器。
func NewHostManager(launcher ports.HostLauncher, nativeVersion, clientID string) *HostManager {
	return &HostManager{
		launcher:      launcher,
		gate:          NewLaneGate(0, 0),
		nativeVersion: nativeVersion,
		clientID:      clientID,
		maxRestarts:   DefaultMaxHostRestarts,
		state:         contracts.HostStateStarting,
	}
}

// SetLaneGate 替换并发门，便于按运行环境调参；nil 时保持默认。
func (m *HostManager) SetLaneGate(gate *LaneGate) {
	if gate == nil {
		return
	}
	m.mu.Lock()
	m.gate = gate
	m.mu.Unlock()
}

// State 返回当前 Host 生命周期状态。
func (m *HostManager) State() contracts.HostState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Start 拉起 Host 并完成握手；ready 时幂等，failed/closing 时拒绝。
func (m *HostManager) Start(ctx context.Context) error {
	m.mu.Lock()
	switch m.state {
	case contracts.HostStateReady:
		m.mu.Unlock()
		return nil
	case contracts.HostStateFailed:
		m.mu.Unlock()
		return ErrHostFailed
	case contracts.HostStateClosing, contracts.HostStateClosed:
		m.mu.Unlock()
		return ErrHostClosing
	}
	if m.stopping {
		m.mu.Unlock()
		return ErrHostClosing
	}
	m.restarts = 0
	m.mu.Unlock()
	return m.launch(ctx)
}

// launch 执行一次「拉进程 → 握手 → 取连接 → ready」，并启动退出观察。
func (m *HostManager) launch(ctx context.Context) error {
	m.mu.Lock()
	m.state = contracts.HostStateStarting
	m.mu.Unlock()

	host, err := m.launcher.Launch(ctx)
	if err != nil {
		m.fail(err)
		return err
	}

	m.mu.Lock()
	m.host = host
	m.state = contracts.HostStateHandshaking
	m.mu.Unlock()

	if _, err := host.Handshake(ctx, m.nativeVersion, m.clientID); err != nil {
		m.fail(err)
		_, _ = host.Close(context.Background())
		return err
	}
	channel, err := host.Channel()
	if err != nil {
		m.fail(err)
		_, _ = host.Close(context.Background())
		return err
	}
	// 调用前必须等服务端 Initialize 帧，否则调用无响应。
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := channel.WaitInitialize(initCtx); err != nil {
		m.fail(err)
		_, _ = host.Close(context.Background())
		return err
	}

	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		_, _ = host.Close(context.Background())
		return ErrHostClosing
	}
	m.channel = channel
	m.state = contracts.HostStateReady
	m.generation++
	generation := m.generation
	m.mu.Unlock()

	go m.watch(host, generation)
	return nil
}

// watch 在 ready 后观察子进程退出；意外退出按上限重启，关闭时收口。
func (m *HostManager) watch(host ports.HostProcess, generation int) {
	status, err := host.Wait()

	m.mu.Lock()
	// 已被替换或已被新 generation 接管：旧观察者直接退出。
	if m.host != host || generation != m.generation {
		m.mu.Unlock()
		return
	}
	if m.stopping {
		m.channel = nil
		if m.state != contracts.HostStateFailed {
			m.state = contracts.HostStateClosed
		}
		m.mu.Unlock()
		return
	}
	if m.restarts >= m.maxRestarts {
		m.host = nil
		m.channel = nil
		m.state = contracts.HostStateFailed
		m.mu.Unlock()
		log.Printf("窗口 Host 意外退出且超出重启上限: status=%+v err=%v", status, err)
		return
	}
	m.restarts++
	m.host = nil
	m.channel = nil
	m.state = contracts.HostStateRestarting
	m.mu.Unlock()

	log.Printf("窗口 Host 意外退出，尝试重启（第 %d 次）: status=%+v err=%v", m.restarts, status, err)
	restartCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := m.launch(restartCtx); err != nil {
		log.Printf("窗口 Host 重启失败: %v", err)
	}
}

// Channel 返回握手后的连接；未就绪时报错。
func (m *HostManager) Channel() (ports.ChannelConn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != contracts.HostStateReady || m.channel == nil {
		return nil, ErrHostNotReady
	}
	return m.channel, nil
}

// Call 经 lane 门控调用一个服务方法。
func (m *HostManager) Call(ctx context.Context, channel, method string, args []any) (json.RawMessage, error) {
	conn, err := m.Channel()
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	gate := m.gate
	m.mu.Unlock()
	release, err := gate.acquire(ctx, LaneForChannel(channel))
	if err != nil {
		return nil, err
	}
	defer release()
	return conn.Call(ctx, channel, method, args)
}

// Listen 订阅服务事件（事件流不占调用额度）。
func (m *HostManager) Listen(ctx context.Context, channel, event string, arg any) (ports.EventStream, error) {
	conn, err := m.Channel()
	if err != nil {
		return nil, err
	}
	return conn.Listen(ctx, channel, event, arg)
}

// Stop 幂等停止 Host：复用 Host.Close 的 EOF → 宽限 → 终止 → 强杀序列。
func (m *HostManager) Stop(ctx context.Context) (contracts.ExitStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.stopOnce.Do(func() {
		m.mu.Lock()
		m.stopping = true
		host := m.host
		if m.state != contracts.HostStateFailed {
			m.state = contracts.HostStateClosing
		}
		m.mu.Unlock()

		if host == nil {
			m.mu.Lock()
			if m.state != contracts.HostStateFailed {
				m.state = contracts.HostStateClosed
			}
			m.mu.Unlock()
			return
		}
		status, err := host.Close(ctx)
		m.mu.Lock()
		m.channel = nil
		if m.state != contracts.HostStateFailed {
			m.state = contracts.HostStateClosed
		}
		m.mu.Unlock()
		m.stopResult = status
		m.stopErr = err
	})
	return m.stopResult, m.stopErr
}

func (m *HostManager) fail(err error) {
	m.mu.Lock()
	m.host = nil
	m.channel = nil
	m.state = contracts.HostStateFailed
	m.mu.Unlock()
	log.Printf("窗口 Host 失败: %v", err)
}

var _ ports.WindowHostManager = (*HostManager)(nil)
