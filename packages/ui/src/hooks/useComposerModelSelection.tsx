import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  composerModelSelectionScopeKey,
  createComposerModelSelectionPort,
  type ComposerModelSelectionPort,
  type ComposerModelSelectionReader,
  type ComposerModelSelectionScope,
} from "@/v4/composer/composerModelSelectionPort.js";

const ComposerModelSelectionContext = createContext<ComposerModelSelectionPort | null>(null);

export function ComposerModelSelectionProvider({ children }: { children: ReactNode }) {
  const [port] = useState(createComposerModelSelectionPort);
  return (
    <ComposerModelSelectionContext.Provider value={port}>
      {children}
    </ComposerModelSelectionContext.Provider>
  );
}

export function useRegisterComposerModelSelection(
  scope: ComposerModelSelectionScope,
  read: ComposerModelSelectionReader,
  enabled = true,
): void {
  const port = useContext(ComposerModelSelectionContext);
  const key = composerModelSelectionScopeKey(scope);
  const binding = useRef({ key, read, enabled });
  binding.current = { key, read, enabled };
  useLayoutEffect(() => {
    if (!port || !enabled) return;
    // 只注册读取原 owner 的函数；切 scope 的 render 到清理之间不能读到下一会话的值。
    return port.register(scope, () => {
      const current = binding.current;
      return current.enabled && current.key === key ? current.read() : null;
    });
  }, [port, key, enabled]);
}

export function useComposerModelSelectionReader(
  scope: ComposerModelSelectionScope,
): ComposerModelSelectionReader | undefined {
  const port = useContext(ComposerModelSelectionContext);
  const key = composerModelSelectionScopeKey(scope);
  const read = useCallback(() => port?.read(scope) ?? null, [port, key]);
  return port ? read : undefined;
}

/**
 * 是否向只读端口注册当前 Composer 的模型选择。
 *
 * 端口已经按 session/workspace scope 隔离，不能再把 pane 焦点作为注册条件：标题栏提交
 * 弹窗在设置页覆盖、分屏焦点切到其它 pane 或主 pane 草稿时仍会按 activeTaskId 读取模型，
 * 此时 Composer 还挂载但 focused=false；若按焦点注销端口，生成提交消息会在发 RPC 前
 * 直接失败并显示统一错误文案。只在可见性、只读或辅助对话边界禁用。
 */
export function shouldRegisterComposerModelSelection(input: {
  focused?: boolean;
  telemetryVisible: boolean;
  readOnly: boolean;
  selectionSideChat: boolean;
}): boolean {
  return input.telemetryVisible && !input.readOnly && !input.selectionSideChat;
}
