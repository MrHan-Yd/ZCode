# ND01 线程、所有权与首次测量

## MyGo 的线程模型

依据 MyGo v0.10.0 官方架构文档（[Threading model](https://github.com/egoist/mygo/blob/v0.10.0/docs/architecture.md#threading-model)）：

1. Go 主 goroutine 通过 `runtime.LockOSThread` 固定在主线程；`App.Run` 必须在主线程调用，并阻塞在原生事件循环。
2. 所有平台方法在主线程调用，所有 handler 回调也在主线程同步执行。
3. 每个公开方法可从任意 goroutine 调用；`postMain` 把工作排队到主线程，`onMain` 在主线程直接执行或等待，`await` 在主线程会泵原生事件。
4. 事件监听器在主线程同步运行；IPC 调用在自己的 goroutine 上，因此可以阻塞。
5. 文件 watch 使用独立 goroutine，不占主线程。

原生 UI 的视图函数每帧从应用状态重建；视图和事件回调都在主线程。任何磁盘、网络、模型或长计算都不能同步阻塞视图/回调。

## ZCode 映射

```text
原生窗口 / OS / 输入
  └─ 主线程：视图重建、焦点、布局、草稿、pending overlay
       └─ 构造命令（冻结 workspace identity + session + commandId）
            └─ transport goroutine：严格校验、取消、ACK 前通知屏障
                 └─ 窗口级 Host：attachment、owner/lease、跨 Host 路由
                      └─ CLI CommandInbox：admission、幂等、accepted queue
                           └─ Agent/服务：执行、权限、持久化、工具、工作流
                                └─ 权威事件 → snapshot/delta
                                     └─ postMain → 主线程只读投影对账
```

- 主线程只拥有未提交草稿、布局、焦点和 pending overlay；accepted 输入和队列归 CLI。
- 网络、磁盘、模型、工具和 Host/ CLI 进程在各自 goroutine/进程；结果通过 `postMain` 回主线程，视图不在回调里等待。
- 终端输入队列由 MyGo 自己的 goroutine 写入 ConPTY，不阻塞主线程。
- 文件 watch、附件读取和终端输出分别有独立所有者；关闭视图不等于停止任务，真正 quit 才按顺序解除 attachment、结算并退出。

## 首次测量（空壳，不是完整产品）

| 指标          | 3 次运行              |
| ------------- | --------------------- |
| 首窗可见      | 955 / 1069 / 786 ms   |
| Working Set   | 42.7 / 45.4 / 42.3 MB |
| Private Bytes | 70.9 / 71.7 / 70.1 MB |
| 线程          | 24 / 29 / 24          |
| 句柄          | 412 / 418 / 412       |
| 子进程        | 仅 `conhost.exe`      |
| 渲染模块      | `d3d11.dll`           |

这些数字只证明最小原生窗口的框架开销，不能外推为 ZCode 完整工作台、Node Host/CLI、终端、文档或 Chromium 后端的总占用。按性能基线口径，必须把 UI、Host/CLI、工具子进程、终端 native 库和内容后端分别计入。

## 已观察到的实现约束

- `ui.NewTester` 可在无窗口下确定性运行 IME、快捷键、列表和可访问性用例，适合 P1 的回归，但不能替代真实系统 IME/DPI/屏幕阅读器。
- 组合期间普通键被框架拦住，Ctrl 组合键仍会到达快捷键；产品层必须在发送前检查 `Composing()`。
- 虚拟列表只构建可见行：10,000 行首帧 24 行，1,001 行流式每帧 22 行；真实变量行高和富内容仍需 P1 用合成历史验证。
- 终端 1 MB 输出约 1.2–1.5 s，历史 1,101,020 字节；`Send(0x03)` 能作为输入送达，清除继承的 ignore 属性后可中断 `ping`（0xC000013A），见 [验证矩阵](qualification-matrix.md#关键结论)。
- 主线程阻塞测试尚未接入真实 ZCode 服务；ND04/ND05 需要验证取消、背压和 ACK 屏障，不能只看单个框架调用。

## 未建立

- 原生 ZCode 窗口、Host 桥、V4 编解码和投影尚未实现。
- 原生空壳/列表/终端三场景最小基线已建立（各 5 轮，见 [最小性能基线](performance.md)）；原版同场景驱动与完整 5 轮交替对比尚未建立。
- macOS/Linux 的线程与输入模型未验证。
