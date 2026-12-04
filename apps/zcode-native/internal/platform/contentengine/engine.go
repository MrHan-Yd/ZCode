// Package contentengine 提供原生内容进程的通用 NDJSON 传输：进程生命周期、请求关联、
// 事件帧、取消与代际守卫。Office 与 Browser 各自在平台层包装自己的方法表。
package contentengine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
)

const defaultMaxProtocolBytes = 160 << 20

// Config 描述一个内容进程的定位与运行参数。
type Config struct {
	// HelperEnv 是覆盖 helper 路径的环境变量名。
	HelperEnv string
	// HelperParts 是从仓库根到 helper 的相对路径片段。
	HelperParts []string
	// NodeEnv 是覆盖 Node 可执行文件的环境变量名。
	NodeEnv string
	// Unavailable 是引擎缺失时返回的哨兵。
	Unavailable error
	// MaxBytes 是单行协议上限；0 使用 160 MiB。
	MaxBytes int
	// Env 是追加给子进程的环境变量（KEY=VALUE）。
	Env []string
}

// RemoteError 保留内容引擎返回的错误码与副作用标记。
type RemoteError struct {
	Code       string
	Message    string
	SideEffect string
}

func (e *RemoteError) Error() string { return e.Message }

// BrowserCode 满足 ports.BrowserCodeError 的结构化错误接口。
func (e *RemoteError) BrowserCode() string { return e.Code }

// BrowserSideEffect 满足 ports.BrowserCodeError 的结构化错误接口。
func (e *RemoteError) BrowserSideEffect() string { return e.SideEffect }

type response struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result"`
	Event  string          `json:"event"`
	Error  *struct {
		Code       string `json:"code"`
		Message    string `json:"message"`
		SideEffect string `json:"sideEffect"`
	} `json:"error"`
}

// Engine 是一个内容进程的传输句柄。
type Engine struct {
	cfg     Config
	mu      sync.Mutex
	writeMu sync.Mutex
	workers sync.WaitGroup
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	pending map[string]chan response
	next    atomic.Uint64
	closed  bool
	gen     uint64
	handler func(json.RawMessage)
}

// New 构造内容进程句柄；进程按首次调用懒启动。
func New(cfg Config) *Engine {
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = defaultMaxProtocolBytes
	}
	return &Engine{cfg: cfg, pending: map[string]chan response{}}
}

// SetEventHandler 设置事件回调；回调在读取协程内同步执行，必须快速返回。
func (e *Engine) SetEventHandler(handler func(json.RawMessage)) {
	e.mu.Lock()
	e.handler = handler
	e.mu.Unlock()
}

// Generation 返回当前内容进程代际。
func (e *Engine) Generation() uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.gen
}

func (e *Engine) unavailable() error {
	if e.cfg.Unavailable != nil {
		return e.cfg.Unavailable
	}
	return errors.New("内容进程未安装")
}

func (e *Engine) maxBytes() int {
	if e.cfg.MaxBytes <= 0 {
		return defaultMaxProtocolBytes
	}
	return e.cfg.MaxBytes
}

func (e *Engine) locateHelper() (string, error) {
	if e.cfg.HelperEnv != "" {
		if configured := os.Getenv(e.cfg.HelperEnv); configured != "" {
			return filepath.Abs(configured)
		}
	}
	start, _ := os.Getwd()
	executable, _ := os.Executable()
	for _, base := range []string{filepath.Dir(executable), start} {
		for dir := base; dir != ""; dir = filepath.Dir(dir) {
			parts := append([]string{dir}, e.cfg.HelperParts...)
			candidate := filepath.Join(parts...)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
			if parent := filepath.Dir(dir); parent == dir {
				break
			}
		}
	}
	return "", e.unavailable()
}

func (e *Engine) startLocked() error {
	if e.closed {
		return errors.New("内容进程已关闭")
	}
	if e.cmd != nil {
		return nil
	}
	helper, err := e.locateHelper()
	if err != nil {
		return err
	}
	runtime := ""
	if e.cfg.NodeEnv != "" {
		runtime = os.Getenv(e.cfg.NodeEnv)
	}
	if runtime == "" {
		runtime, err = exec.LookPath("node")
	}
	if err != nil || runtime == "" {
		return e.unavailable()
	}
	cmd := exec.Command(runtime, helper)
	cmd.Dir = filepath.Dir(helper)
	cmd.Env = append(os.Environ(), e.cfg.Env...)
	configureProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return err
	}
	// 内容进程的 stderr 可能带页面/引擎错误，禁止进入日志或会话。
	cmd.Stderr = io.Discard
	if err = cmd.Start(); err != nil {
		stdin.Close()
		return fmt.Errorf("%w: %v", e.unavailable(), err)
	}
	e.gen++
	e.cmd, e.stdin = cmd, stdin
	// 每个代际只由读取协程 Wait；关闭必须连已失效但尚未退出的旧 helper 一起回收。
	e.workers.Add(1)
	go e.readLoop(cmd, stdout)
	return nil
}

