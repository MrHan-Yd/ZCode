// 本地 fork 的 CLI 不解析/剥离 userselect 文本块里的 comment 字段，批注会随现有引用通道
// 原样进入模型输入；因此不需要额外的 runtime/capabilities 查询，入口只受调用方 enabled 控制。
// 保留官方同名 API 形状，便于以后补齐能力声明时替换实现。
export function useSelectionCommentSupport(
  _workspacePath: string,
  _workspaceIdentity: string | undefined,
  enabled: boolean,
): boolean {
  return enabled;
}
