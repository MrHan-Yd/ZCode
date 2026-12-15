import type { FormEvent, ReactNode } from "react";
import {
  Bug,
  Pencil,
  Save,
  FileDown,
  ImageDown,
  ChevronLeft,
  ChevronRight,
  Ellipsis,
  ExternalLink,
  Globe,
  LoaderIcon,
  MonitorSmartphone,
  MousePointerClick,
  RefreshCw,
  TriangleAlertIcon,
} from "lucide-react";
import {
  TID_BROWSER_ADDRESS_INPUT,
  TID_BROWSER_BACK_BUTTON,
  TID_BROWSER_DEVTOOLS_BUTTON,
  TID_BROWSER_EXPORT_PDF_ITEM,
  TID_BROWSER_EXPORT_PNG_ITEM,
  TID_BROWSER_RECENT_VISITS,
  TID_BROWSER_ELEMENT_PICKER_BUTTON,
  TID_BROWSER_FORWARD_BUTTON,
  TID_BROWSER_LOAD_ERROR,
  TID_BROWSER_LOAD_ERROR_CERT_HINT,
  TID_BROWSER_MORE_BUTTON,
  TID_BROWSER_OPEN_EXTERNAL_ITEM,
  TID_BROWSER_REFRESH_BUTTON,
  TID_BROWSER_RESPONSIVE_BUTTON,
} from "@zcode/shared";
import { ControlHintTooltip } from "@/ControlHintTooltip.js";
import { Button } from "@/components/ui/button.js";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.js";
import { Input } from "@/components/ui/input.js";
import {
  isDefaultBrowserOpenableUrl,
  type BrowserGuestFailure,
  type BrowserState,
} from "@/embeddedBrowserHelpers.js";
import { runUserAction } from "@/lib/userActionTelemetry.js";

export function BrowserToolbar({
  addressValue,
  browserState,
  formatMessage,
  onAddressChange,
  onGoBack,
  onGoForward,
  onOpenExternal,
  onOpenDevTools,
  onPickElement,
  onReload,
  onToggleResponsiveMode,
  canExport = false,
  onExportPng,
  onExportPdf,
  canEditPage = false,
  isEditingPage = false,
  onToggleEditPage,
  canSavePage = false,
  onSavePage,
  isSavingPage = false,
  onSubmit,
  isElementPickerActive,
  isResponsiveMode,
}: {
  addressValue: string;
  browserState: BrowserState;
  formatMessage: (descriptor: { id: string }) => string;
  onAddressChange: (value: string) => void;
  onGoBack: () => void;
  onGoForward: () => void;
  onOpenExternal: () => void;
  onOpenDevTools: () => void;
  onPickElement: () => void;
  onReload: () => void;
  onToggleResponsiveMode: () => void;
  canExport?: boolean;
  onExportPng?: () => void;
  onExportPdf?: () => void;
  canEditPage?: boolean;
  isEditingPage?: boolean;
  onToggleEditPage?: () => void;
  canSavePage?: boolean;
  onSavePage?: () => void;
  isSavingPage?: boolean;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  isElementPickerActive: boolean;
  isResponsiveMode: boolean;
}) {
  return (
    <form
      onSubmit={(event) =>
        runUserAction({
          input: { featureId: "workbench.browser", action: "navigate", trigger: "keyboard" },
          operation: () => onSubmit(event),
          completed: { resultSource: "optimistic_projection" },
          failureStage: "browser_navigate",
        })
      }
      className="flex items-center h-12 px-3 gap-2"
    >
      <BrowserIconButton
        icon={<ChevronLeft className="h-4 w-4" />}
        title={formatMessage({ id: "browser.back" })}
        disabled={!browserState.canGoBack}
        dataTestId={TID_BROWSER_BACK_BUTTON}
        onClick={onGoBack}
      />
      <BrowserIconButton
        icon={<ChevronRight className="h-4 w-4" />}
        title={formatMessage({ id: "browser.forward" })}
        disabled={!browserState.canGoForward}
        dataTestId={TID_BROWSER_FORWARD_BUTTON}
        onClick={onGoForward}
      />
      <BrowserIconButton
        icon={<RefreshCw className={`h-4 w-4 ${browserState.isLoading ? "animate-spin" : ""}`} />}
        title={formatMessage({ id: "browser.reload" })}
        disabled={!browserState.isReady}
        dataTestId={TID_BROWSER_REFRESH_BUTTON}
        onClick={onReload}
      />
      <Input
        type="text"
        value={addressValue}
        data-testid={TID_BROWSER_ADDRESS_INPUT}
        size="sm"
        className="h-7 rounded-lg"
        onChange={(event) => onAddressChange(event.target.value)}
        placeholder={formatMessage({ id: "browser.addressPlaceholder" })}
        spellCheck={false}
      />
      <BrowserIconButton
        icon={<MonitorSmartphone className="h-4 w-4" />}
        title={formatMessage({
          id: isResponsiveMode ? "browser.responsive.exit" : "browser.responsive.enter",
        })}
        disabled={false}
        dataTestId={TID_BROWSER_RESPONSIVE_BUTTON}
        onClick={onToggleResponsiveMode}
        active={isResponsiveMode}
        pressed={isResponsiveMode}
      />
      <BrowserIconButton
        icon={<MousePointerClick className="h-4 w-4" />}
        title={formatMessage({
          id: isElementPickerActive
            ? "browser.elementPicker.cancel"
            : "browser.elementPicker.start",
        })}
        disabled={!browserState.isReady}
        dataTestId={TID_BROWSER_ELEMENT_PICKER_BUTTON}
        onClick={onPickElement}
        active={isElementPickerActive}
      />
      <BrowserToolbarMoreMenu
        canOpenExternal={
          browserState.isReady && isDefaultBrowserOpenableUrl(browserState.currentUrl)
        }
        canOpenDevTools={browserState.isReady}
        canExport={canExport}
        formatMessage={formatMessage}
        onOpenExternal={onOpenExternal}
        onOpenDevTools={onOpenDevTools}
        onExportPng={onExportPng}
        onExportPdf={onExportPdf}
        canEditPage={canEditPage}
        isEditingPage={isEditingPage}
        onToggleEditPage={onToggleEditPage}
        canSavePage={canSavePage}
        onSavePage={onSavePage}
        isSavingPage={isSavingPage}
      />
    </form>
  );
}

