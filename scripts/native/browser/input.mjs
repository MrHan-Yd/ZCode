// 人类输入 → CDP。坐标已是 CSS 视口像素；按键/文本保持到达顺序。
const MODIFIERS = { Alt: 1, Control: 2, Meta: 4, Shift: 8 };
const BUTTONS = { left: 1, right: 2, middle: 4 };

function mask(mods) {
  let value = 0;
  for (const mod of mods || []) value |= MODIFIERS[mod] || 0;
  return value;
}

function buttonName(button) {
  if (button === 1) return "right";
  if (button === 2) return "middle";
  return "left";
}

export class BrowserInput {
  #session;
  #buttons = 0;

  constructor(session) {
    this.#session = session;
  }

  async apply(events) {
    for (const event of events || []) {
      switch (event.type) {
        case "pointerDown":
          await this.#pointer("mousePressed", event);
          break;
        case "pointerUp":
          await this.#pointer("mouseReleased", event);
          break;
        case "pointerMove":
          await this.#pointer("mouseMoved", event);
          break;
        case "scroll":
          await this.#scroll(event);
          break;
        case "keyDown":
          await this.#key("keyDown", event);
          break;
        case "keyUp":
          await this.#key("keyUp", event);
          break;
        case "text":
          if (event.text) await this.#session.send("Input.insertText", { text: event.text }).catch(() => {});
          break;
        case "compose":
          await this.#compose(event);
          break;
        case "zoom":
          await this.#zoom(event);
          break;
        default:
          break;
      }
    }
  }

  async #pointer(type, event) {
    const name = buttonName(event.button);
    const bit = BUTTONS[name];
    if (type === "mousePressed") this.#buttons |= bit;
    else if (type === "mouseReleased") this.#buttons &= ~bit;
    await this.#session
      .send("Input.dispatchMouseEvent", {
        type,
        x: event.x,
        y: event.y,
        button: type === "mouseMoved" && !this.#buttons ? "none" : name,
        buttons: this.#buttons,
        clickCount: type === "mouseMoved" ? 0 : Math.max(1, event.clicks || 1),
        modifiers: mask(event.mods),
        pointerType: event.pointer || "mouse",
      })
      .catch(() => {});
  }

  async #scroll(event) {
    await this.#session
      .send("Input.dispatchMouseEvent", {
        type: "mouseWheel",
        x: event.x,
        y: event.y,
        button: "none",
        buttons: this.#buttons,
        deltaX: event.dx || 0,
        deltaY: event.dy || 0,
        modifiers: mask(event.mods),
        pointerType: "mouse",
      })
      .catch(() => {});
  }

  async #key(type, event) {
    const params = {
      type,
      key: event.key || "",
      code: event.code || "",
      modifiers: mask(event.mods),
      windowsVirtualKeyCode: event.virtualKeyCode || 0,
      nativeVirtualKeyCode: event.virtualKeyCode || 0,
      isKeypad: (event.code || "").startsWith("Numpad"),
    };
    if (type === "keyDown" && event.text) params.text = event.text;
    if (type === "keyDown" && event.key === "Enter") params.text = "\r";
    await this.#session.send("Input.dispatchKeyEvent", params).catch(() => {});
  }

  async #compose(event) {
    if (!event.text) {
      await this.#session.send("Input.insertText", { text: "" }).catch(() => {});
      return;
    }
    await this.#session
      .send("Input.imeSetComposition", {
        text: event.text,
        selectionStart: event.caret ?? event.text.length,
        selectionEnd: event.caret ?? event.text.length,
      })
      .catch(() => {});
  }

  async #zoom(event) {
    // Ctrl+滚轮是 Chromium 的页面缩放语义；scale > 1 向上滚。
    const delta = Math.round((1 - (event.scale || 1)) * -400);
    await this.#session
      .send("Input.dispatchMouseEvent", {
        type: "mouseWheel",
        x: event.x,
        y: event.y,
        button: "none",
        buttons: this.#buttons,
        deltaX: 0,
        deltaY: delta,
        modifiers: MODIFIERS.Control,
        pointerType: "mouse",
      })
      .catch(() => {});
  }
}
