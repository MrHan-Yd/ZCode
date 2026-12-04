package contentengine

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain 以同一个正式测试二进制充当受控 helper/child，不依赖真实 Chromium 的退出速度。
func TestMain(m *testing.M) {
	if role := os.Getenv("ZCODE_CONTENTENGINE_TEST_ROLE"); role != "" {
		if err := runProcessFixture(role); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runProcessFixture(role string) error {
	conn, err := net.Dial("tcp", os.Getenv("ZCODE_CONTENTENGINE_TEST_CONTROL"))
	if err != nil {
		return err
	}
	defer conn.Close()
	fmt.Fprintln(conn, role)
	control := bufio.NewReader(conn)
	if role == "child" {
		_, err = control.ReadString('\n')
		return err
	}
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), "ZCODE_CONTENTENGINE_TEST_ROLE=child")
	if err := child.Start(); err != nil {
		return err
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	input := bufio.NewScanner(os.Stdin)
	for input.Scan() {
		var request struct {
			ID     string `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(input.Bytes(), &request); err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "{\"id\":%q,\"result\":{}}\n", request.ID)
		if request.Method == "shutdown" || request.Method == "detach" {
			fmt.Fprintln(conn, "response")
			if request.Method == "shutdown" {
				// shutdown 应先看到 stdin EOF，再模拟 response/EOF 与物理退出之间的清理阶段。
				for input.Scan() {
				}
			}
			if err := os.Stdout.Close(); err != nil {
				return err
			}
			fmt.Fprintln(conn, "stdout-eof")
			if _, err := control.ReadString('\n'); err != nil {
				return err
			}
			if err := child.Wait(); err != nil {
				return err
			}
			fmt.Fprintln(conn, "child-exited")
			_, err := control.ReadString('\n')
			return err
		}
	}
	return input.Err()
}

func TestCloseWaitsForPhysicalParentAndChildExit(t *testing.T) {
	for _, method := range []string{"shutdown", "detach"} {
		t.Run(method, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("ZCODE_CONTENTENGINE_TEST_NODE", executable)
			t.Setenv("ZCODE_CONTENTENGINE_TEST_HELPER", executable)
			engine := New(Config{
				NodeEnv: "ZCODE_CONTENTENGINE_TEST_NODE", HelperEnv: "ZCODE_CONTENTENGINE_TEST_HELPER",
				Env: []string{"ZCODE_CONTENTENGINE_TEST_ROLE=parent", "ZCODE_CONTENTENGINE_TEST_CONTROL=" + listener.Addr().String()},
			})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := engine.Call(ctx, "ping", nil, nil); err != nil {
				t.Fatal(err)
			}
			engine.mu.Lock()
			cmd := engine.cmd
			engine.mu.Unlock()
			connections := map[string]net.Conn{}
			readers := map[string]*bufio.Reader{}
			for range 2 {
				if tcp, ok := listener.(*net.TCPListener); ok {
					_ = tcp.SetDeadline(time.Now().Add(10 * time.Second))
				}
				conn, err := listener.Accept()
				if err != nil {
					t.Fatal(err)
				}
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				reader := bufio.NewReader(conn)
				role, err := reader.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				role = strings.TrimSpace(role)
				connections[role], readers[role] = conn, reader
			}
			defer func() {
				// 即使断言失败也释放自有进程的栅栏，再等待回收，不遗留 helper/child。
				fmt.Fprintln(connections["child"], "release")
				fmt.Fprintln(connections["parent"], "release-child\nrelease-parent")
				engine.Close()
				for _, conn := range connections {
					_ = conn.Close()
				}
			}()
			if method == "detach" {
				if _, err := engine.Call(ctx, method, nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			closed := make(chan struct{})
			if method == "shutdown" {
				go func() { engine.Close(); close(closed) }()
			}
			for _, want := range []string{"response", "stdout-eof"} {
				line, err := readers["parent"].ReadString('\n')
				if err != nil || strings.TrimSpace(line) != want {
					t.Fatalf("helper phase %q: %q, %v", want, line, err)
				}
			}
			if method == "detach" {
				// 先观察旧代际已经失效，再 Close，保证验证的不是仅等待当前 cmd。
				for {
					engine.mu.Lock()
					detached := engine.cmd == nil
					engine.mu.Unlock()
					if detached {
						break
					}
					if ctx.Err() != nil {
						t.Fatal("stdout EOF did not invalidate the generation")
					}
					runtime.Gosched()
				}
				go func() { engine.Close(); close(closed) }()
			}
			repeated := make(chan struct{})
			go func() { engine.Close(); close(repeated) }()
			// 时间仅作失败上界；退出顺序由 IPC 栅栏决定，绝不靠 sleep 释放文件锁。
			select {
			case <-closed:
				t.Fatal("Close returned after response/stdout EOF while helper and child still held at exit barriers")
			case <-repeated:
				t.Fatal("concurrent Close skipped the physical exit barrier")
			case <-time.After(100 * time.Millisecond):
			}
			fmt.Fprintln(connections["child"], "release")
			fmt.Fprintln(connections["parent"], "release-child")
			line, err := readers["parent"].ReadString('\n')
			if err != nil || strings.TrimSpace(line) != "child-exited" {
				t.Fatalf("parent killed before child cleanup: %q, %v", line, err)
			}
			select {
			case <-closed:
				t.Fatal("Close returned before parent physical exit")
			default:
			}
			fmt.Fprintln(connections["parent"], "release-parent")
			select {
			case <-closed:
			case <-ctx.Done():
				t.Fatal("Close did not finish after parent exit")
			}
			select {
			case <-repeated:
			case <-ctx.Done():
				t.Fatal("concurrent Close did not finish after parent exit")
			}
			if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
				t.Fatalf("Close did not join successful cmd.Wait: %v", cmd.ProcessState)
			}
			t.Log("response → stdout EOF → child exited → parent exited/Wait → Close returned")
		})
	}
}

func TestCloseWithoutStartIsConcurrentAndIdempotent(t *testing.T) {
	engine := New(Config{})
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(engine.Close)
	}
	workers.Wait()
	if _, err := engine.Call(context.Background(), "ping", nil, nil); err == nil {
		t.Fatal("closed engine admitted a new request")
	}
}
