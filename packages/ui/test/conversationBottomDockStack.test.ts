import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ConversationBottomDockStack } from "@/v4/ConversationBottomDockStack.js";

function render(props: Parameters<typeof ConversationBottomDockStack>[0]): string {
  return renderToStaticMarkup(createElement(ConversationBottomDockStack, props));
}

test("编排状态条始终排在队列面板之上", () => {
  const html = render({
    orchestrationStrip: createElement("div", { "data-testid": "strip" }),
    queuePanel: createElement("div", { "data-testid": "queue" }),
    interactionDialogs: createElement("div", { "data-testid": "dialogs" }),
  });

  const strip = html.indexOf('data-testid="strip"');
  const queue = html.indexOf('data-testid="queue"');
  const dialogs = html.indexOf('data-testid="dialogs"');

  assert.ok(strip >= 0 && queue >= 0 && dialogs >= 0);
  // 队列面板带贴合 composer 的负下边距，必须排在状态条之后，否则会向上覆盖状态条。
  assert.ok(strip < queue, "编排状态条应排在队列面板之前");
  assert.ok(queue < dialogs, "权限/问答等待态保持在队列面板之后");
});

test("任一槽位为空时不渲染对应内容", () => {
  assert.equal(render({}), "");
  const onlyStrip = render({
    orchestrationStrip: createElement("div", { "data-testid": "strip" }),
  });
  assert.match(onlyStrip, /data-testid="strip"/);
  assert.doesNotMatch(onlyStrip, /data-testid="queue"/);
});
