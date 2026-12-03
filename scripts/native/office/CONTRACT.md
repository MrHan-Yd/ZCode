# Native Office 内容引擎合同

该模块是 `native` 的字节/几何内容适配器，不是第二个 Host 或工作台。公开协议由 `contract.ts` 表达，Go 对应 `internal/contracts/office_*.go` 和 `ports.OfficeEngine`。

- 文件读取与 workspace 身份属于原生预览 owner；本模块只接收已授权字节，不打开用户文件路径。
- documentId 为进程内隔离租约，requestId 关联取消/迟到结果；关闭幂等，不恢复业务状态。
- Word 只运行原版完整排版，返回像素、真实字符/链接/锚点几何。位图不能代替选区/复制语义。
- Excel 显示保存值/样式，不执行宏、公式求值、外部数据或编辑。解压、字符、单元格与页面均有上限。
- `harness` 只为第三方 DOM 排版提供局部只读 surface，不依赖 `packages/ui`、不承载工作台、不使用 WebView。
- adapters 执行 WASM/Chromium/stdio IO；UI harness 消费同一公开模型，不能向 app/Host 写入独立事实。
- 内容进程禁止外部网络、下载、弹窗、导航；只有打包资源可加载。stdout 仅协议，不输出原始文档或诊断。

验收、失败语义和平台边界见 `specs/native-desktop/nd26/README.md`。发行依赖与许可证据随 ND49；本地 `.deps/office` 仅为可再生产物。
