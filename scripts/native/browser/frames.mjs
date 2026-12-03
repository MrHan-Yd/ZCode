// 帧流：CDP screencast → Go。只传显示，不参与命中；最新帧优先，背压时丢弃。
import { clampFrameSize } from "./protocol.mjs";

export class FrameStream {
  #session;
  #emit;
  #seq = 0;
  #running = false;
  #quality;
  #maxWidth;
  #maxHeight;
  #dropped = 0;
  #onEnd;
  #listener;

  constructor(session, emit, options = {}) {
    this.#session = session;
    this.#emit = emit;
    this.#quality = options.quality ?? 70;
    this.#maxWidth = options.maxWidth ?? 1600;
    this.#maxHeight = options.maxHeight ?? 1000;
    this.#onEnd = options.onEnd;
  }

  async start() {
    if (this.#running) return;
    this.#running = true;
    const session = this.#session;
    const onFrame = (event) => void this.#handle(event);
    session.on("Page.screencastFrame", onFrame);
    this.#listener = onFrame;
    await session.send("Page.enable").catch(() => {});
    await session
      .send("Page.startScreencast", {
        format: "jpeg",
        quality: this.#quality,
        maxWidth: this.#maxWidth,
        maxHeight: this.#maxHeight,
        everyNthFrame: 1,
      })
      .catch(() => {});
  }

  async #handle(event) {
    if (!this.#running) return;
    const { data, metadata, sessionId } = event;
    const size = clampFrameSize(metadata?.deviceWidth || 0, metadata?.deviceHeight || 0);
    this.#seq += 1;
    const accepted = this.#emit({
      event: "frame",
      seq: this.#seq,
      width: size.width,
      height: size.height,
      dpr: metadata?.deviceScaleFactor || 1,
      format: "jpeg",
      data,
    });
    if (!accepted) this.#dropped += 1;
    await this.#session.send("Page.screencastFrameAck", { sessionId }).catch(() => {});
  }

  dropped() {
    return this.#dropped;
  }

  async stop() {
    if (!this.#running) return;
    this.#running = false;
    if (this.#listener) this.#session.off("Page.screencastFrame", this.#listener);
    this.#listener = undefined;
    await this.#session.send("Page.stopScreencast").catch(() => {});
    this.#onEnd?.();
  }
}
