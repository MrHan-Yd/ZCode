package office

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

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

const maxProtocolBytes = 160 << 20

type response struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type Engine struct {
	mu         sync.Mutex
	writeMu    sync.Mutex
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	pending    map[string]chan response
	next       atomic.Uint64
	closed     bool
	generation uint64
}

func NewEngine() *Engine { return &Engine{pending: map[string]chan response{}} }

func locateHelper() (string, error) {
	if configured := os.Getenv("ZCODE_OFFICE_HELPER"); configured != "" {
		return filepath.Abs(configured)
	}
	start, _ := os.Getwd()
	executable, _ := os.Executable()
	for _, base := range []string{filepath.Dir(executable), start} {
		for dir := base; dir != ""; dir = filepath.Dir(dir) {
			candidate := filepath.Join(dir, "scripts", "native", "office", "main.mjs")
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
			if parent := filepath.Dir(dir); parent == dir {
				break
			}
		}
	}
	return "", ports.ErrOfficeEngineUnavailable
}

func (e *Engine) startLocked() error {
	if e.closed {
		return errors.New("Office 内容引擎已关闭")
	}
	if e.cmd != nil {
		return nil
	}
	helper, err := locateHelper()
	if err != nil {
		return err
	}
	runtime := os.Getenv("ZCODE_OFFICE_NODE_PATH")
	if runtime == "" {
		runtime, err = exec.LookPath("node")
	}
	if err != nil || runtime == "" {
		return ports.ErrOfficeEngineUnavailable
	}
	cmd := exec.Command(runtime, helper)
	cmd.Dir = filepath.Dir(helper)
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
	// 内容进程可能包含文档错误，禁止原始 stderr 落盘或进入会话日志。
	cmd.Stderr = io.Discard
	if err = cmd.Start(); err != nil {
		stdin.Close()
		return fmt.Errorf("%w: %v", ports.ErrOfficeEngineUnavailable, err)
	}
	e.generation++
	e.cmd, e.stdin = cmd, stdin
	go e.readResponses(cmd, stdout)
	return nil
}

func (e *Engine) readResponses(cmd *exec.Cmd, stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), maxProtocolBytes)
	for scanner.Scan() {
		var message response
		if json.Unmarshal(scanner.Bytes(), &message) != nil || message.ID == "" {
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
		err = errors.New("Office 内容引擎已退出")
	}
	// 停读后 helper 可能卡在 stdout 背压；先失效代际并结算请求，再终止进程。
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
			Message string `json:"message"`
		}{Message: err.Error()}}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func (e *Engine) call(ctx context.Context, method string, params map[string]any, out any) error {
	return e.callGeneration(ctx, method, params, out, 0, nil)
}

func (e *Engine) callGeneration(ctx context.Context, method string, params map[string]any, out any, expected uint64, accepted *uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id := fmt.Sprintf("request-%d", e.next.Add(1))
	params["id"], params["method"] = id, method
	payload, err := json.Marshal(params)
	if err != nil {
		return err
	}
	if len(payload) > maxProtocolBytes {
		return fmt.Errorf("Office 协议帧超过上限")
	}
	e.mu.Lock()
	if expected != 0 && (e.cmd == nil || e.generation != expected || e.closed) {
		e.mu.Unlock()
		return errors.New("Office 文档所属内容进程已失效")
	}
	if err = e.startLocked(); err != nil {
		e.mu.Unlock()
		return err
	}
	generation := e.generation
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
		return err
	}
	select {
	case reply := <-ch:
		if reply.Error != nil {
			if reply.Error.Message == ports.ErrOfficeEngineUnavailable.Error() {
				return ports.ErrOfficeEngineUnavailable
			}
			return errors.New(reply.Error.Message)
		}
		if accepted != nil {
			*accepted = generation
		}
		if out != nil {
			return json.Unmarshal(reply.Result, out)
		}
		return nil
	case <-ctx.Done():
		// 取消旧 open 时仍接收迟到租约并关闭，清理也必须绑定原进程代际。
		go e.cancelCall(id, generation, ch)
		return ctx.Err()
	}
}

func (e *Engine) cancelCall(id string, generation uint64, ch <-chan response) {
	e.sendControlGeneration(map[string]any{"method": "cancel", "targetId": id}, generation)
	go func() {
		reply := <-ch
		var opened struct {
			DocumentID string `json:"documentId"`
		}
		if json.Unmarshal(reply.Result, &opened) == nil && opened.DocumentID != "" {
			e.sendControlGeneration(map[string]any{"method": "close", "documentId": opened.DocumentID}, generation)
		}
	}()
}

func (e *Engine) sendControl(params map[string]any) {
	e.sendControlGeneration(params, 0)
}

func (e *Engine) sendControlGeneration(params map[string]any, expected uint64) {
	params["id"] = fmt.Sprintf("control-%d", e.next.Add(1))
	payload, _ := json.Marshal(params)
	e.mu.Lock()
	stdin := e.stdin
	if expected != 0 && e.generation != expected {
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

func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	stdin := e.stdin
	e.mu.Unlock()
	e.sendControl(map[string]any{"method": "shutdown"})
	if stdin != nil {
		_ = stdin.Close()
	}
}

func (e *Engine) Open(ctx context.Context, source ports.OfficeSource) (ports.OfficeDocument, error) {
	if len(source.Data) == 0 || len(source.Data) > contracts.OfficeMaxFileBytes {
		return nil, fmt.Errorf("Office 文件为空或超过上限")
	}
	var result struct {
		DocumentID string                `json:"documentId"`
		Model      contracts.OfficeModel `json:"model"`
	}
	var generation uint64
	if err := e.callGeneration(ctx, "open", map[string]any{"source": map[string]any{"path": source.Path, "kind": source.Kind, "data": source.Data}}, &result, 0, &generation); err != nil {
		return nil, err
	}
	doc := &document{engine: e, id: result.DocumentID, model: result.Model, generation: generation}
	if result.DocumentID == "" {
		return nil, fmt.Errorf("Office 打开结果缺少租约")
	}
	if result.Model.Kind != source.Kind {
		doc.Close()
		return nil, fmt.Errorf("Office 文档类型不匹配")
	}
	if err := result.Model.Validate(); err != nil {
		doc.Close()
		return nil, err
	}
	return doc, nil
}

var _ ports.OfficeEngine = (*Engine)(nil)