func (e *Engine) readLoop(cmd *exec.Cmd, stdout io.Reader) {
	defer e.workers.Done()
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), e.maxBytes())
	for scanner.Scan() {
		line := scanner.Bytes()
		var envelope struct {
			Event string `json:"event"`
		}
		if json.Unmarshal(line, &envelope) == nil && envelope.Event != "" {
			e.mu.Lock()
			handler := e.handler
			e.mu.Unlock()
			if handler != nil {
				handler(append(json.RawMessage(nil), line...))
			}
			continue
		}
		var message response
		if json.Unmarshal(line, &message) != nil || message.ID == "" {
			continue
		}
		e.mu.Lock()
		var ch chan response
		if e.cmd == cmd {
			ch = e.pending[message.ID]
			delete(e.pending, message.ID)
		}
		e.mu.Unlock()
		if ch != nil {
			ch <- message
		}
	}
	err := scanner.Err()
	if err == nil {
		err = errors.New("内容进程已退出")
	}
	// 先失效代际并结算 pending；读取错误才终止 helper，正常 EOF 留给它完成自身清理。
	e.mu.Lock()
	pending := map[string]chan response{}
	if e.cmd == cmd {
		e.cmd = nil
		e.stdin = nil
		pending, e.pending = e.pending, map[string]chan response{}
	}
	e.mu.Unlock()
	for id, ch := range pending {
		ch <- response{ID: id, Error: &struct {
			Code       string `json:"code"`
			Message    string `json:"message"`
			SideEffect string `json:"sideEffect"`
		}{Code: "backend_unavailable", Message: err.Error()}}
	}
	// stdout EOF 只表示协议结束，不代表 helper/Chromium 已退出；正常关闭不能抢先 Kill。
	if scanner.Err() != nil {
		_ = cmd.Process.Kill()
	}
	_ = cmd.Wait()
}

// Call 执行一次请求并返回本次使用的进程代际。
func (e *Engine) Call(ctx context.Context, method string, params map[string]any, out any) (uint64, error) {
	return e.call(ctx, method, params, out, 0)
}

// CallExpected 要求进程代际匹配 expected；用于 tab 租约。
func (e *Engine) CallExpected(ctx context.Context, method string, params map[string]any, out any, expected uint64) (uint64, error) {
	return e.call(ctx, method, params, out, expected)
}

func (e *Engine) call(ctx context.Context, method string, params map[string]any, out any, expected uint64) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if params == nil {
		params = map[string]any{}
	}
	id := fmt.Sprintf("request-%d", e.next.Add(1))
	params["id"], params["method"] = id, method
	payload, err := json.Marshal(params)
	if err != nil {
		return 0, err
	}
	if len(payload) > e.maxBytes() {
		return 0, fmt.Errorf("内容协议帧超过上限")
	}
	e.mu.Lock()
	if expected != 0 && (e.cmd == nil || e.gen != expected || e.closed) {
		e.mu.Unlock()
		return 0, errors.New("内容进程已失效")
	}
	if err = e.startLocked(); err != nil {
		e.mu.Unlock()
		return 0, err
	}
	generation := e.gen
	ch := make(chan response, 1)
	e.pending[id] = ch
	stdin := e.stdin
	e.mu.Unlock()
	e.writeMu.Lock()
	_, err = stdin.Write(append(payload, '\n'))
	e.writeMu.Unlock()
	if err != nil {
		e.mu.Lock()
		delete(e.pending, id)
		e.mu.Unlock()
		return 0, err
	}
	select {
	case reply := <-ch:
		if reply.Error != nil {
			if reply.Error.Message == e.unavailable().Error() {
				return 0, e.unavailable()
			}
			return 0, &RemoteError{Code: reply.Error.Code, Message: reply.Error.Message, SideEffect: reply.Error.SideEffect}
		}
		if out != nil && len(reply.Result) > 0 {
			return generation, json.Unmarshal(reply.Result, out)
		}
		return generation, nil
	case <-ctx.Done():
		go e.cancelCall(id, generation, ch)
		return 0, ctx.Err()
	}
}

func (e *Engine) cancelCall(id string, generation uint64, ch <-chan response) {
	e.sendControl(map[string]any{"method": "cancel", "targetId": id}, generation)
	<-ch
}

func (e *Engine) sendControl(params map[string]any, expected uint64) {
	params["id"] = fmt.Sprintf("control-%d", e.next.Add(1))
	payload, _ := json.Marshal(params)
	e.mu.Lock()
	stdin := e.stdin
	if expected != 0 && e.gen != expected {
		stdin = nil
	}
	e.mu.Unlock()
	if stdin == nil {
		return
	}
	e.writeMu.Lock()
	_, _ = stdin.Write(append(payload, '\n'))
	e.writeMu.Unlock()
}

// Close 发送 shutdown、关闭 stdin 并等待自有内容进程物理退出；并发调用共享退出屏障。
func (e *Engine) Close() {
	e.mu.Lock()
	first := !e.closed
	e.closed = true
	generation := e.gen
	stdin := e.stdin
	e.mu.Unlock()
	if first {
		e.sendControl(map[string]any{"method": "shutdown"}, generation)
		if stdin != nil {
			_ = stdin.Close()
		}
	}
	// shutdown response 不是 OS 退出屏障；Wait 完成后调用方才可删除持久 profile。
	// closed 在与 startLocked 相同的锁下禁止 Add，故多个 Close 可安全等待所有已启动代际。
	e.workers.Wait()
}
