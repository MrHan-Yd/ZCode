/**
 * 实验特性总开关：Worktree 会话 + 变更请求面板。
 *
 * 当前先隐藏全部用户入口，实现、协议与服务保持可用；后续完善后改成 true 即可恢复。
 * 关闭时：
 * - composer 不渲染 Worktree 开关，已持久化的草稿开关也不会触发 worktree 创建；
 * - 会话标题栏不渲染变更请求入口；
 * - 侧栏里残留的 change-request tab 不参与可见性计算，不会被渲染。
 */
export const WORKTREE_CHANGE_REQUEST_ENABLED = false;
