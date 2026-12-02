//go:build integration

package transport

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

// TestMediaPreviewRealHost 验证 ND24 公开数据面：file.readMediaPreview 与
// media-preview.prepare 在真实隔离 Host 上的严格解码。
func TestMediaPreviewRealHost(t *testing.T) {
	runtimePath, bundlePath, version := requireHostEnv(t)
	host, err := StartHost(HostConfig{
		RuntimePath: runtimePath, BundlePath: bundlePath,
		WorkingDir: t.TempDir(), DataBaseDir: t.TempDir(),
		NativeVersion: version, ClientID: "native-nd24-media",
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
	fileClient, err := NewFileClient(channel)
	if err != nil {
		t.Fatalf("file client: %v", err)
	}
	mediaClient, err := NewMediaPreviewClient(channel)
	if err != nil {
		t.Fatalf("media client: %v", err)
	}

	dir := t.TempDir()
	pngData, err := base64.StdEncoding.DecodeString(
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	pngPath := filepath.Join(dir, "pixel.png")
	if err := os.WriteFile(pngPath, pngData, 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	preview, err := fileClient.ReadMediaPreview(ctx, pngPath, 0)
	if err != nil {
		t.Fatalf("readMediaPreview: %v", err)
	}
	if preview.MediaType != "image/png" || len(preview.Data) != len(pngData) ||
		preview.TotalBytes != int64(len(pngData)) {
		t.Fatalf("图片预览 = mediaType=%q bytes=%d total=%d",
			preview.MediaType, len(preview.Data), preview.TotalBytes)
	}

	videoPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(videoPath, []byte("not-a-real-video"), 0o644); err != nil {
		t.Fatalf("write mp4: %v", err)
	}
	preparation, err := mediaClient.PrepareMediaPreview(ctx, videoPath, contracts.PreviewMediaVideo)
	if err != nil {
		t.Fatalf("prepare media: %v", err)
	}
	if preparation.MediaType != "video/mp4" {
		t.Fatalf("媒体准备 = %+v", preparation)
	}
	if preparation.Kind != contracts.MediaPreviewInline && preparation.Kind != contracts.MediaPreviewLocalURL {
		t.Fatalf("本地媒体应返回 local-url 或 inline: %+v", preparation)
	}
	if preparation.PreviewID != "" {
		if err := mediaClient.ReleaseMediaPreview(ctx, preparation.PreviewID); err != nil {
			t.Fatalf("release media: %v", err)
		}
	}
}
