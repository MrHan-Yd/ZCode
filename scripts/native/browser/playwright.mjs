// Playwright 能力层：内容引擎直接持有真实 Page，locator/等待/快照走原生 API。
import { ActionError } from "./actions.mjs";

const DEFAULT_TIMEOUT = 3_000;
const MAX_TIMEOUT = 30_000;

function budget(value) {
  if (!Number.isFinite(value) || value <= 0) return DEFAULT_TIMEOUT;
  return Math.min(MAX_TIMEOUT, Math.max(100, Math.round(value)));
}

function modifierNames(mods) {
  return (mods || []).map((mod) => (mod === "ControlOrMeta" ? (process.platform === "darwin" ? "Meta" : "Control") : mod));
}

function locatorFor(page, selector) {
  return page.locator(selector).first();
}

function elementInfoRuntime(options) {
  const cssEscape = (value) => globalThis.CSS?.escape?.(value) ?? value.replace(/[^\w-]/g, "\\$&");
  const roleOf = (element) =>
    element.getAttribute("role") ??
    (element.matches("button,input[type=button],input[type=submit]")
      ? "button"
      : element.matches("a[href]")
        ? "link"
        : element.matches("input:not([type]),input[type=text],textarea")
          ? "textbox"
          : null);
  const interactable = (element) =>
    Boolean(roleOf(element) || element.matches("input,select,textarea,[tabindex],[contenteditable]"));
  return document
    .elementsFromPoint(options.x, options.y)
    .filter((element) => options.includeNonInteractable || interactable(element))
    .map((element) => {
      const rect = element.getBoundingClientRect();
      const candidates = [];
      if (element.id) candidates.push(`#${cssEscape(element.id)}`);
      const testId = element.getAttribute("data-testid");
      if (testId) candidates.push(`[data-testid=${JSON.stringify(testId)}]`);
      const aria = element.getAttribute("aria-label");
      if (aria) candidates.push(`[aria-label=${JSON.stringify(aria)}]`);
      candidates.push(element.tagName.toLowerCase());
      return {
        tagName: element.tagName.toLowerCase(),
        role: roleOf(element),
        visibleText: element.innerText?.trim() || element.value || null,
        ariaName: element.getAttribute("aria-label") || element.innerText?.trim() || null,
        testId,
        boundingBox: { x: rect.x, y: rect.y, width: rect.width, height: rect.height },
        preview: element.outerHTML.slice(0, 300),
        selector: { primary: candidates[0] ?? null, candidates: [...new Set(candidates)] },
      };
    });
}

function overlayRuntime(options) {
  const id = "__zcode-playwright-element-screenshot-overlay";
  document.getElementById(id)?.remove();
  if (options.remove) return;
  const root = document.createElement("div");
  root.id = id;
  root.style.cssText = "position:fixed;inset:0;pointer-events:none;z-index:2147483647";
  for (const element of document.elementsFromPoint(options.x, options.y)) {
    const rect = element.getBoundingClientRect();
    const box = document.createElement("div");
    box.style.cssText = `position:absolute;left:${rect.x}px;top:${rect.y}px;width:${rect.width}px;height:${rect.height}px;border:2px solid #ff2d55;box-sizing:border-box`;
    root.append(box);
  }
  const point = document.createElement("div");
  point.style.cssText = `position:absolute;left:${options.x - 4}px;top:${options.y - 4}px;width:8px;height:8px;border-radius:50%;background:#ff2d55`;
  root.append(point);
  document.documentElement.append(root);
}

async function locatorValue(page, action, timeout) {
  const locator = locatorFor(page, action.selector);
  const force = action.force === true;
  const mods = modifierNames(action.modifiers);
  switch (action.operation) {
    case "click": {
      await locator.click({ button: action.button || "left", modifiers: mods, force, timeout });
      return undefined;
    }
    case "dblclick": {
      await locator.dblclick({ button: action.button || "left", modifiers: mods, force, timeout });
      return undefined;
    }
    case "fill": {
      await locator.fill(String(action.value ?? ""), { force, timeout });
      return undefined;
    }
    case "press": {
      await locator.press(String(action.value ?? ""), { timeout });
      return undefined;
    }
    case "selectOption": {
      await locator.selectOption(action.selections || [], { force, timeout });
      return undefined;
    }
    case "setChecked": {
      await locator.setChecked(action.checked !== false, { force, timeout });
      return undefined;
    }
    case "waitFor": {
      await locator.waitFor({ state: action.state || "visible", timeout });
      return undefined;
    }
    case "allTextContents":
      return locator.allTextContents();
    case "count":
      return locator.count();
    case "getAttribute":
      return locator.getAttribute(String(action.attribute ?? ""));
    case "innerText":
      return locator.innerText();
    case "textContent":
      return locator.textContent();
    case "isEnabled":
      return locator.isEnabled();
    case "isVisible":
      return locator.isVisible();
    case "evaluate": {
      if (action.expressionKind === "function") {
        return locator.evaluate(action.expression, action.arg);
      }
      const expression = action.expression || "el => el.outerHTML";
      return locator.evaluate(expression, action.arg);
    }
    case "downloadMedia":
      throw new ActionError("capability_unsupported", "playwright.locator.downloadMedia 尚未实现", "none");
    default:
      throw new ActionError("capability_unsupported", `不支持的 locator 操作 ${action.operation}`, "none");
  }
}

export async function handlePlaywright(page, action) {
  if (action.name === "domSnapshot") {
    const aria = await page.locator("body").ariaSnapshot({ timeout: MAX_TIMEOUT }).catch(() => "");
    return {
      value: {
        url: page.url(),
        title: await page.title().catch(() => ""),
        ariaSnapshot: aria.slice(0, 200_000),
      },
    };
  }
  if (action.name === "elementInfo") {
    const value = await page.evaluate(elementInfoRuntime, {
      x: action.x,
      y: action.y,
      includeNonInteractable: action.includeNonInteractable,
    });
    return { value };
  }
  if (action.name === "elementScreenshot") {
    await page.evaluate(overlayRuntime, { x: action.x, y: action.y });
    try {
      const png = await page.screenshot({ type: "png", timeout: MAX_TIMEOUT });
      return { image: png.toString("base64") };
    } finally {
      await page.evaluate(overlayRuntime, { x: action.x, y: action.y, remove: true }).catch(() => {});
    }
  }
  if (action.name === "evaluate") {
    const timeout = budget(action.timeoutMs);
    const arg = action.arg;
    const expression =
      action.expressionKind === "function"
        ? `(${action.expression})(${JSON.stringify(arg)})`
        : `(() => { const arg = ${JSON.stringify(arg)}; return (${action.expression}); })()`;
    const value = await page.evaluate(expression);
    return { value: value === undefined ? null : value, elapsedMs: timeout };
  }
  if (action.name === "waitForLoadState") {
    await page.waitForLoadState(action.state || "load", { timeout: budget(action.timeoutMs) });
    return {};
  }
  if (action.name === "waitForURL") {
    await page.waitForURL(action.url, {
      waitUntil: action.waitUntil || "load",
      timeout: budget(action.timeoutMs),
    });
    return { value: page.url() };
  }
  if (action.name === "locator") {
    const value = await locatorValue(page, action, budget(action.timeoutMs));
    return { value: value === undefined ? null : value };
  }
  throw new ActionError("capability_unsupported", `playwright.${action.name} 不属于页面能力`, "none");
}
