// Agent 页面动作：ref/坐标 → Playwright locator 或 CDP 输入。
// 这里只执行语义动作；ref 由最近一次 snapshot 注册，导航后失效。

export class ActionError extends Error {
  constructor(code, message, sideEffect) {
    super(message);
    this.code = code;
    this.sideEffect = sideEffect;
  }
}

const MODIFIER_NAMES = {
  ControlOrMeta: process.platform === "darwin" ? "Meta" : "Control",
  Control: "Control",
  Alt: "Alt",
  Meta: "Meta",
  Shift: "Shift",
};

function combo(key, modifiers) {
  const prefix = (modifiers || []).map((mod) => MODIFIER_NAMES[mod] || mod);
  return prefix.length > 0 ? `${prefix.join("+")}+${key}` : key;
}

function locatorFor(page, refs, ref) {
  const selector = refs.get(ref);
  if (!selector) throw new ActionError("ref_not_found", `元素引用 ${ref} 不存在或已失效`, "none");
  const locator = page.locator(selector).first();
  return locator;
}

async function withModifiers(page, modifiers, run) {
  const held = (modifiers || []).map((mod) => MODIFIER_NAMES[mod] || mod);
  for (const key of held) await page.keyboard.down(key);
  try {
    return await run();
  } finally {
    for (const key of [...held].reverse()) await page.keyboard.up(key).catch(() => {});
  }
}

export async function performAction(page, action, refs, timeout = 15_000) {
  const budget = Math.max(1_000, Math.min(timeout, 30_000));
  switch (action.type) {
    case "click": {
      const button = action.button === "right" ? "right" : action.button === "middle" ? "middle" : "left";
      if (action.ref) {
        await locatorFor(page, refs, action.ref).click({
          button,
          clickCount: action.doubleClick ? 2 : 1,
          modifiers: action.modifiers || [],
          timeout: budget,
        });
        return;
      }
      await withModifiers(page, action.modifiers, () =>
        page.mouse.click(action.x || 0, action.y || 0, { button, clickCount: action.doubleClick ? 2 : 1 }),
      );
      return;
    }
    case "fill": {
      await locatorFor(page, refs, action.ref).fill(action.value ?? "", { timeout: budget });
      return;
    }
    case "type": {
      if (action.ref) await locatorFor(page, refs, action.ref).pressSequentially(action.text ?? "", { timeout: budget });
      else await page.keyboard.type(action.text ?? "");
      return;
    }
    case "press": {
      if (action.ref) await locatorFor(page, refs, action.ref).press(combo(action.key, action.modifiers), { timeout: budget });
      else await page.keyboard.press(combo(action.key, action.modifiers));
      return;
    }
    case "keypresses": {
      for (const key of action.keys || []) await page.keyboard.press(key);
      return;
    }
    case "hover": {
      if (action.ref) {
        await locatorFor(page, refs, action.ref).hover({ timeout: budget });
        return;
      }
      await page.mouse.move(action.x || 0, action.y || 0);
      return;
    }
    case "select": {
      await locatorFor(page, refs, action.ref).selectOption(action.values || [], { timeout: budget });
      return;
    }
    case "check": {
      await locatorFor(page, refs, action.ref).setChecked(action.checked !== false, { timeout: budget });
      return;
    }
    case "scroll": {
      let x = action.x || 0;
      let y = action.y || 0;
      if (action.ref) {
        const locator = locatorFor(page, refs, action.ref);
        await locator.scrollIntoViewIfNeeded({ timeout: budget });
        const box = await locator.boundingBox();
        if (box) {
          x = box.x + box.width / 2;
          y = box.y + box.height / 2;
        }
      }
      await page.mouse.move(x, y);
      await page.mouse.wheel(action.deltaX || 0, action.deltaY || 0);
      return;
    }
    case "drag": {
      const from = action.fromRef
        ? locatorFor(page, refs, action.fromRef)
        : { x: action.from?.x || 0, y: action.from?.y || 0 };
      if (action.toRef) {
        const target = locatorFor(page, refs, action.toRef);
        if (typeof from.dragTo === "function") {
          await from.dragTo(target, { timeout: budget });
          return;
        }
        const box = await target.boundingBox();
        if (!box) throw new ActionError("execution_error", "拖拽目标没有可命中区域", "uncertain");
        await dragPath(page, [{ x: from.x, y: from.y }, { x: box.x + box.width / 2, y: box.y + box.height / 2 }]);
        return;
      }
      const target = action.to || { x: 0, y: 0 };
      if (typeof from.dragTo === "function") {
        await page.mouse.move(from.x || 0, from.y || 0);
        await page.mouse.down();
        try {
          await page.mouse.move(target.x, target.y, { steps: 10 });
        } finally {
          await page.mouse.up();
        }
        return;
      }
      await dragPath(page, [{ x: from.x, y: from.y }, target]);
      return;
    }
    case "pointerPath": {
      await dragPath(page, action.path || [], action.modifiers);
      return;
    }
    default:
      throw new ActionError("capability_unsupported", `不支持的动作 ${action.type}`, "none");
  }
}

async function dragPath(page, path, modifiers) {
  if (path.length === 0) return;
  await withModifiers(page, modifiers, async () => {
    await page.mouse.move(path[0].x, path[0].y);
    await page.mouse.down();
    try {
      for (const point of path.slice(1)) await page.mouse.move(point.x, point.y, { steps: 4 });
    } finally {
      await page.mouse.up();
    }
  });
}

export async function evaluateExpression(page, expression) {
  const value = await page.evaluate(expression);
  if (value === undefined) return null;
  try {
    return JSON.parse(JSON.stringify(value));
  } catch {
    return String(value);
  }
}

export async function waitFor(page, options, timeout) {
  const budget = Math.max(100, Math.min(options.timeoutMs ?? timeout, 30_000));
  if (options.selector) {
    await page.locator(options.selector).first().waitFor({ state: "visible", timeout: budget });
    return;
  }
  if (options.text) {
    await page.waitForFunction((text) => (document.body?.innerText || "").includes(text), options.text, { timeout: budget });
    return;
  }
  if (options.textGone) {
    await page.waitForFunction((text) => !(document.body?.innerText || "").includes(text), options.textGone, { timeout: budget });
    return;
  }
  throw new ActionError("execution_error", "waitFor 需要 selector、text 或 textGone 之一", "none");
}
