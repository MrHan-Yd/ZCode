import { LIMITS, PAGE_SURFACE, PAGE_WRAPPER } from "./contract.js";

export function raceAbort<T>(promise: Promise<T>, signal: AbortSignal): Promise<T> {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const abort = () => reject(signal.reason);
    signal.addEventListener("abort", abort, { once: true });
    promise.then(resolve, reject).finally(() => signal.removeEventListener("abort", abort));
  });
}

export function waitForDom(
  root: HTMLElement,
  predicate: () => boolean,
  signal: AbortSignal,
): Promise<void> {
  signal.throwIfAborted();
  if (predicate()) return Promise.resolve();
  return new Promise((resolve, reject) => {
    const finish = (error?: unknown) => {
      observer.disconnect();
      signal.removeEventListener("abort", abort);
      if (error) reject(error);
      else resolve();
    };
    const abort = () => finish(signal.reason);
    const observer = new MutationObserver(() => {
      try {
        if (predicate()) finish();
      } catch (error) {
        finish(error);
      }
    });
    observer.observe(root, {
      subtree: true,
      childList: true,
      attributes: true,
      characterData: true,
    });
    signal.addEventListener("abort", abort, { once: true });
    if (predicate()) finish();
  });
}

export function pageElements(root: HTMLElement): HTMLElement[] {
  const wrappers = [...root.querySelectorAll<HTMLElement>(PAGE_WRAPPER)];
  if (wrappers.length === 0 || wrappers.length > LIMITS.pages)
    throw new Error("Word 页数无效或超过 2048 页上限");
  return wrappers.map((wrapper, index) => {
    if (Number(wrapper.dataset.docxPageIndex) !== index) throw new Error("Word 页面索引不连续");
    const surface = wrapper.matches(PAGE_SURFACE)
      ? wrapper
      : wrapper.querySelector<HTMLElement>(PAGE_SURFACE);
    if (!surface) throw new Error("Word 页面虚拟占位，未取得完整分页 DOM");
    return surface;
  });
}

function imageReady(image: HTMLImageElement, signal: AbortSignal): Promise<void> {
  if (image.dataset.officeBlockedImage === "true" || !image.hasAttribute("src"))
    return Promise.resolve();
  const decode = async () => {
    if (image.naturalWidth === 0) throw new Error("Word 内嵌图片加载失败");
    await raceAbort(image.decode(), signal);
  };
  if (image.complete) return decode();
  return new Promise<void>((resolve, reject) => {
    const clear = () => {
      image.removeEventListener("load", loaded);
      image.removeEventListener("error", failed);
      signal.removeEventListener("abort", abort);
    };
    const loaded = () => {
      clear();
      decode().then(resolve, reject);
    };
    const failed = () => {
      clear();
      reject(new Error("Word 内嵌图片加载失败"));
    };
    const abort = () => {
      clear();
      reject(signal.reason);
    };
    image.addEventListener("load", loaded, { once: true });
    image.addEventListener("error", failed, { once: true });
    signal.addEventListener("abort", abort, { once: true });
    if (image.complete) loaded();
  });
}

/** fonts.ready 和每张图的 load/decode 是排版前置条件，失败不得吞掉。 */
export async function resourcesReady(root: HTMLElement, signal: AbortSignal): Promise<void> {
  root.getBoundingClientRect();
  await Promise.all([
    raceAbort(document.fonts.ready, signal),
    ...[...root.querySelectorAll<HTMLImageElement>("img")].map((image) =>
      imageReady(image, signal),
    ),
  ]);
  for (const font of document.fonts) {
    if (font.status === "error") throw new Error("Word 内嵌字体加载失败");
  }
}

function frame(signal: AbortSignal): Promise<void> {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const abort = () => {
      cancelAnimationFrame(id);
      reject(signal.reason);
    };
    const id = requestAnimationFrame(() => {
      signal.removeEventListener("abort", abort);
      resolve();
    });
    signal.addEventListener("abort", abort, { once: true });
  });
}

/** 连续已提交绘制帧无 DOM/尺寸变动才发布；不使用 sleep 或估计页面高度。 */
export async function layoutReady(
  root: HTMLElement,
  signal: AbortSignal,
  expectedPages?: () => number,
): Promise<void> {
  let revision = 0;
  const mutation = new MutationObserver(() => {
    revision += 1;
  });
  const resize = new ResizeObserver(() => {
    revision += 1;
  });
  const observed = new WeakSet<Element>();
  mutation.observe(root, { subtree: true, childList: true, attributes: true, characterData: true });
  resize.observe(root);
  observed.add(root);
  try {
    let previous = "";
    let stable = 0;
    while (stable < 4) {
      const before = revision;
      await resourcesReady(root, signal);
      await frame(signal);
      const pages = pageElements(root);
      const signature = pages
        .map((page) => {
          // Chromium 对反复 observe 同一元素仍会重新投递初始尺寸，导致屏障
          // 永远被自身唤醒；每个 DOM 节点只注册一次，真实 resize 仍推进 revision。
          if (!observed.has(page)) {
            observed.add(page);
            resize.observe(page);
          }
          const bounds = page.getBoundingClientRect();
          return `${bounds.width},${bounds.height},${page.childElementCount}`;
        })
        .join("|");
      const wrappersVisible = [...root.querySelectorAll<HTMLElement>(PAGE_WRAPPER)].every(
        (wrapper) => getComputedStyle(wrapper).visibility === "visible",
      );
      if (
        !root.querySelector('[data-docx-initial-layout-overlay="true"]') &&
        wrappersVisible &&
        (!expectedPages || expectedPages() === pages.length) &&
        before === revision &&
        signature === previous
      )
        stable += 1;
      else stable = 0;
      previous = signature;
    }
  } finally {
    mutation.disconnect();
    resize.disconnect();
  }
}
