import {
  compareRegistry,
  metadataEqual,
  validateMapping,
  validateScenario,
} from "../domain/coverage.mjs";
import { headingAnchor, markdownSections, withoutFencedCode } from "../domain/markdown.mjs";

function snapshotErrors(snapshot) {
  if (
    !snapshot ||
    snapshot.version !== 1 ||
    !Array.isArray(snapshot.registries) ||
    !snapshot.baseline
  ) {
    return ["snapshot: expected version 1, baseline and registry array"];
  }
  const errors = [];
  for (const registry of snapshot.registries) {
    if (
      !registry ||
      typeof registry.id !== "string" ||
      !Array.isArray(registry.groups) ||
      !registry.metadata ||
      typeof registry.metadata !== "object" ||
      Array.isArray(registry.metadata)
    ) {
      errors.push("snapshot: registry ID, mapping groups and metadata object are required");
      continue;
    }
    for (const group of registry.groups) {
      if (
        !group ||
        !Array.isArray(group.keys) ||
        group.keys.length === 0 ||
        !group.keys.every((key) => typeof key === "string" && key.length > 0)
      ) {
        errors.push(`${registry.id}: mapping group must contain nonempty string keys`);
      }
    }
  }
  return errors;
}

export async function checkBaselineCoverage({ repositoryRoot }, adapters) {
  const result = { ok: false, registries: [], mappings: 0, scenarios: 0, errors: [] };
  try {
    const [snapshot, catalog, tasks] = await Promise.all([
      adapters.readBaselineSnapshot(repositoryRoot),
      adapters.readRegistryCatalog(repositoryRoot),
      adapters.readTaskIds(repositoryRoot),
    ]);
    result.errors.push(...snapshotErrors(snapshot));
    if (result.errors.length > 0) return result;
    result.errors.push(
      ...compareRegistry(
        "registries",
        catalog.map((registry) => registry.id),
        snapshot.registries.map((registry) => registry.id),
      ),
    );
    result.errors.push(...(await adapters.checkGitBaseline(repositoryRoot, snapshot.baseline)));
    const scenarios = new Set();
    const sections = new Map();
    async function section(reference) {
      if (!sections.has(reference))
        sections.set(reference, adapters.readLedgerDocument(repositoryRoot, reference));
      return sections.get(reference);
    }
    for (const actual of catalog) {
      const recorded = snapshot.registries.find((registry) => registry.id === actual.id);
      result.registries.push({ id: actual.id, source: actual.source, items: actual.items.length });
      if (!recorded) continue;
      if (recorded.source !== actual.source || recorded.symbol !== actual.symbol)
        result.errors.push(`${actual.id}: source or symbol changed`);
      const mappings = recorded.groups.flatMap(({ keys, ...group }) =>
        keys.map((key) => ({ ...group, key })),
      );
      result.errors.push(
        ...compareRegistry(
          actual.id,
          actual.items.map((item) => item.key),
          mappings.map((mapping) => mapping.key),
        ),
      );
      const metadata = recorded.metadata ?? {};
      for (const item of actual.items) {
        if (!metadataEqual(item.metadata, metadata[item.key]))
          result.errors.push(`${actual.id}: metadata changed or missing for ${item.key}`);
      }
      for (const key of Object.keys(metadata)) {
        if (!actual.items.some((item) => item.key === key))
          result.errors.push(`${actual.id}: removed metadata key ${key}`);
      }
      for (const mapping of mappings) {
        result.mappings++;
        try {
          result.errors.push(...validateMapping(mapping, tasks, await section(mapping.entry)));
          if (!scenarios.has(mapping.scenario)) {
            result.errors.push(
              ...validateScenario(mapping.scenario, await section(mapping.scenario)),
            );
            scenarios.add(mapping.scenario);
          }
        } catch (error) {
          result.errors.push(`${actual.id}/${mapping.key}: ${error.message}`);
        }
      }
    }
    const identifiers = new Set();
    for (const document of await adapters.readLedgerFiles(repositoryRoot)) {
      result.errors.push(
        ...(await adapters.checkLocalLinks(repositoryRoot, document.file, document.text)),
      );
      for (const [anchor, body] of markdownSections(document.text)) {
        const title = /^ {0,3}#{1,6}\s+(.+)$/m.exec(withoutFencedCode(body))?.[1];
        const id = /^SC-[A-Z]+-(?:[A-Z]\d{2}|\d{2,3})\b/i.exec(title ?? "")?.[0]?.toLowerCase();
        if (!id) continue;
        const reference = `${document.file.split(/[/\\]/).pop()}#${anchor}`;
        if (identifiers.has(id))
          result.errors.push(`${reference}: duplicate formal scenario ID ${id}`);
        identifiers.add(id);
        if (!/^[a-z0-9-]+$/.test(headingAnchor(title)))
          result.errors.push(`${reference}: formal scenario heading must use ASCII`);
        result.errors.push(...validateScenario(reference, body));
      }
    }
    result.scenarios = scenarios.size;
    result.ok = result.errors.length === 0;
  } catch (error) {
    result.errors.push(error instanceof Error ? error.message : String(error));
  }
  return result;
}
