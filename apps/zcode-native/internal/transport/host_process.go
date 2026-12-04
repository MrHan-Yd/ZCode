package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
)

// HostConfig 描述如何拉起独立 Node Host。
type HostConfig struct {
	RuntimePath   string
	BundlePath    string
	WorkingDir    string
	DataBaseDir   string
	SettingsFile  string
	Env           map[string]string
	NativeVersion string
	ClientID      string
	Stderr        io.Writer
}

type waitResult struct {
	status contracts.ExitStatus
	err    error
}

// Host 是独立 Node Host 子进程与 stdio 连接。
type Host struct {
	cfg    HostConfig
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	pid    int

	waitOnce sync.Once
	waitDone chan struct{}
	waitRes  waitResult

	channel *Channel
}

// StartHost 启动 Host 子进程但不等待握手。
func StartHost(cfg HostConfig) (*Host, error) {
	if cfg.RuntimePath == "" || cfg.BundlePath == "" {
		return nil, fmt.Errorf("%w: runtime and bundle path are required", contracts.ErrProtocol)
	}
	cmd := exec.Command(cfg.RuntimePath, cfg.BundlePath)
	if cfg.WorkingDir != "" {
		cmd.Dir = cfg.WorkingDir
	}
	cmd.Env = buildEnv(cfg)
	configureProcessGroup(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: open host stdin: %v", contracts.ErrTransport, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: open host stdout: %v", contracts.ErrTransport, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: open host stderr: %v", contracts.ErrTransport, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: start host: %v", contracts.ErrTransport, err)
	}

	host := &Host{
		cfg:      cfg,
		cmd:      cmd,
		stdin:    stdin,
		reader:   bufio.NewReaderSize(stdout, 64*1024),
		pid:      cmd.Process.Pid,
		waitDone: make(chan struct{}),
	}
	stderrTarget := cfg.Stderr
	if stderrTarget == nil {
		stderrTarget = io.Discard
	}
	go func() {
		_, _ = io.Copy(stderrTarget, stderr)
	}()
	return host, nil
}

// PID 返回 Host 进程 id。
func (h *Host) PID() int {
	return h.pid
}

// Handshake 读取 hello 并写回 ack；成功后创建 Channel。
func (h *Host) Handshake(ctx context.Context) (contracts.HelloMessage, error) {
	hello, err := PerformHandshake(ctx, h.reader, h.stdin, h.cfg.NativeVersion, h.cfg.ClientID)
	if err != nil {
		return contracts.HelloMessage{}, err
	}
	h.channel = NewChannel(h.reader, h.stdin, DefaultAllowlist())
	return hello, nil
}

// Channel 返回握手后的 RPC 连接。
func (h *Host) Channel() (*Channel, error) {
	if h.channel == nil {
		return nil, fmt.Errorf("%w: channel is not initialized", contracts.ErrProtocol)
	}
	return h.channel, nil
}

// CloseInput 关闭 stdin，触发 Host 优雅停止。
func (h *Host) CloseInput() error {
	if h.stdin == nil {
		return nil
	}
	return h.stdin.Close()
}

// Wait 阻塞到子进程退出；可多次调用。
func (h *Host) Wait() (contracts.ExitStatus, error) {
	h.ensureWait()
	<-h.waitDone
	return h.waitRes.status, h.waitRes.err
}

// Terminate 请求进程树终止。
func (h *Host) Terminate() error {
	return terminateProcess(h.pid)
}

// Kill 强制终止进程树。
func (h *Host) Kill() error {
	return killProcess(h.pid)
}

// Close 优雅关闭：EOF → 宽限 → 终止 → 强杀。
func (h *Host) Close(ctx context.Context) (contracts.ExitStatus, error) {
	_ = h.CloseInput()
	if status, err, ok := h.waitWithin(5 * time.Second); ok {
		return status, err
	}
	_ = h.Terminate()
	if status, err, ok := h.waitWithin(3 * time.Second); ok {
		return status, err
	}
	_ = h.Kill()
	h.ensureWait()
	<-h.waitDone
	return h.waitRes.status, h.waitRes.err
}

func (h *Host) waitWithin(timeout time.Duration) (contracts.ExitStatus, error, bool) {
	h.ensureWait()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-h.waitDone:
		return h.waitRes.status, h.waitRes.err, true
	case <-timer.C:
		return contracts.ExitStatus{}, nil, false
	}
}

