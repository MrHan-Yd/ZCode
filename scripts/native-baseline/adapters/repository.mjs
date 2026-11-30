import { readFile, readdir, stat } from "node:fs/promises";
import path from "node:path";
import { localLedgerReference } from "../domain/coverage.mjs";
import { markdownSections, withoutFencedCode } from "../domain/markdown.mjs";
import { REGISTRY_DESCRIPTORS } from "./registries.mjs";
import { extractRegistry } from "./source-registry.mjs";

const LEDGER_DIRECTORY = "specs/native-desktop/nd00";

export async function readRegistryCatalog(repositoryRoot) {
  const sources = new Map();
  const registries = [];
  for (const descriptor of REGISTRY_DESCRIPTORS) {
    if (!sources.has(descriptor.source)) {
      sources.set(
        descriptor.source,
        await readFile(path.join(repositoryRoot, descriptor.source), "utf8"),
      );
    }
    registries.push({
      id: descriptor.id,
      source: descriptor.source,
      symbol: descriptor.symbol,
      items: extractRegistry(descriptor.source, sources.get(descriptor.source), descriptor),
    });
  }
  return registries;
}

export async function readBaselineSnapshot(repositoryRoot) {
  return JSON.parse(
    await readFile(path.join(repositoryRoot, LEDGER_DIRECTORY, "coverage.json"), "utf8"),
  );
}

export async function readTaskIds(repositoryRoot) {
  const text = withoutFencedCode(
    await readFile(
      path.join(repositoryRoot, "specs/native-desktop/reconstruction-tasks.md"),
      "utf8",
    ),
  );
  const ids = [...text.matchAll(/^### (ND\d{2})\b/gm)].map((match) => match[1]);
  if (new Set(ids).size !== ids.length) throw new Error("task catalog contains duplicate task IDs");
  return new Set(ids);
}

export async function readLedgerDocument(repositoryRoot, reference) {
  const parsed = localLedgerReference(reference);
  if (!parsed) throw new Error(`invalid local ledger reference: ${reference}`);
  const text = await readFile(path.join(repositoryRoot, LEDGER_DIRECTORY, parsed.file), "utf8");
  const section = markdownSections(text).get(parsed.anchor);
  if (!section) throw new Error(`${reference}: heading anchor is missing`);
  return section;
}

export async function readLedgerFiles(repositoryRoot) {
  const directory = path.join(repositoryRoot, LEDGER_DIRECTORY);
  const entries = await readdir(directory, { withFileTypes: true });
  return Promise.all(
    entries
      .filter((entry) => entry.isFile() && entry.name.endsWith(".md"))
      .map(async (entry) => ({
        file: path.join(directory, entry.name),
        text: await readFile(path.join(directory, entry.name), "utf8"),
      })),
  );
}

export async function checkLocalLinks(repositoryRoot, document, text) {
  const errors = [];
  // 示例链接不属于证据；引用式定义同样检查，防止换一种 Markdown 写法绕过路径验证。
  const visible = withoutFencedCode(text).replace(/(`+)[^`\r\n]*?\1/g, "");
  const targets = [...visible.matchAll(/\[[^\]\n]+\]\(([^)\s]+)(?:\s+"[^"\n]*")?\)/g)].map(
    (match) => match[1],
  );
  const definitions = new Map();
  for (const match of visible.matchAll(
    /^ {0,3}\[([^\]\n]+)\]:\s*<?([^>\s]+)>?(?:\s+"[^"\n]*")?\s*$/gm,
  )) {
    definitions.set(match[1].trim().toLowerCase(), match[2]);
    targets.push(match[2]);
  }
  for (const match of visible.matchAll(/\[([^\]\n]+)\]\[([^\]\n]*)\]/g)) {
    const label = (match[2] || match[1]).trim().toLowerCase();
    if (!definitions.has(label))
      errors.push(`${path.relative(repositoryRoot, document)}: undefined link reference ${label}`);
  }
  for (const href of targets) {
    if (/^(?:https?:|mailto:)/.test(href)) continue;
    const [rawFile, anchor] = href.split("#");
    let target;
    try {
      target = rawFile
        ? path.resolve(path.dirname(document), decodeURIComponent(rawFile))
        : document;
      const relative = path.relative(repositoryRoot, target);
      if (relative === ".." || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative)) {
        throw new Error("link escapes repository");
      }
      const info = await stat(target);
      if (!info.isFile()) throw new Error("link target is not a file");
      if (anchor && target.endsWith(".md")) {
        const targetText = target === document ? text : await readFile(target, "utf8");
        if (!markdownSections(targetText).has(decodeURIComponent(anchor)))
          throw new Error("heading anchor is missing");
      }
    } catch (error) {
      errors.push(
        `${path.relative(repositoryRoot, document)}: invalid link ${href} (${error.message})`,
      );
    }
  }
  return errors;
}
