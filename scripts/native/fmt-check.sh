#!/usr/bin/env bash
# 检查原生模块的 gofmt 格式；输出非空即失败。
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "$DIR/../.." && pwd)"
NATIVE="$REPO/apps/zcode-native"

TC="${ZCODE_NATIVE_GOROOT:-$NATIVE/.toolchain/go1.27.3}"
if [ ! -x "$TC/bin/gofmt.exe" ]; then
  TC="$NATIVE/qualification/.toolchain/go1.27.3"
fi
if [ ! -x "$TC/bin/gofmt.exe" ]; then
  echo "未找到固定 Go 1.27.3 工具链：$TC" >&2
  exit 1
fi

cd "$NATIVE"
# 只检查本模块源码目录；跳过 .toolchain 与 qualification 里的嵌套工具链/testdata。
unformatted="$("$TC/bin/gofmt.exe" -l cmd internal)"
if [ -n "$unformatted" ]; then
  echo "以下文件需要 gofmt：" >&2
  echo "$unformatted" >&2
  exit 1
fi
echo "gofmt: OK"
