//go:build integration

package pdfium

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

func requirePDFHostEnv(t *testing.T) (runtimePath, bundlePath, version string) {
	t.Helper()
	runtimePath = os.Getenv("ZCODE_NATIVE_HOST_RUNTIME")
	bundlePath = os.Getenv("ZCODE_NATIVE_HOST_BUNDLE")
	version = os.Getenv("ZCODE_NATIVE_VERSION")
	if runtimePath == "" || bundlePath == "" || version == "" {
		t.Skip("set ZCODE_NATIVE_HOST_RUNTIME/BUNDLE/VERSION to run the bridge integration test")
	}
	return runtimePath, bundlePath, version
}

// TestPDFRealHost 验证 ND25 公开数据面：真实隔离 Host 的 file.stat /
// file.readFileRange 读取 PDF，再由本地 PDFium 渲染与提取文本。
func TestPDFRealHost(t *testing.T) {
	runtimePath, bundlePath, version := requirePDFHostEnv(t)
	host, err := transport.StartHost(transport.HostConfig{
		RuntimePath: runtimePath, BundlePath: bundlePath,
		WorkingDir: t.TempDir(), DataBaseDir: t.TempDir(),
		NativeVersion: version, ClientID: "native-nd25-pdf",
	})
	if err != nil {
		t.Fatalf("start host: %v", err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := host.Handshake(ctx); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	if err := channel.WaitInitialize(ctx); err != nil {
		t.Fatalf("wait initialize: %v", err)
	}
	fileClient, err := transport.NewFileClient(channel)
	if err != nil {
		t.Fatalf("file client: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.pdf")
	data := buildTestPDF()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}
	stat, err := fileClient.StatFile(ctx, path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if stat.Size != int64(len(data)) {
		t.Fatalf("stat size = %d, want %d", stat.Size, len(data))
	}
	read, err := fileClient.ReadFileRange(ctx, path, 0, contracts.PDFRangeChunkBytes)
	if err != nil {
		t.Fatalf("readFileRange: %v", err)
	}
	if len(read) != len(data) || string(read) != string(data) {
		t.Fatalf("range 字节不一致: got %d want %d", len(read), len(data))
	}

	engine := NewEngine()
	if !engine.Available() {
		t.Skip("未找到 PDFium 动态库；先运行 scripts/native/fetch-pdfium.sh")
	}
	doc, err := engine.Open(ctx, ports.PDFSource{Path: path, Size: stat.Size, Data: read})
	if err != nil {
		t.Fatalf("open pdf: %v", err)
	}
	defer doc.Close()
	if doc.PageCount() != 2 {
		t.Fatalf("page count = %d", doc.PageCount())
	}
	bitmap, err := doc.RenderPage(ctx, 0, 1)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(bitmap.Pix) == 0 {
		t.Fatal("render returned empty bitmap")
	}
	text, err := doc.PageText(ctx, 0)
	if err != nil {
		t.Fatalf("text: %v", err)
	}
	if got := contracts.PDFSelectedText(text.Chars, 0, len(text.Chars)-1); got == "" {
		t.Fatal("text layer is empty")
	}
}
