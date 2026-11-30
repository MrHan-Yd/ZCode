export function withoutFencedCode(markdown) {
  let fence;
  return markdown.replace(/^.*(?:\r?\n|$)/gm, (line) => {
    const marker = /^ {0,3}(`{3,}|~{3,})([^\r\n]*)/.exec(line);
    if (!fence && marker) {
      fence = { character: marker[1][0], length: marker[1].length };
      return line.replace(/[^\r\n]/g, " ");
    }
    if (!fence) return line;
    if (
      marker &&
      marker[1][0] === fence.character &&
      marker[1].length >= fence.length &&
      marker[2].trim() === ""
    )
      fence = undefined;
    return line.replace(/[^\r\n]/g, " ");
  });
}

export function headingAnchor(title) {
  return title
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .replace(/\s/g, "-");
}

export function markdownSections(markdown) {
  // 围栏中的 shell 注释不是标题；保留原偏移，避免示例成为条目或场景证据。
  const visible = withoutFencedCode(markdown);
  const headings = [...visible.matchAll(/^ {0,3}(#{1,6})\s+(.+?)\s*#*\s*$/gm)];
  const sections = new Map();
  const used = new Set();
  for (let index = 0; index < headings.length; index++) {
    const heading = headings[index];
    const slug = headingAnchor(heading[2]);
    let anchor = slug;
    for (let suffix = 1; used.has(anchor); suffix++) anchor = `${slug}-${suffix}`;
    used.add(anchor);
    let end = markdown.length;
    for (let next = index + 1; next < headings.length; next++) {
      if (headings[next][1].length <= heading[1].length) {
        end = headings[next].index;
        break;
      }
    }
    sections.set(anchor, markdown.slice(heading.index, end));
  }
  return sections;
}

export function ownSectionText(section) {
  const visible = withoutFencedCode(section);
  const headings = [...visible.matchAll(/^ {0,3}#{1,6}\s+.+$/gm)];
  return headings.length > 1 ? visible.slice(0, headings[1].index) : visible;
}

export function normalizedFieldLine(line) {
  return line
    .trim()
    .replace(/^[-*+]\s+/, "")
    .replace(/\*\*|__/g, "");
}
