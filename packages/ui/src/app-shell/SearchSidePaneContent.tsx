import { useEffect, useMemo, useRef, useState } from "react";
import { FileCode2Icon, SearchIcon, TerminalIcon } from "lucide-react";
import { Input } from "@/components/ui/input.js";
import { useServices } from "@/hooks/useServices.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { logger } from "@/logger.js";
import { getPathLeaf } from "@/lib/path.js";
import {
  buildSearchFields,
  filterAndRankSearchItems,
  normalizeSearchQuery,
} from "@/app-shell/sidePaneTabSearch.js";
import {
  filterSidePaneFeatures,
  type SidePaneSearchFeature,
} from "@/app-shell/sidePaneSearchAccess.js";

const SEARCH_DEBOUNCE_MS = 150;

interface WorkspaceFileResult {
  path: string;
  name: string;
  relativePath: string;
}

export function SearchSidePaneContent({
  workspacePath,
  workspaceIdentity,
  features,
  onOpenFile,
  onOpenFeature,
}: {
  workspacePath: string;
  workspaceIdentity?: string;
  features: ReadonlyArray<SidePaneSearchFeature & { onOpen: () => void }>;
  onOpenFile: (path: string) => void;
  onOpenFeature?: (id: string) => void;
}) {
  const { intl } = useZCodeIntl();
  const { fileService } = useServices();
  const [query, setQuery] = useState("");
  const [files, setFiles] = useState<WorkspaceFileResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);
  const requestGenerationRef = useRef(0);
  const normalizedQuery = query.trim();
  const queryParts = useMemo(() => normalizeSearchQuery(query), [query]);

  const featureItems = useMemo(
    () =>
      filterSidePaneFeatures(features, query).map((feature) => ({
        feature,
        searchFields: buildSearchFields(feature.label, feature.description ?? "", "feature"),
      })),
    [features, query],
  );
  const rankedFeatures = useMemo(
    () => filterAndRankSearchItems(featureItems, queryParts).map((item) => item.feature),
    [featureItems, queryParts],
  );

  useEffect(() => {
    const generation = ++requestGenerationRef.current;
    if (!normalizedQuery || !workspacePath) {
      setFiles([]);
      setLoading(false);
      setError(false);
      return;
    }
    setLoading(true);
    setError(false);
    const timer = window.setTimeout(() => {
      void fileService
        .searchWorkspaceFiles({
          rootPath: workspacePath,
          workspaceIdentity,
          query: normalizedQuery,
          limit: 30,
        })
        .then((entries) => {
          if (generation !== requestGenerationRef.current) return;
          setFiles(
            entries
              .filter((entry) => entry.type === "file")
              .map((entry) => ({
                path: entry.path,
                name: entry.name,
                relativePath: entry.relativePath,
              })),
          );
          setLoading(false);
        })
        .catch((searchError: unknown) => {
          if (generation !== requestGenerationRef.current) return;
          logger.warn("[SearchSidePane] 搜索工作区文件失败", {
            error: searchError instanceof Error ? searchError.message : String(searchError),
          });
          setFiles([]);
          setError(true);
          setLoading(false);
        });
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [fileService, normalizedQuery, workspaceIdentity, workspacePath]);

  const hasResults = files.length > 0 || rankedFeatures.length > 0;

  return (
    <div className="flex h-full min-h-0 flex-col bg-background" data-testid="side-pane-search">
      <div className="border-b border-border p-3">
        <div className="relative">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-foreground-subtle"
          />
          <Input
            autoFocus
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={intl.formatMessage({ id: "sidePane.search.placeholder" })}
            aria-label={intl.formatMessage({ id: "sidePane.search.placeholder" })}
            className="pl-8"
          />
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-2">
        {rankedFeatures.length > 0 ? (
          <section className="mb-3" aria-label={intl.formatMessage({ id: "sidePane.search.features" })}>
            <h3 className="px-2 pb-1 text-ui-sm font-medium text-foreground-subtle">
              {intl.formatMessage({ id: "sidePane.search.features" })}
            </h3>
            <div className="flex flex-col gap-0.5">
              {rankedFeatures.map((feature) => (
                <button
                  key={feature.id}
                  type="button"
                  data-side-pane-search-feature={feature.id}
                  className="flex min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-ui-base text-foreground hover:bg-surface-hover focus-visible:bg-surface-hover focus-visible:outline-none"
                  onClick={() => {
                    feature.onOpen();
                    onOpenFeature?.(feature.id);
                  }}
                >
                  <TerminalIcon className="size-3.5 shrink-0 text-foreground-subtle" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">{feature.label}</span>
                    {feature.description ? (
                      <span className="block truncate text-ui-xs text-foreground-subtle">
                        {feature.description}
                      </span>
                    ) : null}
                  </span>
                </button>
              ))}
            </div>
          </section>
        ) : null}
        {normalizedQuery ? (
          <section aria-label={intl.formatMessage({ id: "sidePane.search.files" })}>
            <h3 className="px-2 pb-1 text-ui-sm font-medium text-foreground-subtle">
              {intl.formatMessage({ id: "sidePane.search.files" })}
            </h3>
            {loading ? (
              <p className="px-2 py-1.5 text-ui-sm text-foreground-subtle" role="status">
                {intl.formatMessage({ id: "sidePane.openFileLoading" })}
              </p>
            ) : error ? (
              <p className="px-2 py-1.5 text-ui-sm text-destructive" role="alert">
                {intl.formatMessage({ id: "newTab.searchError" })}
              </p>
            ) : files.length === 0 ? (
              <p className="px-2 py-1.5 text-ui-sm text-foreground-subtle">
                {intl.formatMessage({ id: "sidePane.openFileEmpty" })}
              </p>
            ) : (
              <div className="flex flex-col gap-0.5">
                {files.map((file) => (
                  <button
                    key={file.path}
                    type="button"
                    data-side-pane-search-file={file.path}
                    title={file.path}
                    className="flex min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-ui-base text-foreground hover:bg-surface-hover focus-visible:bg-surface-hover focus-visible:outline-none"
                    onClick={() => onOpenFile(file.path)}
                  >
                    <FileCode2Icon className="size-3.5 shrink-0 text-foreground-subtle" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate">{file.name || getPathLeaf(file.path)}</span>
                      <span className="block truncate text-ui-xs text-foreground-subtle">
                        {file.relativePath}
                      </span>
                    </span>
                  </button>
                ))}
              </div>
            )}
          </section>
        ) : null}
        {!normalizedQuery && rankedFeatures.length === 0 ? (
          <p className="px-2 py-1.5 text-ui-sm text-foreground-subtle">
            {intl.formatMessage({ id: "sidePane.openFile.emptyQuery" })}
          </p>
        ) : null}
        {normalizedQuery && !loading && !hasResults ? (
          <p className="px-2 py-1.5 text-ui-sm text-foreground-subtle">
            {intl.formatMessage({ id: "sidePane.openFileEmpty" })}
          </p>
        ) : null}
      </div>
    </div>
  );
}
