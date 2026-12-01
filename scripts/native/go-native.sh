#!/usr/bin/env bash
# ND02 项目内 Go 工具链包装器：只影响本进程，不修改全局 go/GOROOT。
# 优先使用 apps/zcode-native/.toolchain，回退到 ND01 qualification 的固定工具链。
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
NATIVE="$REPO/apps/zcode-native"

TC="${ZCODE_NATIVE_GOROOT:-$NATIVE/.toolchain/go1.27.3}"
if [ ! -x "$TC/bin/go.exe" ]; then
  TC="$NATIVE/qualification/.toolchain/go1.27.3"
fi
if [ ! -x "$TC/bin/go.exe" ]; then
  echo "未找到固定 Go 1.27.3 工具链：$TC" >&2
  exit 1
fi

export GOROOT="$TC"
export GOTOOLCHAIN=local
export GOPATH="${ZCODE_NATIVE_GOPATH:-$NATIVE/.toolchain/gopath}"
if [ -n "${ZCODE_NATIVE_GOMODCACHE:-}" ]; then
  export GOMODCACHE="$ZCODE_NATIVE_GOMODCACHE"
elif [ -d "$NATIVE/.toolchain/gomodcache" ]; then
  export GOMODCACHE="$NATIVE/.toolchain/gomodcache"
else
  # 复用 ND01 已下载的模块缓存，避免重复联网。
  export GOMODCACHE="$NATIVE/qualification/.toolchain/gomodcache"
fi
export GOCACHE="${ZCODE_NATIVE_GOCACHE:-$NATIVE/.toolchain/gocache}"
export GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}"

mkdir -p "$GOPATH" "$GOMODCACHE" "$GOCACHE"

cd "$NATIVE"
exec "$TC/bin/go.exe" "$@"
