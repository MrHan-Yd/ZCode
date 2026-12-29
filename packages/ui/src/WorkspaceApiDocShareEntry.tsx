import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { BookOpenText, ChevronDown, Copy, FileJson, Play, Square } from "lucide-react";
import type { ApiDocShareFileCandidate } from "@zcode/services";
import { Button } from "@/components/ui/button.js";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover.js";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select.js";
import { toast } from "@/components/ui/toast.js";
import { cn } from "@/components/lib/utils.js";
import { ControlHintTooltip } from "@/ControlHintTooltip.js";
import { ApiDocShareAgentExamples } from "@/api-doc-share/ApiDocShareAgentExamples.js";
import { ApiDocShareDocList } from "@/api-doc-share/ApiDocShareDocList.js";
import { ApiDocShareListenerSettings } from "@/api-doc-share/ApiDocShareListenerSettings.js";
import {
  buildApiDocShareClientConfigSnippet,
  copyTextToClipboard,
  findSharedProjectByRootDir,
  resolveProjectMcpUrl,
} from "@/api-doc-share/apiDocShareHelpers.js";
import { useApiDocShare } from "@/hooks/useApiDocShare.js";
import { createSelectionUpdateQueue } from "@/api-doc-share/docShareConcurrency.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { WINDOWS_CAPTION_CONTROL_CLASS } from "@/windowCaptionControls.js";

const CURRENT_PROJECT_VALUE = "__current_workspace_project__";

function pathLeaf(path: string): string {
  return (
    path
      .replace(/[\\/]+$/, "")
      .split(/[\\/]/)
      .pop() || path
  );
}

type PopoverPanel = "none" | "listener" | "examples";

interface WorkspaceApiDocShareEntryProps {
  workspaceAbsPath: string;
  remoteSessionId?: string;
  remoteTarget?: unknown;
  useWindowsCaptionSpacing?: boolean;
}

/**
 * 工作区标题栏「文档共享」唯一入口：紧凑顶部（启停/项目下拉/单行 URL/互斥折叠面板）+ 自适应文档勾选区。
 * 服务运行时按钮右上角显示呼吸小绿点；只写 Host 侧 ApiDocShareService，不触碰原有 MCP 配置。
 */
