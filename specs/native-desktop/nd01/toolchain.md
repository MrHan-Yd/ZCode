# ND01 工具链固定与隔离

本轮不升级全局 Go，不修改根 `mise.toml`，不把工具链写进 `main`。所有下载和缓存位于 `apps/zcode-native/qualification/.toolchain/`，该目录由 `apps/zcode-native/qualification/.gitignore` 排除。

## 固定版本

| 组件          | 版本/来源                                                                              | 校验                                                                                        |
| ------------- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| Go            | `go1.27.3.windows-amd64.zip`，`https://go.dev/dl/`                                     | SHA-256 `f26081f438319757f8a1b46d7d0b2c5ec7583d4038e485e0aa725cfde7885fff`，79,010,309 字节 |
| MyGo          | `github.com/egoist/mygo v0.10.0`                                                       | `go.sum` 记录，不重写版本                                                                   |
| libghostty-vt | `ghostty-vt.dll`，MyGo `mygo-plugin.json` 的 `windows-amd64`                           | SHA-256 `53e8e2dd979702e8f2c48107af19be5a76efc2e88eb7cf1097218e899665da41`，2,173,952 字节  |
| Ghostty 源    | `https://github.com/ghostty-org/ghostty/tree/befcdfd2c3a1cb24d9ec886e93c95b2b5daa7028` | MyGo 固定构建来源                                                                           |
| 原版基线      | ZCode 4.1.3 `f78689fd243dc02be37e38d6b34afa2137bdb4ac`                                 | 只读参照                                                                                    |

Go 的官方 `go.mod` 要求 `go 1.27.3`；MyGo 为纯 Go、无 cgo。Ghostty 库由 MyGo 构建并按 SHA-256 校验，Windows 终端使用 ConPTY。

## 目录与隔离

```text
apps/zcode-native/qualification/.toolchain/          # 忽略，不入库
  go1.27.3/                            # 官方 zip 解压的 GOROOT
  go-nd01.sh                           # 只影响本进程的包装器
  natives/ghostty-vt.dll               # 固定版本终端库
  gopath/ gomodcache/ gocache/         # 项目内缓存
  bin/smoke.exe                        # 构建产物
```

本机全局 `GOROOT` 为 `D:\GO`，所以直接运行解压出的 `go.exe` 会误用旧 GOROOT。包装器显式设置 `GOROOT`、`GOTOOLCHAIN=local`，并把 `GOPATH`/`GOMODCACHE`/`GOCACHE` 指向项目内：

```bash
BASE=apps/zcode-native/qualification/.toolchain
export GOROOT="$PWD/$BASE/go1.27.3"
export GOTOOLCHAIN=local
export GOPATH="$PWD/$BASE/gopath"
export GOMODCACHE="$PWD/$BASE/gomodcache"
export GOCACHE="$PWD/$BASE/gocache"
"$GOROOT/bin/go.exe" version
```

## 获取与校验

```bash
# 1. 下载官方归档并校验 SHA-256
cd apps/zcode-native/qualification/.toolchain
curl -L --fail -o go1.27.3.windows-amd64.zip \
  https://go.dev/dl/go1.27.3.windows-amd64.zip
sha256sum go1.27.3.windows-amd64.zip
# 期望 f26081f438319757f8a1b46d7d0b2c5ec7583d4038e485e0aa725cfde7885fff

# 2. 解压（Git Bash 的 GNU tar 不认 zip，使用 PowerShell）
powershell.exe -NoProfile -Command \
  "Expand-Archive -LiteralPath '<abs>/go1.27.3.windows-amd64.zip' -DestinationPath '<abs>/extract' -Force"
mv extract/go go1.27.3 && rmdir extract

# 3. 验证
./go-nd01.sh version   # go version go1.27.3 windows/amd64
./go-nd01.sh env GOROOT GOTOOLCHAIN GOVERSION
```

终端库同样从固定 URL 下载到 `natives/` 并校验：

```bash
curl -L --fail -o natives/ghostty-vt.dll \
  https://github.com/egoist/mygo/releases/download/libghostty-vt-befcdfd2c3a1/libghostty-vt-windows-amd64.dll
sha256sum natives/ghostty-vt.dll
# 期望 53e8e2dd979702e8f2c48107af19be5a76efc2e88eb7cf1097218e899665da41
```

运行终端测试时用 `MYGO_GHOSTTY_VT` 指定项目内文件，避免 `go test` 去用户缓存下载：

```bash
MYGO_GHOSTTY_VT="$PWD/apps/zcode-native/qualification/.toolchain/natives/ghostty-vt.dll" \
  bash -c 'cd apps/zcode-native/qualification && ./.toolchain/go-nd01.sh test ./...'
```

## 离线与全局影响

- 首次 `go mod tidy` 通过 `https://proxy.golang.org` 拉取 MyGo 与依赖；之后 `GOPROXY=off` 可构建 qualification 模块。
- 全局 `go` 仍为 1.26.4；本轮未执行 `go install`、未升级全局工具链、未修改根 `mise.toml`。
- `mise` 已安装但仓库 `mise.toml` 未 trust；本轮不使用 mise 管理 Go，避免改根配置。
- 下载的 zip 和解压目录均为可再生产物，不提交；固定 URL 与 SHA-256 足以重建。
- 未在干净机器复现 Windows 以外的平台；macOS/Linux 的 Go/MyGo/Ghostty 组合留给后续平台门禁。
