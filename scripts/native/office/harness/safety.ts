const FORBIDDEN = new Set([
  "SCRIPT",
  "IFRAME",
  "FRAME",
  "OBJECT",
  "EMBED",
  "APPLET",
  "FORM",
  "INPUT",
  "SELECT",
  "TEXTAREA",
  "BUTTON",
  "BASE",
  "META",
  "LINK",
  "AUDIO",
  "VIDEO",
  "SOURCE",
  "FOREIGNOBJECT",
  "ANIMATE",
  "ANIMATETRANSFORM",
  "ANIMATEMOTION",
  "SET",
]);

/** 与当前 Office 合同一致：只接纳安全 Web 外链和非空文档锚点。 */
export function sanitizeHref(value: unknown): string | null {
  if (typeof value !== "string") return null;
  const href = value.trim();
  if (!href) return null;
  for (const character of href) {
    const point = character.codePointAt(0)!;
    if (point <= 0x1f || (point >= 0x7f && point <= 0x9f)) return null;
  }
  if (href.startsWith("#")) return href.length > 1 && !/[\s<>"']/u.test(href) ? href : null;
  if (!/^https?:\/\//iu.test(href)) return null;
  try {
    const url = new URL(href);
    return url.hostname && (url.protocol === "http:" || url.protocol === "https:") ? href : null;
  } catch {
    return null;
  }
}

export function isEmbeddedResource(value: string): boolean {
  const url = value.trim();
  if (
    /^data:(?:image\/|font\/|application\/(?:octet-stream|font|x-font|vnd\.ms-fontobject))/iu.test(
      url,
    )
  )
    return true;
  if (url.startsWith("#")) return sanitizeHref(url) !== null;
  if (url.startsWith("blob:")) {
    try {
      return new URL(url.slice(5)).origin === location.origin;
    } catch {
      return false;
    }
  }
  return false;
}

function safeCss(value: string): string {
  return value
    .replace(/@import\s+(?:url\([^)]*\)|[^;]+);?/giu, "")
    .replace(/url\(\s*(['"]?)(.*?)\1\s*\)/giu, (all: string, _quote: string, url: string) =>
      isEmbeddedResource(url) ? all : "none",
    );
}

export function sanitizeElement(element: Element): void {
  if (FORBIDDEN.has(element.tagName.toUpperCase())) {
    element.remove();
    return;
  }
  // attributes 是 live NamedNodeMap；删除期间必须遍历快照，不能直接 for-of。
  const attributes = Array.from(element.attributes);
  for (const attribute of attributes) {
    const name = attribute.name.toLowerCase();
    if (
      name.startsWith("on") ||
      [
        "srcdoc",
        "action",
        "formaction",
        "download",
        "target",
        "srcset",
        "ping",
        "autofocus",
      ].includes(name)
    ) {
      element.removeAttribute(attribute.name);
    } else if (name === "href" || name === "xlink:href") {
      const value =
        element.localName.toLowerCase() === "a"
          ? sanitizeHref(attribute.value)
          : isEmbeddedResource(attribute.value)
            ? attribute.value
            : null;
      if (value === null) element.removeAttribute(attribute.name);
      else if (value !== attribute.value) element.setAttribute(attribute.name, value);
    } else if (name === "src" || name === "poster" || name === "background") {
      if (!isEmbeddedResource(attribute.value)) element.removeAttribute(attribute.name);
    } else if (name === "style") {
      const clean = safeCss(attribute.value);
      if (clean !== attribute.value) element.setAttribute("style", clean);
    } else if (name === "contenteditable" && attribute.value !== "false") {
      element.setAttribute("contenteditable", "false");
    }
  }
  if (element.localName.toLowerCase() === "style") {
    const clean = safeCss(element.textContent ?? "");
    if (clean !== element.textContent) element.textContent = clean;
  }
  if (element instanceof HTMLImageElement) {
    if (element.loading !== "eager") element.loading = "eager";
    if (element.decoding !== "sync") element.decoding = "sync";
    if (!element.hasAttribute("src") && element.dataset.officeBlockedImage !== "true")
      element.dataset.officeBlockedImage = "true";
  }
}

export function sanitizeDom(root: ParentNode): void {
  if (root instanceof Element) sanitizeElement(root);
  root.querySelectorAll("*").forEach(sanitizeElement);
}

/** helper 只读几何并由原生 UI 打开外链；内容上下文从不导航/输入。 */
export function installSafety(root: HTMLElement): () => void {
  const stop = (event: Event) => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  const events = [
    "click",
    "auxclick",
    "dblclick",
    "submit",
    "keydown",
    "beforeinput",
    "input",
    "paste",
    "drop",
    "pointerdown",
    "contextmenu",
  ];
  events.forEach((name) => root.addEventListener(name, stop, true));
  sanitizeDom(root);
  const observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === "attributes" && record.target instanceof Element)
        sanitizeElement(record.target);
      for (const node of record.addedNodes) {
        if (node instanceof Element || node instanceof DocumentFragment) sanitizeDom(node);
      }
    }
  });
  observer.observe(root, { attributes: true, childList: true, subtree: true });
  return () => {
    observer.disconnect();
    events.forEach((name) => root.removeEventListener(name, stop, true));
  };
}
