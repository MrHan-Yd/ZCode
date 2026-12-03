// 页面快照：在页面内一次遍历生成可交互元素与语义 DOM；ref 按 DOM 序分配。
// 只返回可定位、可读的事实，不转储整页 HTML。

const SNAPSHOT_LIMIT = 400;

export async function captureSnapshot(page, options = {}) {
  const maxElements = Math.min(1000, Math.max(1, options.maxElements ?? 300));
  const includeHidden = options.includeHidden === true;
  return page.evaluate(
    ({ maxElements, includeHidden, domLimit }) => {
      const INTERACTIVE =
        'a[href],button,input,select,textarea,summary,label,[role],[contenteditable="true"],[onclick],[tabindex]';
      const SEMANTIC = "h1,h2,h3,h4,h5,h6,p,li,td,th,blockquote,pre,article,section,main,nav,header,footer,form";
      const cssEscape = (value) => (window.CSS && CSS.escape ? CSS.escape(value) : value.replace(/[^a-zA-Z0-9_-]/g, "\\$&"));
      const cssPath = (element) => {
        if (element.id && document.querySelectorAll(`#${cssEscape(element.id)}`).length === 1) {
          return `#${cssEscape(element.id)}`;
        }
        const parts = [];
        let node = element;
        while (node && node.nodeType === 1 && parts.length < 8) {
          if (node.id) {
            parts.unshift(`#${cssEscape(node.id)}`);
            break;
          }
          const tag = node.tagName.toLowerCase();
          const parent = node.parentElement;
          if (!parent) {
            parts.unshift(tag);
            break;
          }
          const same = Array.from(parent.children).filter((child) => child.tagName === node.tagName);
          const index = same.indexOf(node) + 1;
          parts.unshift(same.length > 1 ? `${tag}:nth-of-type(${index})` : tag);
          node = parent;
        }
        return parts.join(" > ");
      };
      const xpathOf = (element) => {
        const parts = [];
        let node = element;
        while (node && node.nodeType === 1) {
          const index = Array.from(node.parentElement?.children || []).filter((c) => c.tagName === node.tagName).indexOf(node) + 1;
          parts.unshift(`${node.tagName.toLowerCase()}[${index}]`);
          node = node.parentElement;
        }
        return `/${parts.join("/")}`;
      };
      const visibleOf = (element) => {
        const rect = element.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0) return { visible: false, rect };
        const style = getComputedStyle(element);
        return { visible: style.visibility !== "hidden" && style.display !== "none", rect };
      };
      const nameOf = (element) => {
        const labelledBy = element.getAttribute("aria-labelledby");
        const labelled = labelledBy
          ? labelledBy
              .split(/\s+/)
              .map((id) => document.getElementById(id)?.textContent || "")
              .join(" ")
              .trim()
          : "";
        const candidates = [
          element.getAttribute("aria-label"),
          labelled,
          element.getAttribute("alt"),
          element.getAttribute("placeholder"),
          element.getAttribute("title"),
          (element.innerText || element.textContent || "").trim(),
        ];
        for (const candidate of candidates) {
          if (candidate) return candidate.replace(/\s+/g, " ").slice(0, 160);
        }
        return undefined;
      };
      const roleOf = (element) => {
        const explicit = element.getAttribute("role");
        if (explicit) return explicit;
        const tag = element.tagName.toLowerCase();
        if (tag === "a") return "link";
        if (tag === "button" || tag === "summary") return "button";
        if (tag === "select") return "combobox";
        if (tag === "textarea") return "textbox";
        if (tag === "label") return "label";
        if (tag === "input") {
          const type = (element.getAttribute("type") || "text").toLowerCase();
          if (type === "checkbox") return "checkbox";
          if (type === "radio") return "radio";
          if (type === "submit" || type === "button" || type === "reset") return "button";
          if (type === "range") return "slider";
          if (type === "number") return "spinbutton";
          return "textbox";
        }
        return element.getAttribute("contenteditable") === "true" ? "textbox" : undefined;
      };
      const attributesOf = (element) => {
        const allowed = ["id", "name", "type", "role", "aria-label", "placeholder", "title", "data-testid", "href"];
        const attributes = {};
        for (const key of allowed) {
          const value = element.getAttribute(key);
          if (value) attributes[key] = value.slice(0, 300);
        }
        return Object.keys(attributes).length > 0 ? attributes : undefined;
      };
      const valueOf = (element) => {
        if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) return element.value.slice(0, 300);
        if (element instanceof HTMLSelectElement) return element.value.slice(0, 300);
        return undefined;
      };

      const refByElement = new Map();
      const pairs = [];
      const elements = [];
      let truncated = false;
      const interactive = Array.from(document.querySelectorAll(INTERACTIVE));
      for (const element of interactive) {
        if (elements.length >= maxElements) {
          truncated = true;
          break;
        }
        const { visible, rect } = visibleOf(element);
        if (!visible && !includeHidden) continue;
        const ref = `e${elements.length + 1}`;
        refByElement.set(element, ref);
        const entry = {
          ref,
          tag: element.tagName.toLowerCase(),
          selector: cssPath(element),
          xpath: xpathOf(element),
          rect: {
            x: Math.round(rect.x * 100) / 100,
            y: Math.round(rect.y * 100) / 100,
            width: Math.round(rect.width * 100) / 100,
            height: Math.round(rect.height * 100) / 100,
          },
          inViewport: rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth,
        };
        const role = roleOf(element);
        const name = nameOf(element);
        const text = (element.innerText || "").replace(/\s+/g, " ").trim().slice(0, 300);
        const value = valueOf(element);
        const attributes = attributesOf(element);
        if (role) entry.role = role;
        if (name) entry.name = name;
        if (text) entry.text = text;
        if (value !== undefined) entry.value = value;
        if (element.disabled === true) entry.disabled = true;
        if (element instanceof HTMLInputElement && (element.type === "checkbox" || element.type === "radio")) entry.checked = element.checked;
        if (attributes) entry.attributes = attributes;
        pairs.push({ element, entry });
        elements.push(entry);
      }
      for (const { element, entry } of pairs) {
        let parent = element.parentElement;
        while (parent) {
          const ref = refByElement.get(parent);
          if (ref) {
            entry.parentRef = ref;
            break;
          }
          parent = parent.parentElement;
        }
      }

      const dom = [];
      let domTruncated = false;
      const semantic = Array.from(document.querySelectorAll(SEMANTIC));
      for (const element of semantic) {
        if (dom.length >= domLimit) {
          domTruncated = true;
          break;
        }
        const { visible } = visibleOf(element);
        if (!visible && !includeHidden) continue;
        let depth = 0;
        for (let parent = element.parentElement; parent; parent = parent.parentElement) depth += 1;
        const node = {
          tag: element.tagName.toLowerCase(),
          depth: Math.min(depth, 80),
          inViewport: (() => {
            const rect = element.getBoundingClientRect();
            return rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth;
          })(),
        };
        const ref = refByElement.get(element);
        if (ref) node.ref = ref;
        const role = roleOf(element);
        const name = nameOf(element);
        const text = (element.innerText || "").replace(/\s+/g, " ").trim().slice(0, 240);
        if (role) node.role = role;
        if (name) node.name = name;
        if (text) node.text = text;
        dom.push(node);
      }

      return {
        url: location.href,
        title: document.title,
        elements,
        dom,
        truncated: truncated || domTruncated,
      };
    },
    { maxElements, includeHidden, domLimit: SNAPSHOT_LIMIT },
  );
}

