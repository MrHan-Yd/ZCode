package platform

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"sync"
	"time"

	"zcode-native/internal/contracts"
)

const (
	relayTokenBytes   = 24
	relayDialTimeout  = 2 * time.Second
	relayIOTimeout    = 2 * time.Second
	relayMaxRequest   = 1 << 20
	relayMaxResponse  = 1 << 12
	relayListenTarget = "127.0.0.1:0"
)

type relayRequest struct {
	Token      string   `json:"token"`
	Args       []string `json:"args"`
	WorkingDir string   `json:"workingDir"`
}

type relayResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// InstanceRelay 在首个实例内接收后启动实例转发的命令行。
// 只绑定回环地址，并要求锁持有者中发布的一次性令牌。
type InstanceRelay struct {
	mu     sync.Mutex
	ln     net.Listener
	token  string
	closed bool
}

// NewInstanceRelay 监听回环端口并生成一次性令牌。
func NewInstanceRelay() (*InstanceRelay, error) {
	ln, err := net.Listen("tcp", relayListenTarget)
	if err != nil {
		return nil, fmt.Errorf("监听实例中继失败: %w", err)
	}
	buf := make([]byte, relayTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		ln.Close()
		return nil, fmt.Errorf("生成中继令牌失败: %w", err)
	}
	return &InstanceRelay{ln: ln, token: hex.EncodeToString(buf)}, nil
}

// Address 返回回环监听地址，写入实例锁供后启动实例连接。
func (r *InstanceRelay) Address() string { return r.ln.Addr().String() }

// Token 返回一次性校验令牌。
func (r *InstanceRelay) Token() string { return r.token }

// Serve 在后台接收转发请求；deliver 在独立 goroutine 中执行，必须自行同步。
func (r *InstanceRelay) Serve(deliver func(args []string, workingDir string)) {
	if r == nil || deliver == nil {
		return
	}
	go func() {
		for {
			conn, err := r.ln.Accept()
			if err != nil {
				return
			}
			go r.handle(conn, deliver)
		}
	}()
}

func (r *InstanceRelay) handle(conn net.Conn, deliver func([]string, string)) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(relayIOTimeout))
	var request relayRequest
	if err := json.NewDecoder(io.LimitReader(conn, relayMaxRequest)).Decode(&request); err != nil {
		_ = writeRelayResponse(conn, relayResponse{Error: "请求格式无效"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(request.Token), []byte(r.token)) != 1 {
		_ = writeRelayResponse(conn, relayResponse{Error: "令牌无效"})
		return
	}
	deliver(request.Args, request.WorkingDir)
	_ = writeRelayResponse(conn, relayResponse{OK: true})
}

func writeRelayResponse(conn net.Conn, response relayResponse) error {
	return json.NewEncoder(conn).Encode(response)
}

// Close 停止监听。已接受但未完成的转发请求不等待，避免退出时与主线程互锁。
func (r *InstanceRelay) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.ln.Close()
}

// ForwardLaunch 把本进程参数转发给锁持有者。
// 返回 false 表示锁持有者未发布中继地址（旧版本或启动中）。
func ForwardLaunch(layout contracts.RootPaths, args []string, workingDir string) (bool, error) {
	holder, err := readLockHolder(layout.InstanceLockFile())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("读取实例锁失败: %w", err)
	}
	if holder.RelayAddress == "" || holder.RelayToken == "" {
		return false, nil
	}
	conn, err := net.DialTimeout("tcp", holder.RelayAddress, relayDialTimeout)
	if err != nil {
		return false, fmt.Errorf("连接首个实例失败: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(relayIOTimeout))
	request := relayRequest{Token: holder.RelayToken, Args: args, WorkingDir: workingDir}
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return false, fmt.Errorf("发送启动请求失败: %w", err)
	}
	var response relayResponse
	if err := json.NewDecoder(io.LimitReader(conn, relayMaxResponse)).Decode(&response); err != nil {
		return false, fmt.Errorf("读取首个实例响应失败: %w", err)
	}
	if !response.OK {
		return false, fmt.Errorf("首个实例拒绝启动请求: %s", response.Error)
	}
	return true, nil
}