export function WorkspaceApiDocShareEntry({
  workspaceAbsPath,
  remoteSessionId,
  remoteTarget,
  useWindowsCaptionSpacing = false,
}: WorkspaceApiDocShareEntryProps) {
  const { intl } = useZCodeIntl();
  const t = (id: string, values?: Record<string, string>) => intl.formatMessage({ id }, values);
  const share = useApiDocShare();

  const [open, setOpen] = useState(false);
  const [viewedKey, setViewedKey] = useState<string>(CURRENT_PROJECT_VALUE);
  const [activePanel, setActivePanel] = useState<PopoverPanel>("none");
  const [files, setFiles] = useState<ApiDocShareFileCandidate[]>([]);
  const [filesLoading, setFilesLoading] = useState(false);
  const [truncated, setTruncated] = useState(false);
  const [reloadTick, setReloadTick] = useState(0);
  const filesReqSeq = useRef(0);

  const savedProjects = useMemo(() => share.state?.projects ?? [], [share.state?.projects]);
  const isLocalWorkspace = !remoteSessionId && !remoteTarget;
  const currentSavedProject = findSharedProjectByRootDir(savedProjects, workspaceAbsPath);
  const projectOptions = useMemo(() => {
    const items: Array<{ value: string; label: string }> = [];
    if (isLocalWorkspace) {
      items.push({
        value: CURRENT_PROJECT_VALUE,
        label: currentSavedProject
          ? `${currentSavedProject.label}（${t("workspace.apiDocShare.entry.currentTag")}）`
          : `${pathLeaf(workspaceAbsPath)}（${t("workspace.apiDocShare.entry.currentUnenabledTag")}）`,
      });
    }
    for (const project of savedProjects) {
      if (isLocalWorkspace && project.projectKey === currentSavedProject?.projectKey) continue;
      items.push({ value: project.projectKey, label: project.label });
    }
    return items;
  }, [currentSavedProject, isLocalWorkspace, savedProjects, t]);

  const effectiveViewedValue =
    viewedKey && projectOptions.some((item) => item.value === viewedKey)
      ? viewedKey
      : (projectOptions[0]?.value ?? "");
  const savedProject =
    effectiveViewedValue === CURRENT_PROJECT_VALUE
      ? currentSavedProject
      : savedProjects.find((project) => project.projectKey === effectiveViewedValue);
  const savedProjectKey = savedProject?.projectKey;
  const viewedRootDir = savedProject?.rootDir ?? workspaceAbsPath;
  const listProjectFiles = share.listProjectFiles;
  const refresh = share.refresh;
  const running = Boolean(share.state?.runtime.running);
  const port = share.state?.runtime.port ?? 7321;
  const baseUrls = share.state?.runtime.lanBaseUrls ?? [];
  const projectUrl = savedProject
    ? resolveProjectMcpUrl(baseUrls[0] ?? `http://127.0.0.1:${port}`, savedProject.shareId)
    : null;

  const label = running
    ? t("workspace.apiDocShare.entry.runningLabel", { port: String(port) })
    : t("workspace.apiDocShare.entry.label");

  useEffect(() => {
    if (!share.available) return;
    const timer = setInterval(() => void refresh({ silent: true }), 10_000);
    return () => clearInterval(timer);
  }, [refresh, share.available]);

  useEffect(() => {
    if (!open || !savedProjectKey) {
      if (!open) setFiles([]);
      return;
    }
    const seq = ++filesReqSeq.current;
    setFilesLoading(true);
    void listProjectFiles(savedProjectKey).then((result) => {
      if (seq !== filesReqSeq.current) return; // 忽略过期响应
      setFilesLoading(false);
      if (result.ok) {
        setFiles(result.value.files);
        setTruncated(result.value.truncated);
      } else {
        setFiles([]);
        toast(result.message);
      }
    });
  }, [listProjectFiles, open, reloadTick, savedProjectKey]);

  if (!share.available) return null;

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (nextOpen) {
      // 每次打开回到当前窗口项目并收起附加面板，让文件列表直接占据最大空间。
      setViewedKey(isLocalWorkspace ? CURRENT_PROJECT_VALUE : (savedProjects[0]?.projectKey ?? ""));
      setActivePanel("none");
      void refresh();
    }
  };

  const togglePanel = (panel: Exclude<PopoverPanel, "none">) => {
    setActivePanel((current) => (current === panel ? "none" : panel));
  };

  const handleToggleServer = async () => {
    const result = running ? await share.stopServer() : await share.startServer();
    if (!result.ok) toast(result.message);
  };

  const handleEnableCurrentProject = async () => {
    const result = await share.addProject(workspaceAbsPath);
    if (!result.ok) toast(result.message);
  };

  const setProjectDocsService = share.setProjectDocs;
  // 串行勾选队列：连续快速点击也基于前一次落盘结果计算增量，避免后写覆盖先写。
  const selectionQueue = useMemo(
    () =>
      createSelectionUpdateQueue(async (projectKey, nextPaths) => {
        const result = await setProjectDocsService(projectKey, nextPaths);
        if (!result.ok) {
          toast(result.message);
          return null;
        }
        return (
          result.value.projects.find((p) => p.projectKey === projectKey)?.selectedPaths ?? nextPaths
        );
      }),
    [setProjectDocsService],
  );

  const persistSelection = useCallback(
    async (update: (prevSelected: string[]) => string[]) => {
      if (!savedProjectKey) return;
      await selectionQueue.enqueue(savedProjectKey, savedProject?.selectedPaths ?? [], update);
    },
    [savedProject, savedProjectKey, selectionQueue],
  );

  const persistIgnoredDirs = async (nextIgnoredDirs: string[]) => {
    if (!savedProjectKey) return;
    // 忽略目录会在服务端原子取消部分勾选，同样走 selectionQueue 单一队列，避免与勾选写入竞争。
    await selectionQueue.enqueueAuthoritative(
      savedProjectKey,
      savedProject?.selectedPaths ?? [],
      async () => {
        const result = await share.setIgnoredDirs(savedProjectKey, nextIgnoredDirs);
        if (!result.ok) {
          toast(result.message);
          return null;
        }
        setReloadTick((n) => n + 1);
        return (
          result.value.projects.find((p) => p.projectKey === savedProjectKey)?.selectedPaths ?? []
        );
      },
    );
  };

  const handleCopy = async (text: string, okMessageId: string) => {
    const ok = await copyTextToClipboard(text);
    toast(t(ok ? okMessageId : "settings.apiDocShare.copy.failed"));
  };

  const handleCopyConfig = () => {
    if (!projectUrl || !savedProject) return;
    const snippet = buildApiDocShareClientConfigSnippet({
      url: projectUrl,
      projectLabel: savedProject.label,
      tokenEnabled: Boolean(share.state?.settings.token),
    });
    void handleCopy(snippet, "workspace.apiDocShare.entry.copiedConfig");
  };

  const triggerButton = (
    <Button
      type="button"
      variant="ghost"
      size="icon-md"
      className={cn(
        "relative text-foreground hover:bg-hover hover:text-foreground [app-region:no-drag]",
        useWindowsCaptionSpacing && WINDOWS_CAPTION_CONTROL_CLASS,
      )}
      aria-label={label}
      data-testid="workspace-api-doc-share-trigger"
      data-doc-share-running={running ? "true" : "false"}
    >
      <BookOpenText className="size-4" />
      {running ? (
        <span
          className="pointer-events-none absolute -top-0.5 -right-0.5 flex size-3 items-center justify-center"
          aria-hidden
          data-testid="workspace-api-doc-share-breathing-dot"
        >
          <span className="absolute inline-flex size-2.5 animate-ping rounded-full bg-emerald-400 opacity-75 motion-safe:animate-ping" />
          <span className="relative inline-flex size-2 rounded-full bg-emerald-500 ring-2 ring-background" />
        </span>
      ) : null}
    </Button>
  );

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <ControlHintTooltip title={label} side="bottom" open={open ? false : undefined}>
        <PopoverTrigger asChild>{triggerButton}</PopoverTrigger>
      </ControlHintTooltip>
      <PopoverContent align="end" className="max-h-[86vh] w-[28rem] shrink-0 gap-2.5 p-3">
        <div className="flex shrink-0 items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2">
            <span
              className={cn(
                "size-2 shrink-0 rounded-full",
                running ? "bg-emerald-500" : "bg-muted-foreground/40",
              )}
            />
            <span className="truncate text-ui-base font-medium text-foreground">
              {running
                ? t("workspace.apiDocShare.entry.statusRunning", { port: String(port) })
                : t("workspace.apiDocShare.entry.statusStopped")}
            </span>
          </div>
          <Button
            size="sm"
            variant={running ? "outline" : "default"}
            disabled={share.busy}
            onClick={() => void handleToggleServer()}
          >
            {running ? <Square /> : <Play />}
            {running
              ? t("settings.apiDocShare.server.stop")
              : t("settings.apiDocShare.server.start")}
          </Button>
        </div>

        {projectOptions.length > 0 ? (
          <div className="flex shrink-0 items-center gap-2">
            <span className="shrink-0 text-ui-xs text-foreground-subtle">
              {t("workspace.apiDocShare.entry.projectSwitcher")}
            </span>
            <Select value={effectiveViewedValue} onValueChange={setViewedKey}>
              <SelectTrigger size="sm" className="min-w-0 flex-1" title={viewedRootDir}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {projectOptions.map((option) => (
                  <SelectItem key={option.value} value={option.value}>
                    {option.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        ) : null}

        {projectOptions.length === 0 ? (
          <p className="shrink-0 text-ui-sm text-foreground-subtle">
            {t("workspace.apiDocShare.entry.remoteUnsupported")}
          </p>
        ) : !savedProject ? (
          <div className="shrink-0 rounded-lg border border-dashed border-border p-2.5 text-center">
            <p className="mb-2 text-ui-xs text-foreground-subtle">
              {t("workspace.apiDocShare.entry.notEnabledYet")}
            </p>
            <Button
              size="sm"
              disabled={share.busy}
              onClick={() => void handleEnableCurrentProject()}
            >
              {t("workspace.apiDocShare.entry.enableCurrent")}
            </Button>
          </div>
        ) : null}

        <div className="flex shrink-0 items-center gap-2">
          <Button
            size="xs"
            variant={activePanel === "listener" ? "secondary" : "outline"}
            className="flex-1 justify-between px-2 text-ui-xs"
            onClick={() => togglePanel("listener")}
            aria-expanded={activePanel === "listener"}
          >
            {t("workspace.apiDocShare.entry.listenerTab")}
            <ChevronDown
              className={cn(
                "transition-transform duration-200",
                activePanel === "listener" && "rotate-180",
              )}
            />
          </Button>
          <Button
            size="xs"
            variant={activePanel === "examples" ? "secondary" : "outline"}
            className="flex-1 justify-between px-2 text-ui-xs"
            disabled={!projectUrl}
            onClick={() => togglePanel("examples")}
            aria-expanded={activePanel === "examples"}
          >
            {t("workspace.apiDocShare.entry.examplesTab")}
            <ChevronDown
              className={cn(
                "transition-transform duration-200",
                activePanel === "examples" && "rotate-180",
              )}
            />
          </Button>
        </div>

        {activePanel === "listener" && share.state ? (
          <div className="shrink-0">
            <ApiDocShareListenerSettings
              settings={share.state.settings}
              busy={share.busy}
              onSave={share.updateSettings}
            />
          </div>
        ) : null}
        {activePanel === "examples" && projectUrl && savedProject ? (
          <div className="shrink-0">
            <ApiDocShareAgentExamples
              url={projectUrl}
              projectLabel={savedProject.label}
              tokenEnabled={Boolean(share.state?.settings.token)}
            />
          </div>
        ) : null}

        {savedProject && projectUrl ? (
          <div className="shrink-0 space-y-1">
            <div className="flex items-center gap-1 rounded-md border border-border bg-background-alt/50 py-1 pr-1 pl-2">
              <code
                className="min-w-0 flex-1 truncate font-mono text-ui-xs text-foreground"
                title={projectUrl}
              >
                {projectUrl}
              </code>
              <Button
                size="icon-xs"
                variant="ghost"
                onClick={() => void handleCopy(projectUrl, "workspace.apiDocShare.entry.copied")}
                title={t("settings.apiDocShare.copy.url")}
                aria-label={t("settings.apiDocShare.copy.url")}
              >
                <Copy className="size-3.5" />
              </Button>
              <Button
                size="icon-xs"
                variant="ghost"
                onClick={handleCopyConfig}
                title={t("settings.apiDocShare.copy.config")}
                aria-label={t("settings.apiDocShare.copy.config")}
              >
                <FileJson className="size-3.5" />
              </Button>
            </div>
            <p className="text-ui-xs text-foreground-subtle">
              {t("workspace.apiDocShare.entry.fixedUrlHint")}
            </p>
          </div>
        ) : null}

        {savedProject ? (
          <div className="flex min-h-0 flex-1 flex-col border-t border-border pt-2">
            <ApiDocShareDocList
              key={savedProject.projectKey}
              files={files}
              selectedPaths={savedProject.selectedPaths}
              ignoredDirs={savedProject.ignoredDirs ?? []}
              filesLoading={filesLoading}
              truncated={truncated}
              saving={share.busy}
              onPersist={persistSelection}
              onPersistIgnoredDirs={persistIgnoredDirs}
              onRefresh={() => setReloadTick((n) => n + 1)}
            />
          </div>
        ) : null}
      </PopoverContent>
    </Popover>
  );
}