function BrowserToolbarMoreMenu({
  canExport,
  canOpenDevTools,
  canOpenExternal,
  formatMessage,
  onOpenDevTools,
  onOpenExternal,
  onExportPng,
  onExportPdf,
  canEditPage,
  isEditingPage,
  onToggleEditPage,
  canSavePage,
  onSavePage,
  isSavingPage,
}: {
  canExport: boolean;
  canOpenDevTools: boolean;
  canOpenExternal: boolean;
  formatMessage: (descriptor: { id: string }) => string;
  onOpenDevTools: () => void;
  onOpenExternal: () => void;
  onExportPng?: () => void;
  onExportPdf?: () => void;
  canEditPage?: boolean;
  isEditingPage?: boolean;
  onToggleEditPage?: () => void;
  canSavePage?: boolean;
  onSavePage?: () => void;
  isSavingPage?: boolean;
}) {
  const moreLabel = formatMessage({ id: "browser.more" });
  return (
    <DropdownMenu>
      <ControlHintTooltip title={moreLabel}>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            size="icon-md"
            variant="ghost"
            aria-label={moreLabel}
            data-testid={TID_BROWSER_MORE_BUTTON}
          >
            <Ellipsis className="size-4" />
          </Button>
        </DropdownMenuTrigger>
      </ControlHintTooltip>
      <DropdownMenuContent align="end" className="w-52">
        <DropdownMenuItem
          data-testid={TID_BROWSER_OPEN_EXTERNAL_ITEM}
          disabled={!canOpenExternal}
          onSelect={onOpenExternal}
        >
          <ExternalLink className="size-4" />
          <span>{formatMessage({ id: "browser.openExternal" })}</span>
        </DropdownMenuItem>
        {onExportPng ? (
          <DropdownMenuItem
            data-testid={TID_BROWSER_EXPORT_PNG_ITEM}
            disabled={!canExport}
            onSelect={onExportPng}
          >
            <ImageDown className="size-4" />
            <span>{formatMessage({ id: "browser.export.png" })}</span>
          </DropdownMenuItem>
        ) : null}
        {onExportPdf ? (
          <DropdownMenuItem
            data-testid={TID_BROWSER_EXPORT_PDF_ITEM}
            disabled={!canExport}
            onSelect={onExportPdf}
          >
            <FileDown className="size-4" />
            <span>{formatMessage({ id: "browser.export.pdf" })}</span>
          </DropdownMenuItem>
        ) : null}
        {onToggleEditPage ? (
          <DropdownMenuItem
            disabled={!canEditPage || isSavingPage}
            onSelect={onToggleEditPage}
          >
            <Pencil className="size-4" />
            <span>{formatMessage({ id: "browser.design.edit" })}</span>
            {isEditingPage ? <span className="ml-auto text-ui-xs text-foreground-subtle">●</span> : null}
          </DropdownMenuItem>
        ) : null}
        {onSavePage ? (
          <DropdownMenuItem disabled={!canSavePage || isSavingPage} onSelect={onSavePage}>
            <Save className="size-4" />
            <span>
              {formatMessage({
                id: isSavingPage ? "browser.design.saving" : "browser.design.save",
              })}
            </span>
          </DropdownMenuItem>
        ) : null}
        <DropdownMenuItem
          data-testid={TID_BROWSER_DEVTOOLS_BUTTON}
          disabled={!canOpenDevTools}
          onSelect={onOpenDevTools}
        >
          <Bug className="size-4" />
          <span>{formatMessage({ id: "browser.devtools" })}</span>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function BrowserEmptyState({
  browserState,
  formatMessage,
  isGuestStarting = !browserState.isReady,
  visits = [],
  onOpenRecentVisit,
  onRemoveRecentVisit,
}: {
  browserState: BrowserState;
  formatMessage: (descriptor: { id: string }) => string;
  isGuestStarting?: boolean;
  visits?: import("@/store/browserRecentVisitsStore.js").BrowserVisitRecord[];
  onOpenRecentVisit?: (url: string) => void;
  onRemoveRecentVisit?: (url: string) => void;
}) {
  if (visits.length > 0 && onOpenRecentVisit && !isGuestStarting) {
    return (
      <section
        aria-label={formatMessage({ id: "browser.recentVisits.title" })}
        data-testid={TID_BROWSER_RECENT_VISITS}
        className="absolute inset-0 z-10 overflow-y-auto bg-background px-4 py-5 sm:px-6"
      >
        <div className="mx-auto max-w-2xl">
          <h2 className="mb-3 text-center text-ui-base font-medium text-foreground">
            {formatMessage({ id: "browser.recentVisits.title" })}
          </h2>
          <ul className="divide-y divide-border">
            {visits.map((visit) => (
              <li key={visit.url} className="flex min-w-0 items-center gap-1">
                <button
                  type="button"
                  data-browser-recent-url={visit.url}
                  title={visit.url}
                  onClick={() => onOpenRecentVisit(visit.url)}
                  className="flex min-w-0 flex-1 items-center gap-3 px-2 py-3 text-left hover:bg-surface-hover focus-visible:outline-2 focus-visible:outline-brand"
                >
                  {visit.faviconUrl ? (
                    <img
                      alt=""
                      src={visit.faviconUrl}
                      referrerPolicy="no-referrer"
                      className="size-5 shrink-0 rounded-sm object-contain"
                      onError={(event) => {
                        event.currentTarget.hidden = true;
                      }}
                    />
                  ) : (
                    <Globe aria-hidden="true" className="size-5 shrink-0 text-foreground-subtle" />
                  )}
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-ui-base font-medium text-foreground">
                      {visit.title || visit.url}
                    </span>
                    <span className="block truncate text-ui-sm text-foreground-subtle">
                      {visit.url}
                    </span>
                  </span>
                </button>
                {onRemoveRecentVisit ? (
                  <button
                    type="button"
                    aria-label={`${formatMessage({ id: "browser.recentVisits.remove" })} ${visit.title || visit.url}`}
                    onClick={() => onRemoveRecentVisit(visit.url)}
                    className="rounded-md px-2 py-1 text-foreground-subtle hover:bg-surface-hover hover:text-foreground"
                  >
                    ×
                  </button>
                ) : null}
              </li>
            ))}
          </ul>
        </div>
      </section>
    );
  }

  return (
    <div className="absolute inset-0 z-10 flex items-center justify-center bg-background px-6">
      <div className="flex max-w-sm flex-col pb-10 items-center text-center">
        {isGuestStarting ? (
          <LoaderIcon className="mb-6 size-16 animate-spin text-foreground opacity-30" />
        ) : (
          <Globe className="mb-6 size-16 text-foreground opacity-30" />
        )}
        <h3 className="text-ui-base font-medium text-foreground">
          {formatMessage({ id: "browser.title" })}
        </h3>
        <p className="mt-2 text-ui-base text-foreground-subtle">
          {formatMessage({ id: "browser.empty" })}
        </p>
      </div>
    </div>
  );
}

/**
 * 页面加载失败时的可读错误态。
 *
 * Electron 的 `<webview>` 不带 Chrome 的安全插页，被拒的导航只落到一张空的
 * chrome-error 页；过去 errorMessage 只写进 state 没有渲染消费者，空置态又同时被关掉，
 * 用户最终只看到纯黑。证书类失败额外给出放行指引，避免用户无从下手。
 */
export function BrowserLoadErrorState({
  errorMessage,
  formatMessage,
  isCertificateError,
  onRetry,
}: {
  errorMessage: string;
  formatMessage: (descriptor: { id: string }, values?: Record<string, number | string>) => string;
  isCertificateError: boolean;
  onRetry: () => void;
}) {
  return (
    <div
      data-testid={TID_BROWSER_LOAD_ERROR}
      className="absolute inset-0 z-10 flex items-center justify-center bg-background px-6"
    >
      <div className="flex max-w-sm flex-col items-center pb-10 text-center">
        <TriangleAlertIcon className="mb-6 size-16 text-warning opacity-60" />
        <h3 className="text-ui-base font-medium text-foreground">
          {formatMessage({
            id: isCertificateError ? "browser.loadError.certTitle" : "browser.loadError.title",
          })}
        </h3>
        <p className="mt-2 font-mono text-ui-sm break-all text-foreground-subtlest">
          {errorMessage}
        </p>
        {isCertificateError ? (
          <p
            data-testid={TID_BROWSER_LOAD_ERROR_CERT_HINT}
            className="mt-3 text-ui-base text-foreground-subtle"
          >
            {formatMessage({ id: "browser.loadError.certHint" })}
          </p>
        ) : null}
        <Button type="button" variant="outline" className="mt-6" onClick={onRetry}>
          <RefreshCw className="size-4" />
          {formatMessage({ id: "browser.loadError.retry" })}
        </Button>
      </div>
    </div>
  );
}

/** guest 启动失败时由宿主接管画面；自动重建会形成失败循环，因此只提供显式重试。 */
export function BrowserGuestFailureState({
  formatMessage,
  guestFailure,
  onRetry,
}: {
  formatMessage: (descriptor: { id: string }, values?: Record<string, number | string>) => string;
  guestFailure: BrowserGuestFailure;
  onRetry: () => void;
}) {
  return (
    <div className="absolute inset-0 z-10 flex items-center justify-center bg-background px-6">
      <div className="flex max-w-sm flex-col items-center pb-10 text-center">
        <TriangleAlertIcon className="mb-6 size-16 text-warning opacity-60" />
        <h3 className="text-ui-base font-medium text-foreground">
          {formatMessage({ id: "browser.guestFailed.title" })}
        </h3>
        <p className="mt-2 text-ui-base text-foreground-subtle">
          {formatMessage({ id: "browser.guestFailed.description" })}
        </p>
        <p className="mt-2 font-mono text-ui-sm text-foreground-subtlest">
          {formatMessage(
            { id: "browser.guestFailed.detail" },
            { exitCode: guestFailure.exitCode, reason: guestFailure.reason },
          )}
        </p>
        <Button type="button" variant="outline" className="mt-6" onClick={onRetry}>
          <RefreshCw className="size-4" />
          {formatMessage({ id: "browser.guestFailed.retry" })}
        </Button>
      </div>
    </div>
  );
}

function BrowserIconButton({
  dataTestId,
  disabled,
  icon,
  onClick,
  title,
  active = false,
  pressed,
}: {
  dataTestId: string;
  disabled: boolean;
  icon: ReactNode;
  onClick: () => void;
  title: string;
  active?: boolean;
  pressed?: boolean;
}) {
  return (
    <ControlHintTooltip title={title}>
      <Button
        type="button"
        size="icon-md"
        variant={active ? "secondary" : "ghost"}
        aria-label={title}
        aria-pressed={pressed}
        data-testid={dataTestId}
        disabled={disabled}
        onClick={onClick}
      >
        {icon}
      </Button>
    </ControlHintTooltip>
  );
}
