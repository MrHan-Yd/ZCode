import { normalizedFieldLine, ownSectionText } from "./markdown.mjs";
export { markdownSections } from "./markdown.mjs";

const CLASSIC_STATES = new Set(["implemented", "conditional", "hidden", "unavailable"]);
const NATIVE_STATES = new Set(["planned", "framework-only", "missing-native-evidence"]);
const VERIFICATION_STATES = new Set(["source-reviewed", "planned", "passed", "failed", "blocked"]);
const SCENARIO_FIELDS = [
  ["setup", "设置", "前置"],
  ["action", "动作"],
  ["assertions", "断言"],
  ["required evidence", "所需证据", "证据"],
  ["status", "状态"],
];

export function localLedgerReference(value) {
  if (typeof value !== "string") return null;
  const match = /^([a-z0-9][a-z0-9-]*\.md)#([a-z0-9][a-z0-9-]*)$/.exec(value);
  return match ? { file: match[1], anchor: match[2] } : null;
}

function scenarioId(reference) {
  return localLedgerReference(reference)?.anchor.match(
    /^sc-[a-z]+-(?:[a-z]\d{2}|\d{2,3})(?=-|$)/,
  )?.[0];
}

export function compareRegistry(id, actual, recorded) {
  const errors = [];
  for (const [label, items] of [
    ["source", actual],
    ["ledger", recorded],
  ]) {
    const seen = new Set();
    for (const item of items) {
      if (seen.has(item)) errors.push(`${id}: duplicate ${label} key ${item}`);
      seen.add(item);
    }
  }
  const actualSet = new Set(actual);
  const recordedSet = new Set(recorded);
  for (const key of actualSet) {
    if (!recordedSet.has(key)) errors.push(`${id}: unmapped source key ${key}`);
  }
  for (const key of recordedSet) {
    if (!actualSet.has(key)) errors.push(`${id}: removed source key ${key}`);
  }
  return errors;
}

function entryBindingErrors(mapping, section) {
  // 只能用本条目的声明对账；无关子节、示例或另一 key 的 task/scenario 不能补齐关联。
  const ownText = ownSectionText(section);
  const lines = ownText.split(/\r?\n/).map(normalizedFieldLine);
  const registryLines = lines.filter((line) => /^Registry\s*[:：]/i.test(line));
  const keyed = registryLines.filter((line) => {
    const key = /(?:^|;)\s*key\s*:\s*`?([^`;]+)`?\s*(?:;|$)/i.exec(line)?.[1]?.trim();
    return key === mapping.key;
  });
  const groups = registryLines.filter(
    (line) => /;\s*group\s*:/i.test(line) && !/;\s*key\s*:/i.test(line),
  );
  const listedKeys = new Set(
    lines
      .filter((line) => /^(?:Keys?|逐\s*key)(?=\s*[:：（(])/i.test(line))
      .flatMap((line) => [...line.matchAll(/`([^`]+)`/g)].map((match) => match[1])),
  );
  const candidates = keyed.length
    ? keyed
    : groups.length
      ? listedKeys.has(mapping.key)
        ? groups
        : []
      : registryLines.length
        ? []
        : lines.filter((line) => /^(?:Task|Tasks|主归属|主任务)\s*[:：]/i.test(line));
  const id = scenarioId(mapping.scenario);
  const errors = [];
  if (!ownText.includes(`\`${mapping.key}\``))
    errors.push(`${mapping.key}: entry does not list registry key`);
  if (
    !candidates.some((line) => {
      const tasks = line.match(/\bND\d{2}\b/g) ?? [];
      const ids = line.match(/\bSC-[A-Z]+-(?:[A-Z]\d{2}|\d{2,3})\b/gi) ?? [];
      return (
        mapping.tasks.every((task) => tasks.includes(task)) &&
        ids.some((value) => value.toLowerCase() === id)
      );
    })
  )
    errors.push(`${mapping.key}: entry task/scenario binding does not match mapping`);
  return errors;
}

export function validateMapping(mapping, taskIds, entrySection) {
  if (!mapping || typeof mapping !== "object") return ["mapping: invalid object"];
  const prefix = mapping.key ?? "mapping";
  const errors = [];
  if (typeof mapping.key !== "string" || mapping.key.length === 0)
    errors.push(`${prefix}: invalid key`);
  if (!Array.isArray(mapping.tasks) || mapping.tasks.length === 0) {
    errors.push(`${prefix}: tasks are required`);
  } else {
    const seen = new Set();
    for (const task of mapping.tasks) {
      if (!/^ND\d{2}$/.test(task) || !taskIds.has(task))
        errors.push(`${prefix}: invalid task ${task}`);
      if (seen.has(task)) errors.push(`${prefix}: duplicate task ${task}`);
      seen.add(task);
    }
  }
  if (!localLedgerReference(mapping.entry)) errors.push(`${prefix}: invalid entry reference`);
  if (!scenarioId(mapping.scenario)) errors.push(`${prefix}: invalid formal scenario reference`);
  if (!CLASSIC_STATES.has(mapping.classic)) errors.push(`${prefix}: invalid classic state`);
  if (!NATIVE_STATES.has(mapping.native) && !/^blocked:B0[1-7]$/.test(mapping.native ?? ""))
    errors.push(`${prefix}: invalid native state`);
  if (!entrySection) errors.push(`${prefix}: entry section is missing`);
  else if (Array.isArray(mapping.tasks)) errors.push(...entryBindingErrors(mapping, entrySection));
  return errors;
}

export function validateScenario(reference, section) {
  if (!section) return [`${reference}: formal scenario section is missing`];
  const rawLines = ownSectionText(section).split(/\r?\n/);
  const lines = rawLines.map(normalizedFieldLine);
  const errors = [];
  for (const labels of SCENARIO_FIELDS) {
    const pattern = new RegExp(
      `^(?:${labels.join("|")})(?:\\s*[（(][^）)]*[）)])?\\s*[:：]\\s*(.*)$`,
      "i",
    );
    const values = [];
    for (let index = 0; index < lines.length; index++) {
      const match = pattern.exec(lines[index]);
      if (!match) continue;
      let value = match[1];
      for (let next = index + 1; next < rawLines.length && /^\s{2,}\S/.test(rawLines[next]); next++)
        value += ` ${rawLines[next].trim()}`;
      values.push(value);
    }
    if (values.length !== 1 || values[0].trim().length === 0) {
      errors.push(`${reference}: scenario requires one nonempty ${labels[0]}`);
    } else if (labels[0] === "status") {
      const state = /^[a-z]+(?:-[a-z]+)*/i.exec(values[0].trim())?.[0]?.toLowerCase();
      if (!VERIFICATION_STATES.has(state))
        errors.push(`${reference}: invalid verification status ${state ?? "empty"}`);
    }
  }
  return errors;
}

export function metadataEqual(actual, recorded) {
  if (
    !actual ||
    !recorded ||
    typeof actual !== "object" ||
    typeof recorded !== "object" ||
    Array.isArray(actual) ||
    Array.isArray(recorded)
  )
    return false;
  const keys = Object.keys(actual).sort();
  return (
    JSON.stringify(keys) === JSON.stringify(Object.keys(recorded).sort()) &&
    keys.every((key) => actual[key] === recorded[key])
  );
}
