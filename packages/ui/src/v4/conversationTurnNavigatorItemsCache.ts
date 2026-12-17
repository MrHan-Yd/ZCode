import type { ConversationTurnRenderUnit } from "@/v4/conversationTurnRenderUnits.js";
import {
  buildConversationTurnNavigatorUnitItems,
  resolveConversationTurnNavigatorItemsOptions,
  type BuildConversationTurnNavigatorItemsOptions,
  type ConversationTurnNavigatorItem,
} from "@/v4/conversationTurnNavigatorHelpers.js";

interface NavigatorItemsCache {
  units: readonly ConversationTurnRenderUnit[];
  optionsKey: string;
  entries: Map<
    ConversationTurnRenderUnit,
    { unitIndex: number; items: ConversationTurnNavigatorItem[] }
  >;
  result: ConversationTurnNavigatorItem[];
}

function isSameUnitSequence(
  left: readonly ConversationTurnRenderUnit[],
  right: readonly ConversationTurnRenderUnit[],
): boolean {
  return left.length === right.length && left.every((unit, index) => unit === right[index]);
}

/**
 * 问题导航条目按 turn/unit 引用逐项缓存：流式 delta 只重建变化 turn 的条目，
 * 其余 turn 复用原 item 对象并保持 items 数组引用稳定，避免每帧全窗口生成 preview。
 */
export function createConversationTurnNavigatorItemsBuilder(): (
  units: readonly ConversationTurnRenderUnit[],
  options: BuildConversationTurnNavigatorItemsOptions,
) => ConversationTurnNavigatorItem[] {
  let cache: NavigatorItemsCache | null = null;
  return (units, options) => {
    const resolvedOptions = resolveConversationTurnNavigatorItemsOptions(options);
    const optionsKey = JSON.stringify([
      resolvedOptions.assistantEmptyPreview,
      resolvedOptions.assistantRunningPreview,
      resolvedOptions.userFallbackPreview,
      resolvedOptions.maxPreviewChars,
      resolvedOptions.maxPreviewParagraphs,
    ]);
    if (cache && cache.optionsKey === optionsKey && isSameUnitSequence(cache.units, units)) {
      if (cache.units !== units) cache.units = units;
      return cache.result;
    }
    const previousEntries =
      cache?.optionsKey === optionsKey ? cache.entries : new Map();
    const entries = new Map<
      ConversationTurnRenderUnit,
      { unitIndex: number; items: ConversationTurnNavigatorItem[] }
    >();
    const result: ConversationTurnNavigatorItem[] = [];
    units.forEach((unit, unitIndex) => {
      const previous = previousEntries.get(unit);
      const items =
        previous?.unitIndex === unitIndex
          ? previous.items
          : buildConversationTurnNavigatorUnitItems(unit, unitIndex, resolvedOptions);
      entries.set(unit, { unitIndex, items });
      result.push(...items);
    });
    cache = { units: [...units], optionsKey, entries, result };
    return result;
  };
}

/** 导航可跳转 query rowId 集合的增量缓存：行引用未变时复用同一 Set。 */
export function createConversationTurnQueryRowIdsBuilder(): (
  units: readonly ConversationTurnRenderUnit[],
) => Set<number> {
  let cache: { units: readonly ConversationTurnRenderUnit[]; ids: Set<number> } | null = null;
  return (units) => {
    if (cache && isSameUnitSequence(cache.units, units)) {
      if (cache.units !== units) cache.units = units;
      return cache.ids;
    }
    const ids = new Set<number>();
    for (const unit of units) {
      for (const row of unit.visibleUserInputs) {
        if (row.origin === "realUser") ids.add(row.rowId);
      }
    }
    cache = { units: [...units], ids };
    return ids;
  };
}
