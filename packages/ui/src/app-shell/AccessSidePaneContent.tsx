import { useMemo, useState, type FormEvent } from "react";
import { GlobeIcon, PlusIcon, SearchIcon } from "lucide-react";
import { Button } from "@/components/ui/button.js";
import { Input } from "@/components/ui/input.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import {
  matchQuickAccessEntries,
  normalizeQuickAccessUrl,
} from "@/app-shell/sidePaneSearchAccess.js";
import {
  getBrowserVisitScopeKey,
  useBrowserRecentVisits,
  removeBrowserRecentVisit,
} from "@/store/browserRecentVisitsStore.js";

export interface AccessSidePaneEntry {
  id: string;
  label: string;
  description?: string;
  keywords?: string;
  onOpen: () => void;
}

export function AccessSidePaneContent({
  workspaceKey,
  remoteSessionId,
  supportsBrowser,
  entries,
  onOpenBrowserUrl,
}: {
  workspaceKey: string;
  remoteSessionId?: string;
  supportsBrowser: boolean;
  entries: ReadonlyArray<AccessSidePaneEntry>;
  onOpenBrowserUrl: (url: string) => void;
}) {
  const { intl } = useZCodeIntl();
  const [urlDraft, setUrlDraft] = useState("");
  const [invalidUrl, setInvalidUrl] = useState(false);
  const [filter, setFilter] = useState("");
  const scopeKey = useMemo(
    () =>
      supportsBrowser
        ? getBrowserVisitScopeKey({
            workspaceKey,
            ...(remoteSessionId ? { remoteSessionId } : {}),
          })
        : null,
    [remoteSessionId, supportsBrowser, workspaceKey],
  );
  const recentVisits = useBrowserRecentVisits(scopeKey);
  const filteredEntries = useMemo(
    () => matchQuickAccessEntries(entries, filter),
    [entries, filter],
  );
  const filteredVisits = useMemo(() => {
    const query = filter.trim().toLocaleLowerCase();
    if (!query) return recentVisits.slice(0, 8);
    return recentVisits
      .filter((visit) => `${visit.title} ${visit.url}`.toLocaleLowerCase().includes(query))
      .slice(0, 8);
  }, [filter, recentVisits]);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    if (!supportsBrowser) return;
    const url = normalizeQuickAccessUrl(urlDraft);
    if (!url) {
      setInvalidUrl(true);
      return;
    }
    setInvalidUrl(false);
    setUrlDraft("");
    onOpenBrowserUrl(url);
  };

  return (
    <div className="flex h-full min-h-0 flex-col bg-background" data-testid="side-pane-access">
      <div className="flex flex-col gap-2 border-b border-border p-3">
        <form className="flex gap-1.5" onSubmit={handleSubmit}>
          <div className="relative min-w-0 flex-1">
            <GlobeIcon
              aria-hidden="true"
              className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-foreground-subtle"
            />
            <Input
              value={urlDraft}
              onChange={(event) => {
                setUrlDraft(event.target.value);
                if (invalidUrl) setInvalidUrl(false);
              }}
              disabled={!supportsBrowser}
              aria-invalid={invalidUrl || undefined}
              placeholder={intl.formatMessage({ id: "browser.addressPlaceholder" })}
              aria-label={intl.formatMessage({ id: "sidePane.access.urlLabel" })}
              className="pl-8"
            />
          </div>
          <Button
            type="submit"
            size="default"
            variant="outline"
            disabled={!supportsBrowser || urlDraft.trim().length === 0}
          >
            {intl.formatMessage({ id: "common.open" })}
          </Button>
        </form>
        {!supportsBrowser ? (
          <p className="text-ui-sm text-foreground-subtle">
            {intl.formatMessage({ id: "browser.desktopOnly" })}
          </p>
        ) : null}
        {invalidUrl ? (
          <p className="text-ui-sm text-destructive" role="alert">
            {intl.formatMessage({ id: "browser.invalidUrl" })}
          </p>
        ) : null}
        <div className="relative">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-foreground-subtle"
          />
          <Input
            value={filter}
            onChange={(event) => setFilter(event.target.value)}
            placeholder={intl.formatMessage({ id: "sidePane.access.filterPlaceholder" })}
            aria-label={intl.formatMessage({ id: "sidePane.access.filterPlaceholder" })}
            className="pl-8"
          />
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-2">
        {filteredEntries.length > 0 ? (
          <section aria-label={intl.formatMessage({ id: "sidePane.access.entries" })}>
            <h3 className="px-2 pb-1 text-ui-sm font-medium text-foreground-subtle">
              {intl.formatMessage({ id: "sidePane.access.entries" })}
            </h3>
            <div className="flex flex-col gap-0.5">
              {filteredEntries.map((entry) => (
                <button
                  key={entry.id}
                  type="button"
                  data-side-pane-access-entry={entry.id}
                  className="flex min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-ui-base text-foreground hover:bg-surface-hover focus-visible:bg-surface-hover focus-visible:outline-none"
                  onClick={entry.onOpen}
                >
                  <PlusIcon aria-hidden="true" className="size-3.5 shrink-0 text-foreground-subtle" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">{entry.label}</span>
                    {entry.description ? (
                      <span className="block truncate text-ui-xs text-foreground-subtle">
                        {entry.description}
                      </span>
                    ) : null}
                  </span>
                </button>
              ))}
            </div>
          </section>
        ) : null}
        {supportsBrowser && filteredVisits.length > 0 ? (
          <section className="mt-3" aria-label={intl.formatMessage({ id: "newTab.recent" })}>
            <h3 className="px-2 pb-1 text-ui-sm font-medium text-foreground-subtle">
              {intl.formatMessage({ id: "newTab.recent" })}
            </h3>
            <div className="flex flex-col gap-0.5">
              {filteredVisits.map((visit) => (
                <div key={visit.url} className="group flex min-w-0 items-center">
                  <button
                    type="button"
                    data-side-pane-access-visit={visit.url}
                    title={visit.url}
                    className="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-ui-base text-foreground hover:bg-surface-hover focus-visible:bg-surface-hover focus-visible:outline-none"
                    onClick={() => onOpenBrowserUrl(visit.url)}
                  >
                    {visit.previewDataUrl ? (
                      <img
                        alt=""
                        src={visit.previewDataUrl}
                        draggable={false}
                        className="h-9 w-12 shrink-0 rounded object-cover object-top"
                      />
                    ) : (
                      <GlobeIcon className="size-3.5 shrink-0 text-foreground-subtle" />
                    )}
                    <span className="min-w-0 flex-1">
                      <span className="block truncate">{visit.title || visit.url}</span>
                      <span className="block truncate text-ui-xs text-foreground-subtle">
                        {visit.url}
                      </span>
                    </span>
                  </button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                    aria-label={`${intl.formatMessage({ id: "newTab.remove" })} ${visit.title || visit.url}`}
                    onClick={() => removeBrowserRecentVisit(scopeKey, visit.url)}
                  >
                    ×
                  </Button>
                </div>
              ))}
            </div>
          </section>
        ) : null}
      </div>
    </div>
  );
}
