package browser

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// BridgeHandler 是回环控制桥的业务处理端口；实现由 app.BrowserController 提供。
type BridgeHandler interface {
	ListBrowserBackends(ctx context.Context) (json.RawMessage, error)
	ExecuteBrowserCommand(ctx context.Context, request json.RawMessage) (json.RawMessage, error)
}

// Bridge 是 Host → 原生浏览器的认证回环控制口。
//
// 只监听 127.0.0.1，token 由 Go 生成并通过 Host 环境变量传入；不保存 tab 或命令状态，
// 也不对外暴露页面能力。
type Bridge struct {
	listener net.Listener
	server   *http.Server
	token    string
	url      string
}

const (
	bridgeListBodyLimit    = 1 << 20
	bridgeExecuteBodyLimit = 4 << 20
	bridgeRequestTimeout   = 30 * time.Second
)

// StartBridge 启动回环控制口；端口由系统分配。
func StartBridge(handler BridgeHandler) (*Bridge, error) {
	if handler == nil {
		return nil, fmt.Errorf("浏览器控制桥缺少处理器")
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("生成浏览器控制令牌失败: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("启动浏览器控制桥失败: %w", err)
	}
	bridge := &Bridge{
		listener: listener,
		token:    hex.EncodeToString(tokenBytes),
		url:      fmt.Sprintf("http://%s", listener.Addr().String()),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/list", bridge.wrap(handler, "list", bridgeListBodyLimit))
	mux.HandleFunc("/execute", bridge.wrap(handler, "execute", bridgeExecuteBodyLimit))
	bridge.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		_ = bridge.server.Serve(listener)
	}()
	return bridge, nil
}

func (b *Bridge) wrap(handler BridgeHandler, kind string, limit int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeBridgeError(w, http.StatusUnsupportedMediaType, "浏览器控制请求必须为 JSON")
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+b.token)) != 1 {
			writeBridgeError(w, http.StatusUnauthorized, "浏览器控制鉴权失败")
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
		if err != nil {
			writeBridgeError(w, http.StatusBadRequest, "读取浏览器控制请求失败")
			return
		}
		if int64(len(body)) > limit {
			writeBridgeError(w, http.StatusRequestEntityTooLarge, "浏览器控制请求超过上限")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), bridgeRequestTimeout)
		defer cancel()
		var result json.RawMessage
		if kind == "list" {
			result, err = handler.ListBrowserBackends(ctx)
		} else {
			if !json.Valid(body) {
				writeBridgeError(w, http.StatusBadRequest, "浏览器控制请求不是 JSON")
				return
			}
			result, err = handler.ExecuteBrowserCommand(ctx, append(json.RawMessage(nil), body...))
		}
		if err != nil {
			writeBridgeError(w, http.StatusBadGateway, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":` + string(result) + `}`))
	}
}

func writeBridgeError(w http.ResponseWriter, status int, message string) {
	payload, _ := json.Marshal(map[string]any{"error": map[string]string{"message": message}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// Endpoint 返回控制口地址与 token；只会交给本窗口 Host 子进程的环境变量。
func (b *Bridge) Endpoint() (string, string) {
	return b.url, b.token
}

// Close 幂等关闭控制口。
func (b *Bridge) Close() {
	if b == nil || b.server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = b.server.Shutdown(ctx)
}
