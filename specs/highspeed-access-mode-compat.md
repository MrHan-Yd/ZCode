# 远端内置 Provider 新增 highspeed 访问类别兼容

## 背景

远端内置 Provider Release（`revision 52`）新增了两个隐藏 Provider：

- `account:zai-highspeed-card`
- `account:bigmodel-highspeed-card`

它们的 `config.access` 为 `{ type: "zhipu-account", mode: "highspeed", accountType, entitled }`，
`config.visibility` 为 `"hidden"`，`config.api.baseUrl` 指向 `https://zcode.z.ai/api/v1/highspeed/anthropic`。

当前 4.1.6 fork 的 `zhipuAccountModeDataSchema` 与 `zcodeProviderAccountAccessSchema` 只允许
`start-plan` / `individual-coding-plan` / `team-coding-plan` / `off-peak`，`decodeZCodeBuiltinRelease`
校验整份 Release 时在 `providerRules.8.config.access.mode` 失败。`provider-settings.refresh`
因此报错（Renderer 控制台出现 `[Root] 刷新 Provider Runtime 失败`），并持续落回本地 bundled
`revision 41`，无法拿到远端新模型与配置。

## 产品规则

1. Provider 配置 schema 与共享协议 schema 接受 `zhipu-account` 的 `mode: "highspeed"`，
   Release 整体校验不再因新增隐藏 Provider 而失败。
2. `highspeed` 与 `off-peak` 一样是 Coding Plan 派生模式，不是独立套餐：
   - 不进入 `Coding Plan availability` 的独立套餐查询，避免被当成未知 `planKind`；
   - 连接状态跟随当前 family 选中的个人/团队 Coding Plan 的权益结果；
   - Team 身份作用域包含完整 Team scope，避免切换团队后复用旧权益。
3. `highspeed` Provider 在远端配置中仍为 `visibility: "hidden"`，当前 fork 不新增加速卡选择入口、
   绘制逻辑或加速卡请求鉴权；隐藏 Provider 不进入设置页与模型选择列表。本改动只做配置与协议兼容，
   不改变当前模型执行路径。
4. 共享协议 `zcodeProviderAccountAccessSchema` 与 `provider-data-schema.ts` 的 mode 枚举保持同值，
   避免 Provider Runtime 在发布配置时再次拒绝该访问类别。
5. 本地 bundled `config/provider/zcode-builtin.json`（`revision 41`）保持不变；远端释放后由既有
   Active/LKG 机制刷新。

## 状态所有者与接口

- 唯一 schema 所有者：`packages/provider/src/config/provider-data-schema.ts` 的
  `zhipuAccountModeDataSchema`。
- 共享协议所有者：`packages/shared/src/zcode-protocol/index.ts` 的
  `zcodeProviderAccountAccessSchema`。
- 账号连接状态所有者：`packages/services/src/model-provider/accountProviderConnectionResolver.ts`。
  新增内部判定 `isCodingPlanDerivedMode(mode)` 统一识别 `off-peak` 与 `highspeed`；不新增状态副本。

## 验收场景

1. `decodeZCodeBuiltinRelease` 接受包含 `mode: "highspeed"` 的隐藏 `zhipu-account` Provider Rule，
   返回的 `providers` 中包含对应 Provider。
2. `zcodeProviderAccountAccessSchema` 接受 `highspeed` 访问类别。
3. 账号连接解析不会为 `highspeed` Provider 调用独立套餐可用性查询；当当前 family 选中并拥有
   个人/团队 Coding Plan 时，`highspeed` Provider 连接状态为 `available`，否则为 `unavailable`。
4. `resolveCurrentAccountAccess` 对 `highspeed` 与 `off-peak` 采用相同的派生规则：仅当
   当前选中该 family 的个人/团队 Coding Plan 且已登录时返回动态访问事实。
5. 现有 bundled `revision 41`、`off-peak` 行为与存储启动修复测试保持通过。

## 验证

- `node --experimental-test-module-mocks --import tsx --test packages/services/test/highspeedAccessModeCompat.test.ts`
- `pnpm typecheck`
- `pnpm lint`
- `pnpm architecture:check --changed`
