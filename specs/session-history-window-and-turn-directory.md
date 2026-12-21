# 有界正文窗口与轻量问题目录

## 产品规则

- 会话正文窗口只保留有界连续片段，默认尾部窗口 + 向上翻页；跳转历史问题时以目标行替换为前后有界的连续窗口。
- 问题导航目录是服务端从当前有效分支完整投影派生的只读事实，不携带正文，不成为第二份会话状态；客户端目录在 snapshot 替换、real-user query 增删、row.removed/revert 与 logEpoch 变化时失效。
- 目录与正文窗口分离：打开长会话不再因宽屏问题导航一次性拉取完整历史；目录可分页加载全部条目，显示加载忙碌态但不阻塞尾部渲染和输入。
- 向上滚动连续性：虚拟列表动态测高补偿按 `item.start < getScrollOffset() + scrollAdjustments` 判定，避免跨越视口上沿的未测高轮次撑大时把阅读位置推飞；`loadOlder` 前插按上一 commit 与当前 commit 间首个未变完整轮的 `start` 差值平移 `scrollTop`，不覆盖异步期间的用户继续滚动，也不受尾部窗口裁剪抵消。
- 翻页窗口边界对齐完整轮：`loadOlder` 合并 `rowsRange` 页时，若页首落在某个 turn 中间，以本页最早的 `turnHeader` 作为新窗口首行，页首残缺轮不并入（下次翻页会重新取回，不丢历史）；页内暂无 `turnHeader`（超长单轮跨页）时保留原行并继续向前补拉，直到拿到完整轮边界。首帧尾窗补齐残缺首轮时按同一规则并入最早完整轮边界，不按页级联自动加载整个历史，也不触发有界窗口裁尾把最新行移出窗口。
- 残缺首轮补齐保留尾部：冷开自动补齐首轮与用户主动向上翻页是两条不同语义。补齐首轮期间窗口始终附着最新尾部，若并入更早页会导致行数或估算字节超过有界窗口预算，则不合并该页、保留当前尾窗且不置 `windowDetachedFromTail`，避免正在运行的尾部内容被裁掉；用户主动向上翻页导致超出预算时仍保持既有裁剪尾部并脱离尾窗的语义，回到底部时重新拉取权威 snapshot。
- 搜索、分享、编辑、重试、分叉、分支/rewind 仍读取权威历史；旧 CLI 不支持新目录协议时回退既有 `rowsRange` 全量补齐路径。

## 协议

- 只读 `v4/conversation/turnDirectory`：`{sessionId, afterRowId?, limit}` 返回 `{entries, totalCount, nextCursor?}`；条目包含 `key, turnId, rowId, userPreview, assistantPreview, assistantPreviewKind, isRunning`，不返回完整正文。
- 只读 `v4/conversation/rowsAround`：`{sessionId, anchorRowId, beforeLimit, afterLimit}` 返回有界连续行与 `totalCount/hasOlder/hasNewer`。
- 两个方法都在 Publisher 侧校验可读快照/分支，不写会话事实，不改变 `desktop-continuous` 与 `web-remote-replayable` 的现有快照/序列语义。

## 状态所有者与事件顺序

```text
会话事实唯一所有者：CLI SessionStore / SQLite（只读 worker 读取）
目录派生：ConversationTopicPublisher 从完整投影行生成 compact entries
正文窗口所有者：ConversationProjectionStore.snapshot.rows.window
目录缓存所有者：ConversationProjectionStore.turnDirectoryEntries（仅派生缓存）
```

1. UI 打开会话：获取尾窗 snapshot → 目录按需分页加载 → Navigator 显示全部问题条目。
2. 点击未加载条目：UI `rowsAround(anchorRowId)` → 校验 logEpoch/当前窗口未被替换 → 原子替换窗口 → 重解析目标 unitIndex → 滚动到目标行。
3. 目录加载期间收到 snapshot 或行增删：旧代际目录响应丢弃，窗口与目录重新对齐。
4. 旧 CLI 返回不支持：Timeline 回退 `loadAllOlder`，保持旧端行为。

## 验收

- 长会话（>1000 轮）打开时不拉取完整正文，窗口行数和字节受预算约束；目录可加载全部分页。
- 尾窗首轮被行数分页截断时，自动补拉在拿到完整轮边界后停止：不按页级联加载整段历史，不触发尾部裁剪移出最新行；打开会话与点击回到底部后内容不会自动向上滚动。
- 单个残缺首轮本身超过有界窗口预算（行数或估算字节）时，自动补齐在第一次超预算时停止合并：尾窗最新行与实时追加保持可见，不脱离尾窗、不裁尾；手动向上翻页仍按预算裁尾并脱离尾窗。
- 目录条目与客户端 `buildConversationTurnNavigatorItems` 对同一完整历史派生结果一致。
- 目录跳转、revert/branch、流式 upsert、搜索定位、分享选择、手机重连均不产生错位或目标锚点丢失。
- 旧 CLI 与旧协议严格校验继续可用。
