import { useCallback, useEffect, useRef, useState } from "react";
import type { IFileService } from "@zcode/services";
import { toast } from "@/components/ui/toast.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { fileUrlToLocalPath } from "@/browser-use/useBrowserFileLiveReload.js";
import { logger } from "@/logger.js";

/**
 * 本地 HTML 页面的轻量可视化编辑：
 * - 进入编辑时把 guest 切到 document.designMode="on"，直接在页面上修改文字；
 * - 保存时读取当前 DOM 序列化结果，经 fileService 的 HTML 源码读写 API 写回原文件；
 * - 写入带 expectedContent 校验，外部文件已变化时提示失败而不是覆盖；
 * - 原文件内容只在用户点击保存时变更，页面预览本身不修改附件/状态。
 */
export function useLocalHtmlDesignMode({
  currentUrl,
  enabled,
  fileService,
  webview,
}: {
  currentUrl: string;
  enabled: boolean;
  fileService: IFileService | undefined;
  webview: ElectronWebviewTag | null;
}) {
  const { intl } = useZCodeIntl();
  const filePath = enabled ? fileUrlToLocalPath(currentUrl) : null;
  const [isEditing, setIsEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const sourceContentRef = useRef<string | null>(null);
  const pagePathRef = useRef<string | null>(null);
  const ownWriteRef = useRef<{ path: string; content: string } | null>(null);
  const aliveRef = useRef(true);

  useEffect(() => {
    aliveRef.current = true;
    return () => {
      aliveRef.current = false;
    };
  }, []);

  useEffect(() => {
    setIsEditing(false);
    sourceContentRef.current = null;
    pagePathRef.current = filePath;
    ownWriteRef.current = null;
  }, [filePath, webview]);

  const evaluate = useCallback(
    async (code: string): Promise<unknown> => {
      if (!webview) return null;
      try {
        return await webview.executeJavaScript(code);
      } catch {
        return null;
      }
    },
    [webview],
  );

  const toggleEdit = useCallback(async () => {
    if (!filePath || !webview || !fileService || saving) {
      if (!filePath) toast(intl.formatMessage({ id: "browser.design.notLocal" }));
      return;
    }
    if (isEditing) {
      await evaluate("document.designMode = 'off'; true");
      setIsEditing(false);
      return;
    }
    try {
      const source = await fileService.readDesignSourceFile({ path: filePath });
      if (!aliveRef.current) return;
      sourceContentRef.current = source.content;
      pagePathRef.current = filePath;
    } catch (error) {
      logger.warn("[BrowserDesign] 读取本地 HTML 源文件失败", {
        error: error instanceof Error ? error.message : String(error),
      });
      toast(intl.formatMessage({ id: "browser.design.saveFailed" }));
      return;
    }
    const applied = await evaluate(
      "(() => { document.designMode = 'on'; return document.designMode === 'on'; })()",
    );
    if (applied !== true) {
      toast(intl.formatMessage({ id: "browser.design.notLocal" }));
      return;
    }
    setIsEditing(true);
  }, [evaluate, filePath, fileService, intl, isEditing, saving, webview]);

  const save = useCallback(async () => {
    const path = pagePathRef.current;
    const source = sourceContentRef.current;
    if (!path || source === null || !fileService || !webview || saving) return;
    setSaving(true);
    try {
      const result = await evaluate(
        "(() => { const wasOn = document.designMode === 'on'; document.designMode = 'off'; const html = document.documentElement?.outerHTML ?? ''; document.designMode = wasOn ? 'on' : 'off'; return html; })()",
      );
      if (typeof result !== "string" || !result.trim()) {
        throw new Error("empty_document");
      }
      const doctype = /^\s*<!doctype/i.test(source) ? "<!DOCTYPE html>\n" : "";
      const content = `${doctype}${result}`;
      const written = await fileService.writeDesignSourceFile({
        path,
        expectedContent: source,
        content,
      });
      if (!written.written) throw new Error("source_changed");
      sourceContentRef.current = content;
      ownWriteRef.current = { path, content };
      await evaluate("document.designMode = 'off'; true");
      if (!aliveRef.current) return;
      setIsEditing(false);
      toast(intl.formatMessage({ id: "browser.design.saved" }));
    } catch (error) {
      logger.warn("[BrowserDesign] 保存本地 HTML 失败", {
        error: error instanceof Error ? error.message : String(error),
      });
      toast(intl.formatMessage({ id: "browser.design.saveFailed" }));
    } finally {
      if (aliveRef.current) setSaving(false);
    }
  }, [evaluate, fileService, intl, saving, webview]);

  const isOwnWrite = useCallback(
    async (path: string): Promise<boolean> => {
      const own = ownWriteRef.current;
      if (!own || own.path !== path || !fileService) return false;
      try {
        const current = await fileService.readDesignSourceFile({ path });
        if (current.content === own.content) {
          ownWriteRef.current = null;
          return true;
        }
      } catch {
        // 文件不可读时按外部变化处理，让 live reload 走正常刷新路径。
      }
      ownWriteRef.current = null;
      return false;
    },
    [fileService],
  );

  return {
    canEditPage: Boolean(filePath && fileService && webview),
    isEditingPage: isEditing,
    pageSaving: saving,
    toggleEditPage: toggleEdit,
    savePage: save,
    isOwnWrite,
  };
}
