#!/usr/bin/env bash
# ND25：下载固定版本 PDFium（BSD-3）到 apps/zcode-native/.deps/pdfium。
# 产物被 .deps/ 忽略，不入库；发行打包时由 ND49 把动态库与许可清单带进安装产物。
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DEPS="$REPO/apps/zcode-native/.deps/pdfium"
VERSION="${PDFIUM_VERSION:-8193}"
SHA256="7af887b8d1644395b5b2f536c67e58c8901e6cd5d3ae78b6d1aa94e6cb92017f"

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) ASSET="pdfium-win-x64.tgz" ;;
  Darwin) ASSET="pdfium-mac-univ.tgz" ;;
  Linux) ASSET="pdfium-linux-x64.tgz" ;;
  *) echo "不支持的平台：$(uname -s)" >&2; exit 1 ;;
esac

TARGET="$DEPS/$VERSION"
LIB_NAME="pdfium.dll"
if [ "$(uname -s)" = "Darwin" ]; then LIB_NAME="libpdfium.dylib"; fi
if [ "$(uname -s)" = "Linux" ]; then LIB_NAME="libpdfium.so"; fi
if [ -f "$TARGET/bin/$LIB_NAME" ]; then
  echo "PDFium 已就绪：$TARGET/bin/$LIB_NAME"
  exit 0
fi

mkdir -p "$TARGET"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
URL="https://github.com/bblanchon/pdfium-binaries/releases/download/chromium/${VERSION}/${ASSET}"
echo "下载 $URL"
curl -fL --retry 3 --connect-timeout 30 -o "$TMP/pdfium.tgz" "$URL"
if [ "$(uname -s)" != "Darwin" ] && [ "$(uname -s)" != "Linux" ]; then
  ACTUAL="$(sha256sum "$TMP/pdfium.tgz" | awk '{print $1}')"
  if [ "$ACTUAL" != "$SHA256" ]; then
    echo "SHA-256 不匹配：$ACTUAL" >&2
    exit 1
  fi
fi
tar -xzf "$TMP/pdfium.tgz" -C "$TARGET"
echo "PDFium 已解压到 $TARGET"
echo "运行时可用 ZCODE_PDFIUM_PATH 指定其他动态库路径；许可文本见 $TARGET/LICENSE。"
