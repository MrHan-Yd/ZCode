export const MAX_SUMMARY_LENGTH = 200;

const H1_PATTERN = /^#[ \t]+(.+?)[ \t]*#*[ \t]*$/;
const H2_PATTERN = /^##[ \t]+(.+?)[ \t]*#*[ \t]*$/;
const ANY_HEADING_PATTERN = /^#{1,6}[ \t]+/;
const HORIZONTAL_RULE_PATTERN = /^(---|\*\*\*|___)\s*$/;
const FENCE_OPEN_PATTERN = /^ {0,3}(`{3,}|~{3,})/;
const FENCE_CLOSE_PATTERN = /^ {0,3}(`{3,}|~{3,})[ \t]*$/;

interface FenceState {
  char: "`" | "~";
  length: number;
}

function parseFence(line: string, pattern: RegExp): FenceState | null {
  const match = pattern.exec(line);
  const marker = match?.[1];
  if (!marker) return null;
  const char = marker[0];
  if (char !== "`" && char !== "~") return null;
  return { char, length: marker.length };
}

function closesFence(line: string, fence: FenceState): boolean {
  const close = parseFence(line, FENCE_CLOSE_PATTERN);
  return Boolean(close && close.char === fence.char && close.length >= fence.length);
}

/** 遍历代码围栏外的行；visit 返回 false 时提前停止。 */
function walkOutsideFences(
  content: string,
  visit: (line: string, index: number) => boolean | void,
): void {
  const lines = content.split(/\r?\n/);
  let fence: FenceState | null = null;
  for (let index = 0; index < lines.length; index += 1) {
    const line = lines[index] ?? "";
    if (fence) {
      if (closesFence(line, fence)) fence = null;
      continue;
    }
    const open = parseFence(line, FENCE_OPEN_PATTERN);
    if (open) {
      fence = open;
      continue;
    }
    if (visit(line, index) === false) return;
  }
}

function headingTitle(line: string, pattern: RegExp): string | null {
  const match = pattern.exec(line);
  const title = match?.[1]?.trim();
  return title ? title : null;
}

/** 提取所有二级标题（`## `），跳过代码围栏里的内容。 */
export function extractSections(content: string): string[] {
  const sections: string[] = [];
  walkOutsideFences(content, (line) => {
    const title = headingTitle(line, H2_PATTERN);
    if (title) sections.push(title);
  });
  return sections;
}

/** 提取首个一级标题（`# `），跳过代码围栏里的内容。 */
export function extractTitle(content: string): string | null {
  let found: string | null = null;
  walkOutsideFences(content, (line) => {
    const title = headingTitle(line, H1_PATTERN);
    if (title) {
      found = title;
      return false;
    }
    return undefined;
  });
  return found;
}

/** 缺省摘要：H1 之后、首个标题前的首段正文；无 H1 或标题先行时为空串。 */
export function deriveSummary(content: string): string {
  const lines = content.split(/\r?\n/);
  let fence: FenceState | null = null;
  let h1Seen = false;
  const paragraph: string[] = [];
  for (const line of lines) {
    if (fence) {
      if (closesFence(line, fence)) fence = null;
      continue;
    }
    const open = parseFence(line, FENCE_OPEN_PATTERN);
    if (open) {
      if (h1Seen && paragraph.length > 0) break;
      fence = open;
      continue;
    }
    if (!h1Seen) {
      if (headingTitle(line, H1_PATTERN)) h1Seen = true;
      continue;
    }
    const trimmed = line.trim();
    if (ANY_HEADING_PATTERN.test(trimmed)) break;
    if (trimmed === "" || HORIZONTAL_RULE_PATTERN.test(trimmed)) {
      if (paragraph.length > 0) break;
      continue;
    }
    paragraph.push(trimmed);
  }
  if (paragraph.length === 0) return "";
  const text = paragraph.join(" ").replace(/\s+/g, " ").trim();
  return text.length > MAX_SUMMARY_LENGTH ? `${text.slice(0, MAX_SUMMARY_LENGTH - 1)}…` : text;
}

/** 返回指定 `##` 章节（含标题行到下一个 `##` 前）；先精确匹配，再大小写不敏感匹配。 */
export function sliceSection(content: string, section: string): string | null {
  const wanted = section.trim();
  if (!wanted) return null;
  const lines = content.split(/\r?\n/);
  const headings: Array<{ index: number; title: string }> = [];
  walkOutsideFences(content, (line, index) => {
    const title = headingTitle(line, H2_PATTERN);
    if (title) headings.push({ index, title });
  });
  const lowerWanted = wanted.toLowerCase();
  const match =
    headings.find((heading) => heading.title === wanted) ??
    headings.find((heading) => heading.title.toLowerCase() === lowerWanted);
  if (!match) return null;
  const position = headings.indexOf(match);
  const next = headings[position + 1];
  const end = next ? next.index : lines.length;
  return lines.slice(match.index, end).join("\n").trimEnd();
}
