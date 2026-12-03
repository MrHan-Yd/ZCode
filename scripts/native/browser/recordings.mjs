// 录制：截图循环 → 隐藏 recorder 页面 canvas → MediaRecorder(VP8/WebM) → 临时文件。
import { mkdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";

const RECORDER_HTML = `<!doctype html><canvas id="c"></canvas><script>
let recorder, chunks = [], stream, width = 1280, height = 720, ctx;
window.__start = (w, h, fps) => {
  width = w; height = h;
  const canvas = document.getElementById("c");
  canvas.width = w; canvas.height = h; ctx = canvas.getContext("2d");
  stream = canvas.captureStream(fps);
  recorder = new MediaRecorder(stream, { mimeType: "video/webm;codecs=vp8" });
  chunks = [];
  recorder.ondataavailable = (event) => { if (event.data.size) chunks.push(event.data); };
  recorder.start(1000);
  return true;
};
window.__frame = async (base64) => {
  const image = new Image();
  image.src = "data:image/jpeg;base64," + base64;
  await image.decode();
  ctx.drawImage(image, 0, 0, width, height);
  return true;
};
window.__stop = () => new Promise((resolve) => {
  recorder.onstop = async () => {
    const blob = new Blob(chunks, { type: "video/webm" });
    const bytes = new Uint8Array(await blob.arrayBuffer());
    let binary = "";
    const chunk = 0x8000;
    for (let i = 0; i < bytes.length; i += chunk) {
      binary += String.fromCharCode.apply(null, bytes.subarray(i, i + chunk));
    }
    resolve(btoa(binary));
  };
  recorder.stop();
});
</script>`;

function clamp(value, min, max, fallback) {
  if (!Number.isFinite(value)) return fallback;
  return Math.min(max, Math.max(min, Math.round(value)));
}

function dto(entry, now = Date.now()) {
  const { job } = entry;
  job.updatedAt = now;
  const out = { ...job };
  return out;
}

export class RecordingRegistry {
  #jobs = new Map();
  #seq = 0;
  #dir;
  #emit;

  constructor({ dir, emit }) {
    this.#dir = dir;
    this.#emit = emit;
  }

  async start(engine, tab, options = {}) {
    const id = `recording-${++this.#seq}`;
    const fps = clamp(options.fps, 1, 60, 25);
    const quality = clamp(options.jpegQuality, 1, 100, 70);
    const maxDurationMs = clamp(options.maxDurationMs, 1000, 90_000, 60_000);
    const settleMs = clamp(options.settleMs, 0, 5000, 300);
    if (options.viewport) {
      await engine.setViewport(tab.id, {
        width: options.viewport.width,
        height: options.viewport.height,
        dpr: 1,
      });
    }
    const entry = {
      job: {
        id,
        status: "running",
        phase: "preparing",
        progress: 0,
        startedAt: Date.now(),
        updatedAt: Date.now(),
      },
      tabId: tab.id,
      stopped: false,
      cancelled: false,
      recorder: null,
    };
    this.#jobs.set(id, entry);
    void this.#run(engine, tab, entry, { fps, quality, maxDurationMs, settleMs, actions: options.actions || [] });
    return dto(entry);
  }

  async #run(engine, tab, entry, options) {
    const { fps, quality, maxDurationMs, settleMs, actions } = options;
    const job = entry.job;
    let recorder;
    try {
      const context = tab.page.context();
      recorder = await context.newPage();
      entry.recorder = recorder;
      await recorder.setContent(RECORDER_HTML);
      await mkdir(this.#dir, { recursive: true });
      await recorder.evaluate(
        ({ width, height, fps: frames }) => window.__start(width, height, frames),
        { width: tab.viewport.width, height: tab.viewport.height, fps },
      );
      job.phase = "capturing";
      const interval = Math.max(35, Math.round(1000 / fps));
      const deadline = Date.now() + maxDurationMs;
      let frameCount = 0;
      const capture = async () => {
        const png = await tab.page.screenshot({ type: "jpeg", quality, timeout: 10_000 });
        await recorder.evaluate((data) => window.__frame(data), png.toString("base64"));
        frameCount += 1;
        job.frameCount = frameCount;
        job.progress = Math.min(0.99, (Date.now() - job.startedAt) / maxDurationMs);
        job.updatedAt = Date.now();
      };
      const loop = (async () => {
        while (!entry.stopped && Date.now() < deadline) {
          const started = Date.now();
          await capture().catch(() => {});
          const wait = interval - (Date.now() - started);
          if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait));
        }
      })();
      for (const action of actions) {
        if (entry.stopped) break;
        if (action?.kind === "wait") {
          await new Promise((resolve) => setTimeout(resolve, Math.max(0, Number(action.timeoutMs) || 0)));
        }
      }
      await new Promise((resolve) => setTimeout(resolve, settleMs));
      entry.stopped = true;
      await loop;
      if (entry.cancelled) throw new Error("cancelled");
      job.phase = "finalizing";
      const base64 = await recorder.evaluate(() => window.__stop());
      const target = path.join(this.#dir, `${job.id}.webm`);
      await writeFile(target, Buffer.from(base64, "base64"));
      const durationMs = Date.now() - job.startedAt;
      job.status = "completed";
      job.phase = "completed";
      job.progress = 1;
      job.artifact = {
        path: target,
        mimeType: "video/webm",
        width: tab.viewport.width,
        height: tab.viewport.height,
        fps,
        durationMs,
        frameCount,
      };
      dto(entry);
      this.#emit?.({ event: "recording", tabId: tab.id, recording: { ...job } });
    } catch (error) {
      if (entry.cancelled) {
        job.status = "cancelled";
        job.phase = "cancelled";
      } else {
        job.status = "failed";
        job.phase = "failed";
        job.error = error instanceof Error ? error.message : String(error);
      }
      job.updatedAt = Date.now();
      const target = path.join(this.#dir, `${job.id}.webm`);
      await rm(target, { force: true }).catch(() => {});
    } finally {
      if (recorder) await recorder.close().catch(() => {});
      entry.recorder = null;
    }
  }

  status(recordingId) {
    const entry = this.#jobs.get(recordingId);
    if (!entry) return { id: recordingId, status: "failed", phase: "failed", progress: 0, startedAt: 0, updatedAt: 0, error: "录制任务不存在" };
    return dto(entry);
  }

  async cancel(recordingId) {
    const entry = this.#jobs.get(recordingId);
    if (!entry) return this.status(recordingId);
    entry.cancelled = true;
    entry.stopped = true;
    entry.job.status = "cancelled";
    entry.job.phase = "cancelled";
    dto(entry);
    return dto(entry);
  }
}
