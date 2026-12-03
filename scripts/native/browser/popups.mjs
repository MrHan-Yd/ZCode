import { randomUUID } from "node:crypto";

import { ActionError } from "./actions.mjs";

// window.open/target=_blank 产生的页面先登记为 popup，由 Go 决定是否 adopt 成 tab。
// 用 page.opener() 区分 context.newPage 创建的普通页面。
export class PopupRegistry {
  #emit;
  #tabForPage;
  #entries = new Map();

  constructor({ emit, tabForPage }) {
    this.#emit = emit;
    this.#tabForPage = tabForPage;
  }

  onPage(page) {
    // 持久上下文中 context.newPage() 也可能让 opener() 指向初始 about:blank，
    // 因此只把“opener 属于受控 tab”的页面当作弹窗；否则会误关我们自己新建的页面。
    const opener = page.opener();
    if (!opener) return;
    const openerTab = this.#tabForPage(opener);
    if (!openerTab) return;
    const popupId = `popup-${randomUUID()}`;
    this.#entries.set(popupId, { page, openerTabId: openerTab.id });
    const report = () => {
      const url = page.url();
      if (url && url !== "about:blank") {
        this.#emit({ event: "popup", popupId, tabId: openerTab?.id, url });
      }
    };
    page.once("load", report);
    page.once("close", () => this.#entries.delete(popupId));
    report();
  }

  adopt(popupId) {
    const entry = this.#entries.get(popupId);
    if (!entry) throw new ActionError("ref_not_found", "弹窗已关闭或不存在", "none");
    this.#entries.delete(popupId);
    return entry;
  }

  async close(popupId) {
    const entry = this.#entries.get(popupId);
    if (!entry) return;
    this.#entries.delete(popupId);
    await entry.page.close().catch(() => {});
  }

  async closeAll() {
    const pages = [...this.#entries.values()].map((entry) => entry.page);
    this.#entries.clear();
    for (const page of pages) await page.close().catch(() => {});
  }
}