export async function elementAt(page, x, y) {
  return page.evaluate(
    ({ x, y }) => {
      const target = document.elementFromPoint(x, y);
      if (!target) return null;
      const INTERACTIVE =
        'a[href],button,input,select,textarea,summary,label,[role],[contenteditable="true"],[onclick],[tabindex]';
      let element = target;
      while (element && element !== document.body && !element.matches(INTERACTIVE)) element = element.parentElement;
      if (!element || element === document.body) element = target;
      const rect = element.getBoundingClientRect();
      const style = getComputedStyle(element);
      const visible = rect.width > 0 && rect.height > 0 && style.visibility !== "hidden" && style.display !== "none";
      if (!visible) return null;
      const cssEscape = (value) => (window.CSS && CSS.escape ? CSS.escape(value) : value.replace(/[^a-zA-Z0-9_-]/g, "\\$&"));
      const cssPath = (node) => {
        if (node.id && document.querySelectorAll(`#${cssEscape(node.id)}`).length === 1) return `#${cssEscape(node.id)}`;
        const parts = [];
        let current = node;
        while (current && current.nodeType === 1 && parts.length < 8) {
          if (current.id) {
            parts.unshift(`#${cssEscape(current.id)}`);
            break;
          }
          const tag = current.tagName.toLowerCase();
          const parent = current.parentElement;
          if (!parent) {
            parts.unshift(tag);
            break;
          }
          const same = Array.from(parent.children).filter((child) => child.tagName === current.tagName);
          parts.unshift(same.length > 1 ? `${tag}:nth-of-type(${same.indexOf(current) + 1})` : tag);
          current = parent;
        }
        return parts.join(" > ");
      };
      const xpathOf = (node) => {
        const parts = [];
        let current = node;
        while (current && current.nodeType === 1) {
          const index = Array.from(current.parentElement?.children || []).filter((c) => c.tagName === current.tagName).indexOf(current) + 1;
          parts.unshift(`${current.tagName.toLowerCase()}[${index}]`);
          current = current.parentElement;
        }
        return `/${parts.join("/")}`;
      };
      const selected = (window.getSelection?.() || "").toString().slice(0, 300);
      return {
        tag: element.tagName.toLowerCase(),
        role: element.getAttribute("role") || undefined,
        name:
          element.getAttribute("aria-label") ||
          (element.innerText || "").replace(/\s+/g, " ").trim().slice(0, 160) ||
          undefined,
        text: selected || undefined,
        selector: cssPath(element),
        xpath: xpathOf(element),
        rect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height },
        inViewport: rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth,
      };
    },
    { x, y },
  );
}