func (h *Host) ensureWait() {
	h.waitOnce.Do(func() {
		go func() {
			err := h.cmd.Wait()
			result := waitResult{status: contracts.ExitStatus{}, err: err}
			if err == nil {
				result.status.Code = 0
			} else if exitErr, ok := err.(*exec.ExitError); ok {
				result.status.Code = exitErr.ExitCode()
				result.err = nil
			}
			h.waitRes = result
			close(h.waitDone)
		}()
	})
}

func buildEnv(cfg HostConfig) []string {
	settingsFile := strings.TrimSpace(cfg.SettingsFile)
	bootstrapRoot := ""
	if settingsFile == "" && strings.TrimSpace(cfg.DataBaseDir) != "" {
		// ND09 测试只传 DataBaseDir，旧共享 settings owner 却写 HOME；默认必须留在隔离数据根。
		settingsFile = filepath.Join(cfg.DataBaseDir, "native-settings", "setting.json")
		bootstrapRoot = cfg.DataBaseDir
	} else if settingsFile != "" {
		bootstrapRoot = filepath.Dir(filepath.Dir(settingsFile))
	}
	userHome, _ := os.UserHomeDir()
	overrides := nativeSettingsNetworkEnv(settingsFile)
	overrides["ZCODE_NATIVE_USER_HOME"] = userHome
	for key, value := range cfg.Env {
		overrides[strings.ToUpper(key)] = value
	}
	// HostConfig 是根路径权威：继承环境及测试 overlay 都不能把设置根换回原版。
	overrides["ZCODE_NATIVE_SETTINGS_FILE"] = settingsFile
	overrides["ZCODE_NATIVE_BOOTSTRAP_ROOT"] = bootstrapRoot
	overrides["ZCODE_DATA_BASE_DIR"] = cfg.DataBaseDir
	overrides["ZCODE_SERVICE_AUTHORITY_MODE"] = "desktop-local"
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		key := entry
		if index := strings.IndexByte(entry, '='); index >= 0 {
			key = entry[:index]
		}
		if _, replaced := overrides[strings.ToUpper(key)]; replaced {
			continue
		}
		env = append(env, entry)
	}
	for key, value := range overrides {
		if value == "" {
			continue
		}
		env = append(env, key+"="+value)
	}
	return env
}

var nativeProxyScheme = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://`)

// nativeSettingsNetworkEnv 只投影固定原生文件的网络字段；坏文件由 Node schema 拒绝，不打印内容或回落 HOME。
func nativeSettingsNetworkEnv(settingsFile string) map[string]string {
	env := map[string]string{}
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "ZCODE_HTTP_PROXY", "ZCODE_NO_PROXY", "NODE_EXTRA_CA_CERTS", "ZCODE_AGENT_CA_CERT", "SSL_CERT_FILE", "SSL_CERT_DIR", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO"} {
		env[key] = ""
	}
	if !filepath.IsAbs(settingsFile) {
		return env
	}
	for current := settingsFile; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return env
		}
		if filepath.Dir(current) == current {
			break
		}
	}
	home, _ := os.UserHomeDir()
	classicRoot := filepath.Join(home, ".zcode")
	if relative, err := filepath.Rel(classicRoot, settingsFile); err == nil && (relative == "." || !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && relative != ".." && !filepath.IsAbs(relative)) {
		return env
	}
	body, err := os.ReadFile(settingsFile)
	if err != nil {
		return env
	}
	var fields struct {
		Proxy   string `json:"httpProxy"`
		Bypass  string `json:"httpProxyNoProxy"`
		CACerts string `json:"httpProxyCaCertPath"`
	}
	if json.Unmarshal(body, &fields) != nil {
		return env
	}
	if proxy := strings.TrimSpace(fields.Proxy); proxy != "" {
		if !nativeProxyScheme.MatchString(proxy) {
			proxy = "http://" + proxy
		}
		for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "ZCODE_HTTP_PROXY"} {
			env[key] = proxy
		}
	}
	var bypass []string
	for _, item := range strings.Split(fields.Bypass, ",") {
		if item = strings.TrimSpace(item); item != "" {
			bypass = append(bypass, item)
		}
	}
	env["NO_PROXY"], env["ZCODE_NO_PROXY"] = strings.Join(bypass, ","), strings.Join(bypass, ",")
	env["NODE_EXTRA_CA_CERTS"], env["ZCODE_AGENT_CA_CERT"] = strings.TrimSpace(fields.CACerts), strings.TrimSpace(fields.CACerts)
	return env
}
