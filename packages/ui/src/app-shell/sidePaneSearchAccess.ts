export interface QuickAccessEntry {
  id: string;
  label: string;
  description?: string;
  keywords?: string;
}

export function matchQuickAccessEntries<T extends QuickAccessEntry>(
  entries: readonly T[],
  query: string,
): T[] {
  const normalizedQuery = query.trim().toLocaleLowerCase();
  if (!normalizedQuery) {
    return [...entries];
  }
  const parts = normalizedQuery.split(/\s+/).filter(Boolean);
  return entries.filter((entry) => {
    const haystack = `${entry.label} ${entry.description ?? ""} ${entry.keywords ?? ""}`
      .toLocaleLowerCase()
      .trim();
    return parts.every((part) => haystack.includes(part));
  });
}

export interface SidePaneSearchFeature {
  id: string;
  label: string;
  description?: string;
}

export function filterSidePaneFeatures<T extends SidePaneSearchFeature>(
  features: readonly T[],
  query: string,
): T[] {
  return matchQuickAccessEntries(features, query);
}

/** Normalize a user-entered access URL, adding https:// for bare host names without hijacking schemes. */
export function normalizeQuickAccessUrl(input: string): string | null {
  const value = input.trim();
  if (!value || /\s/.test(value)) {
    return null;
  }
  if (/^[a-z][a-z0-9+.-]*:/iu.test(value)) {
    try {
      const url = new URL(value);
      return url.protocol === "http:" ||
        url.protocol === "https:" ||
        url.protocol === "file:" ||
        url.protocol === "about:" ||
        url.protocol === "data:"
        ? url.href
        : null;
    } catch {
      return null;
    }
  }
  const candidate = value.includes("://") ? value : `https://${value}`;
  try {
    const url = new URL(candidate);
    return url.hostname ? url.href : null;
  } catch {
    return null;
  }
}
