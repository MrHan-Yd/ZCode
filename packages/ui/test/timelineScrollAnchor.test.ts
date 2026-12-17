import assert from "node:assert/strict";
import test from "node:test";
import {
  resolvePrependStableAnchorShift,
  shouldAdjustVirtualizerForItemSizeChange,
} from "../src/v4/timelineScrollAnchor.js";

test("跨越视口上沿的未测高轮次应触发 scrollTop 补偿，避免向上滚动时内容向前跳跃", () => {
  // 向上滚动时上方未测量项（start=1000, size=72 -> end=1072）跨越 scrollOffset=1040；
  // 真实测高撑大到 1800px 时必须补偿，否则下方正在阅读的内容会被推飞、画面直接跳到前面。
  assert.equal(
    shouldAdjustVirtualizerForItemSizeChange({
      following: false,
      suppressAdjustment: false,
      contentWidthChanging: false,
      itemStart: 1000,
      scrollOffset: 1040,
    }),
    true,
  );
  // 位于视口起点之后的项（itemStart >= scrollOffset）不应补偿，避免向下抖动。
  assert.equal(
    shouldAdjustVirtualizerForItemSizeChange({
      following: false,
      suppressAdjustment: false,
      contentWidthChanging: false,
      itemStart: 1040,
      scrollOffset: 1040,
    }),
    false,
  );
  // 跟随底部、恢复保护窗或宽度 resize 期间暂停补偿。
  assert.equal(
    shouldAdjustVirtualizerForItemSizeChange({
      following: true,
      suppressAdjustment: false,
      contentWidthChanging: false,
      itemStart: 500,
      scrollOffset: 1040,
    }),
    false,
  );
  assert.equal(
    shouldAdjustVirtualizerForItemSizeChange({
      following: false,
      suppressAdjustment: true,
      contentWidthChanging: false,
      itemStart: 500,
      scrollOffset: 1040,
    }),
    false,
  );
  assert.equal(
    shouldAdjustVirtualizerForItemSizeChange({
      following: false,
      suppressAdjustment: false,
      contentWidthChanging: true,
      itemStart: 500,
      scrollOffset: 1040,
    }),
    false,
  );
});

test("前插历史行时优先以未合并的既有完整轮计算位移，兼容首轮补齐与尾部裁剪", () => {
  // 旧窗口：turn-5 是残缺首轮（rowCount=2, start=0），turn-6 是完整轮（rowCount=4, start=300），
  // turn-7（rowCount=4, start=900）在尾部。
  // 前插 turn-1..4（高度 1200）并补齐 turn-5 前半段（+500，rowCount 2->5），同时有界窗口裁掉了 turn-7：
  // 即使总高度因尾部裁剪变化，turn-6 的位移差（2000 - 300 = 1700）仍精确等于前插+首轮前半段增量。
  const shift = resolvePrependStableAnchorShift({
    prevUnits: [
      { key: "turn-5", rowCount: 2, start: 0 },
      { key: "turn-6", rowCount: 4, start: 300 },
      { key: "turn-7", rowCount: 4, start: 900 },
    ],
    nextUnits: [
      { key: "turn-1", rowCount: 3, start: 0 },
      { key: "turn-5", rowCount: 5, start: 1200 },
      { key: "turn-6", rowCount: 4, start: 2000 },
    ],
  });
  assert.equal(shift, 1700);
});

test("旧窗口仅有残缺首轮时退回该轮起点差值，无共同轮时返回 null", () => {
  assert.equal(
    resolvePrependStableAnchorShift({
      prevUnits: [{ key: "turn-5", rowCount: 2, start: 0 }],
      nextUnits: [
        { key: "turn-4", rowCount: 3, start: 0 },
        { key: "turn-5", rowCount: 5, start: 400 },
      ],
    }),
    400,
  );
  assert.equal(
    resolvePrependStableAnchorShift({
      prevUnits: [{ key: "turn-5", rowCount: 2, start: 0 }],
      nextUnits: [{ key: "turn-1", rowCount: 3, start: 0 }],
    }),
    null,
  );
});
