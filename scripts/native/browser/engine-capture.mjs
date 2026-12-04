import { ActionError } from "./actions.mjs";
import { captureSnapshot, elementAt } from "./snapshot.mjs";

export function allowedBrowserURL(value) {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:" || url.protocol === "about:";
  } catch {
    return false;
  }
}

export async function installNavigationPolicy(context) {
  await context.route("**/*", async (route) => {
    const request = route.request();
    if (!request.isNavigationRequest()) return route.continue();
    let mainFrame = true;
    try {
      const frame = request.frame();
      mainFrame = !frame || frame === frame.page().mainFrame();
    } catch {
      mainFrame = true;
    }
    if (!mainFrame) return route.continue();
    if (!allowedBrowserURL(request.url())) return route.abort("blockedbyclient");
    return route.continue();
  });
}

export async function captureScreenshot(tab, options) {
  let png;
  if (options?.ref) {
    const selector = tab.refs.get(options.ref);
    if (!selector) throw new ActionError("ref_not_found", `元素引用 ${options.ref} 不存在`, "none");
    png = await tab.page.locator(selector).first().screenshot({ type: "png", timeout: 15_000 });
  } else {
    png = await tab.page.screenshot({
      type: "png",
      fullPage: options?.fullPage === true,
      clip: options?.clip,
      timeout: 15_000,
    });
  }
  return { png: png.toString("base64") };
}

export async function captureTabSnapshot(tab, options) {
  const snapshot = await captureSnapshot(tab.page, options || {});
  tab.refs.clear();
  for (const element of snapshot.elements) tab.refs.set(element.ref, element.selector);
  return snapshot;
}

export async function captureElementInfo(tab, x, y) {
  const element = await elementAt(tab.page, x, y);
  if (!element) return null;
  element.ref = `e${tab.refs.size + 1}`;
  tab.refs.set(element.ref, element.selector);
  return element;
}
