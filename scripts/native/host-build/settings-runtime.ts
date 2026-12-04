import type { ISettingService } from "@zcode/services";

export interface NativeRuntimePreferences {
  askUserQuestionAutoResolutionEnabled: boolean;
  modelIoFullRetentionEnabled: boolean;
}

export function runtimePreferences(
  settings: Awaited<ReturnType<ISettingService["get"]>>,
): NativeRuntimePreferences {
  return {
    askUserQuestionAutoResolutionEnabled: settings.askUserQuestionAutoResolutionEnabled !== false,
    modelIoFullRetentionEnabled: settings.modelIoFullRetentionEnabled === true,
  };
}

export async function initializeNativeRuntimePreferences(
  settings: ISettingService,
  sync: (preferences: NativeRuntimePreferences) => Promise<void>,
): Promise<void> {
  // 完整 IO 开关不在新会话默认配置里；冷启动必须同步持久快照，不能只监听后续设置补丁。
  await sync(runtimePreferences(await settings.get()));
}

export async function disposeNativeSettingsAndServices(
  settings: { beginShutdown(): void; dispose(): Promise<void> },
  disposeServices: () => Promise<void>,
): Promise<void> {
  settings.beginShutdown();
  // 已保存设置的 Agent 同步可能仍在等待；独立启动 Agent 清理，不能被设置 drain 挡住。
  const results = await Promise.allSettled([settings.dispose(), disposeServices()]);
  const errors = results.flatMap((result) => (result.status === "rejected" ? [result.reason] : []));
  if (errors.length) throw new AggregateError(errors, "native shutdown cleanup failed");
}
