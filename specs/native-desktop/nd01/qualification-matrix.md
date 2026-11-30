# ND01 资格验证矩阵

执行日期：2026-11-30。环境：Windows 11 build 26200，x64，当前显示 96 DPI（100%），Go 1.27.3，MyGo v0.10.0。

运行方式：项目内 `go-nd01.sh`；终端用例设置 `MYGO_GHOSTTY_VT` 指向固定 `ghostty-vt.dll`。所有用例位于 `apps/zcode-native/qualification/`。

| ID  | 场景              | 实际结果                                                                                                          | 状态                     |
| --- | ----------------- | ----------------------------------------------------------------------------------------------------------------- | ------------------------ |
| TC1 | Go 1.27.3 并存    | `go1.27.3`；全局 `go` 仍为 1.26.4；`GOTOOLCHAIN=local`                                                            | passed                   |
| TC2 | MyGo v0.10.0 固定 | `go.sum` 记录 v0.10.0；依赖可从项目内缓存构建                                                                     | passed                   |
| TC3 | 原生构建          | `smoke.exe` 16,632,320 字节；`go build` 退出 0                                                                    | passed                   |
| S1  | 无 WebView 窗口   | 标题 `ND01 Smoke`；加载 `d3d11.dll`；仅 `conhost.exe` 子进程；无 WebView2/Chromium                                | passed                   |
| S2  | 冷启动 / 空壳内存 | 3 次首窗 955 / 1069 / 786 ms；Working Set 42.7 / 45.4 / 42.3 MB；Private 70.9 / 71.7 / 70.1 MB；线程 24 / 29 / 24 | passed（单机样本）       |
| I1  | 组合期间 Enter    | `Compose("中")` 后 Enter 提交 0 次；`Type("中")` 后 Enter 提交 1 次                                               | passed                   |
| I2  | 快捷键与组合      | 普通键在组合期间不触发；Ctrl 组合键会被框架转发，产品层必须用 `Composing()` 拦截                                  | passed（需应用层 guard） |
| I3  | Unicode 草稿      | `中文😀／＠＄＃；` 原样保留；`TextCaret` 可用                                                                     | passed                   |
| V1  | 10,000 行虚拟列表 | 首帧构建 24 行；10 次滚动后仍 24 行；可见文本 24 条                                                               | passed                   |
| V2  | 流式更新          | 1,001 行、50 次更新；单帧构建 22 行；草稿未被覆盖                                                                 | passed                   |
| T1  | Ghostty 库        | 加载固定 `ghostty-vt.dll`；路径可追踪；SHA-256 匹配                                                               | passed                   |
| T2  | ConPTY 启动/输出  | `cmd /c echo` 退出 0；1 MB + CJK/emoji 用时约 1.2–1.5 s，历史 1,101,020 字节                                      | passed                   |
| T3  | Ctrl+C 输入送达   | `cmd /c pause` 收到 `0x03` 并退出（退出码 0）                                                                     | passed                   |
| T4  | Ctrl+C 中断程序   | `ping -n 30` 在 `0x03` 后 3 s 仍未停止；`Send` 和视图按键路径均复现                                               | **failed（已知缺口）**   |
| A1  | 可访问性树        | 标题 `RoleHeading`、搜索框 `RoleTextField` 且可聚焦、按钮 `RoleButton`                                            | passed（headless）       |
| A2  | live region       | `c.Announce` 文本被 `Tester.Announcements` 读取                                                                   | passed（headless）       |
| S3  | 缩放几何          | scale 1.0/1.5/2.0 时图像为 400×300 / 600×450 / 800×600；DIP 命中测试不变                                         | passed（headless）       |
| I5  | 文件拖放          | 两个路径按顺序送达 Drop 目标                                                                                      | passed（headless）       |
| V3  | 可变行高树列表    | 10,000 节点首帧构建 13 行；10 次滚动后仍 13 行                                                                    | passed（headless）       |
| T5  | OSC 52 剪贴板写   | 程序 OSC 52 写入经视图进入剪贴板；`NoClipboardWrite` 阻断                                                         | passed（headless）       |
| B0  | B01–B03 样本集    | 8 个静态样本 + 测试生成的 DOCX/XLSX/PPTX/PDF；zip 部件、XML 标记、PDF xref/EOF 结构校验通过                      | passed（结构，非保真）   |

## 关键结论

1. **原生窗口与渲染可用**：D3D11、无浏览器引擎、首窗约 0.8–1.1 s、空壳 Private 约 70 MB。这是 MyGo 框架加最小视图，不是 ZCode 完整产品，不能当作最终内存结果。
2. **输入法接口存在但需产品层 guard**：组合期间 Enter 由框架拦截；Ctrl 组合键仍会到达快捷键，聊天 composer 必须在处理发送前检查 `Composing()`，否则会在选词阶段发送。
3. **虚拟列表有界**：10,000 行只构建可见区，流式更新也只重建可见行；长聊天可用，但真实变量行高、图片、表格仍需在 P1 用合成历史验证。
4. **终端可用但 Ctrl+C 有缺口**：ConPTY 启动、输出、Unicode、1 MB 输出通过；`0x03` 能作为输入送达（`pause` 响应），但不会中断 `ping` 这类控制台程序。该缺口已在 `TestConPTYCtrlCGap` 锁定，若上游修复测试会失败并提示更新记录。ZCode 终端“停止当前命令”不能在此版本上直接放行。OSC 52 解析与视图写入路径已用 `TestOSC52ClipboardWrite` 验证，但它不触达真实系统剪贴板。
5. **可访问性树结构可读**：角色、名称、焦点和公告可被测试器读取，但真实 Narrator/NVDA 朗读、焦点环和选区仍需手动验证。
6. **缩放与拖放只验证了框架路径**：`SetScale` 下的 DIP 几何、命中测试与设备像素换算通过，外部文件拖放能送达原生目标；真实 150%/200% 显示器、混合缩放、跨屏拖动和系统级拖放仍未执行。
7. **B01–B03 样本合同已建立，但实物保真未验证**：静态网页/图形/公式样本和生成的 DOCX/XLSX/PPTX/PDF 已通过结构校验，验收维度与对照方法已落盘；内嵌 Chromium/CEF 探针和原版参考采集尚未建立，所有保真项仍为 `blocked`。

## 未执行

- 真实 Microsoft Pinyin 组合、候选窗定位、取消和焦点切换。
- 150%/200% DPI、多显示器、混合缩放、跨屏拖动（S3 只验证缩放几何，不代表真实显示器）。
- Narrator/NVDA 实读、键盘焦点可见性、高对比主题。
- 系统剪贴板（文本/图片）、文件拖放、终端宽字符选区与 OSC 52 的真实系统动作（I5/T5 只覆盖 headless 路径）。
- CEF/Chromium、PDF/Office/Mermaid 的实物保真；样本与验收合同见 [内容保真合同](content-fidelity.md)。
- 原版同场景性能基线与 5 轮交替对比。

未执行项保持 planned，不因本表局部通过而提升为通过。
