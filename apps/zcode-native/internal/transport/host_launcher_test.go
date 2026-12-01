package transport

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveHostPathsEnvOverride(t *testing.T) {
	t.Setenv("ZCODE_NATIVE_HOST_RUNTIME", "/runtime/node")
	t.Setenv("ZCODE_NATIVE_HOST_BUNDLE", "/bundle/index.cjs")
	runtimePath, bundlePath := ResolveHostPaths("", "")
	if runtimePath != "/runtime/node" || bundlePath != "/bundle/index.cjs" {
		t.Fatalf("env 覆盖应优先: %q %q", runtimePath, bundlePath)
	}
}

func TestResolveHostPathsFromWorkingDir(t *testing.T) {
	t.Setenv("ZCODE_NATIVE_HOST_RUNTIME", "")
	t.Setenv("ZCODE_NATIVE_HOST_BUNDLE", "")
	workingDir := t.TempDir()
	runtimePath := filepath.Join(workingDir, "bin", "host", "runtime", hostRuntimeName())
	bundlePath := filepath.Join(workingDir, "bin", "host", "bundle", "index.cjs")
	for _, file := range []string{runtimePath, bundlePath} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatalf("创建目录失败: %v", err)
		}
		if err := os.WriteFile(file, []byte("stub"), 0o644); err != nil {
			t.Fatalf("写入文件失败: %v", err)
		}
	}
	gotRuntime, gotBundle := ResolveHostPaths("", workingDir)
	if gotRuntime != runtimePath || gotBundle != bundlePath {
		t.Fatalf("应解析到工作目录下 bin/host: %q %q", gotRuntime, gotBundle)
	}
}

func TestResolveHostPathsMissing(t *testing.T) {
	t.Setenv("ZCODE_NATIVE_HOST_RUNTIME", "")
	t.Setenv("ZCODE_NATIVE_HOST_BUNDLE", "")
	gotRuntime, gotBundle := ResolveHostPaths("", t.TempDir())
	if gotRuntime != "" || gotBundle != "" {
		t.Fatalf("缺失时应返回空串: %q %q", gotRuntime, gotBundle)
	}
}
