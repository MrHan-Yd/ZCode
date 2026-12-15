import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { ModelConfigRules } from "@zcode/provider";
import { decodeZCodeBuiltinRelease } from "@zcode/provider-node";
import { createProviderConfigRuntime } from "../src/model-provider/providerConfigRuntime.js";
import { setDataBaseDir } from "../src/paths.js";

const BUILTIN_PATH = fileURLToPath(
  new URL("../../../config/provider/zcode-builtin.json", import.meta.url),
);

/** 与构建期同一个校验入口：内容与 revision 不一致会在这里直接失败。 */
async function readBuiltinRules(): Promise<ModelConfigRules> {
  const release = decodeZCodeBuiltinRelease(JSON.parse(await readFile(BUILTIN_PATH, "utf8")));
  return release.config.modelConfigRules;
}

// 上游（models.dev 的 meta / opencode / opencode-go）公布的 Muse Spark 1.x 参数。
const MUSE_SPARK_CONTEXT = 1048576;
const MUSE_SPARK_MAX_OUTPUT = 131072;

test("内置规则给 muse-spark 1.x 全系变体提供 1M 上下文与 131k 输出", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of [
    "muse-spark-1.3",
    "muse-spark-1.3-contributor",
    "muse-spark-1.3-contributor-free",
    "muse-spark-1.2-contributor-free",
    "muse-spark-1.1",
    // 网关前缀与供应商连字符写法。
    "meta/muse-spark-1.3",
    "muse-spark-1-2",
    // modelMatch 忽略大小写。
    "Muse-Spark-1.3",
  ]) {
    const resolved = rules.resolve({ providerId: "anything", modelId });
    assert.equal(resolved.properties?.contextWindow, MUSE_SPARK_CONTEXT, modelId);
    assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, MUSE_SPARK_MAX_OUTPUT, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsImage, true, modelId);
    // 没写的字段继续继承兜底。
    assert.equal(resolved.properties?.supportsToolCall, true, modelId);
  }
});

test("家族规则不误伤同名前缀的其它模型", async () => {
  const rules = await readBuiltinRules();
  // gpt-5.3-codex-spark 有自己的规则，不该被家族规则改掉。
  assert.equal(
    rules.resolve({ providerId: "p", modelId: "gpt-5.3-codex-spark" }).properties?.contextWindow,
    400000,
  );
  // muse-glimmer 是另一家族，仍吃兜底。
  const glimmer = rules.resolve({ providerId: "p", modelId: "muse-glimmer-30b" });
  assert.equal(glimmer.properties?.contextWindow, 200000);
  assert.equal(glimmer.optionSpecs?.maxOutputTokens?.max, 32000);
});

test("个人精确规则仍然覆盖内置家族规则", async () => {
  const dir = await mkdtemp(join(tmpdir(), "zcode-builtin-muse-spark-"));
  setDataBaseDir(dir);
  try {
    const personalPath = join(dir, "provider_config.json");
    await writeFile(
      personalPath,
      JSON.stringify({
        schemaVersion: 1,
        config: {
          providerConfigRules: { providerRules: [] },
          modelConfigRules: {
            providerModelRules: [
              {
                providerId: "custom",
                modelId: "muse-spark-1.3-contributor",
                config: {
                  properties: { contextWindow: 1000000 },
                  optionSpecs: { maxOutputTokens: { max: 128000 } },
                },
              },
            ],
            manualProviderModelRules: [],
          },
        },
      }),
    );
    const runtime = createProviderConfigRuntime({
      zcodeBuiltinFilePath: BUILTIN_PATH,
      personalFilePath: personalPath,
      personalPollingIntervalMs: false,
      watch: false,
    });
    try {
      const snapshot = await runtime.configService.read();
      // 内置层自己就给出 1M。
      assert.equal(
        snapshot.zcodeBuiltinModelRules.resolve({
          providerId: "custom",
          modelId: "muse-spark-1.3-contributor",
        }).properties?.contextWindow,
        MUSE_SPARK_CONTEXT,
      );
      // 叠加个人层后由个人规则决定，内置家族规则不夺权。
      const effective = ModelConfigRules.composeEffective(
        snapshot.zcodeBuiltinModelRules,
        snapshot.personalModels,
      );
      const resolved = effective.resolve({
        providerId: "custom",
        modelId: "muse-spark-1.3-contributor",
      });
      assert.equal(resolved.properties?.contextWindow, 1000000);
      assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, 128000);
    } finally {
      runtime.dispose();
    }
  } finally {
    setDataBaseDir(null);
    await rm(dir, { recursive: true, force: true });
  }
});

// 上游（models.dev，2026-10-20）公布的 Grok 4.7 / Claude 5.5 / GPT-6 参数。
test("内置规则覆盖 Grok 4.7，并在 OpenCode Go 放开 500k 输出上限", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of ["grok-4.7", "x-ai/grok-4.7", "spacexai/grok-4.7"]) {
    const resolved = rules.resolve({ providerId: "p", modelId });
    assert.equal(resolved.properties?.contextWindow, 500000, modelId);
    assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, 128000, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsImage, true, modelId);
    assert.deepEqual(
      resolved.optionSpecs?.reasoningLevel?.values,
      ["low", "medium", "high", "xhigh"],
      modelId,
    );
  }

  const openCodeGo = rules.resolve({
    providerId: "opencode-go",
    modelId: "grok-4.7",
    apiType: "openai-responses",
    baseUrl: "https://opencode.ai/zen/go/v1",
  });
  assert.equal(openCodeGo.optionSpecs?.maxOutputTokens?.max, 500000);
});

test("内置规则覆盖 GPT-6 变体，且不改写 Astra 的档位", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of [
    "gpt-6-sol",
    "gpt-6-luna",
    "gpt-6.1-sol",
    "openai/gpt-6-sol",
    "openai/gpt-6-luna",
    "openai/gpt-6.1-sol",
  ]) {
    const resolved = rules.resolve({ providerId: "p", modelId });
    assert.equal(resolved.properties?.contextWindow, 1050000, modelId);
    assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, 128000, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsPdf, true, modelId);
    assert.ok(
      resolved.optionSpecs?.reasoningLevel?.values?.includes("none"),
      `${modelId} 应支持 none 档`,
    );
  }

  const astra = rules.resolve({ providerId: "p", modelId: "gpt-6-astra" });
  assert.deepEqual(astra.optionSpecs?.reasoningLevel?.values, [
    "low",
    "medium",
    "high",
    "xhigh",
    "max",
  ]);
});

test("内置规则覆盖 Claude 5.5 家族", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of [
    "claude-opus-5-5",
    "claude-sonnet-5-5",
    "anthropic/claude-opus-5.5",
    "anthropic/claude-sonnet-5.5",
  ]) {
    const resolved = rules.resolve({ providerId: "p", modelId });
    assert.equal(resolved.properties?.contextWindow, 1000000, modelId);
    assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, 128000, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsPdf, true, modelId);
  }

  const haiku = rules.resolve({ providerId: "p", modelId: "claude-haiku-5-5" });
  assert.equal(haiku.properties?.contextWindow, 1000000);
  assert.equal(haiku.optionSpecs?.maxOutputTokens?.max, 128000);
  assert.ok(haiku.optionSpecs?.reasoningLevel?.values?.includes("disabled"));
  assert.ok(haiku.optionSpecs?.reasoningLevel?.values?.includes("enabled"));
});

test("新增模型在对应模板中默认启用", async () => {
  const rules = await readBuiltinRules();
  const cases = [
    ["xai", "grok-4.7"],
    ["anthropic", "claude-opus-5-5"],
    ["openai", "gpt-6-sol"],
    ["openrouter", "x-ai/grok-4.7"],
    ["openrouter", "anthropic/claude-opus-5.5"],
    ["opencode-zen-messages", "claude-haiku-5-5"],
    ["opencode-go-responses", "gpt-6-luna"],
  ] as const;
  for (const [templateId, modelId] of cases) {
    const resolved = rules.resolve({ providerId: "p", templateId, modelId });
    assert.equal(resolved.enabled, true, `${templateId}:${modelId}`);
  }
});

test("内置 GLM-5.4 预置模型规则与智谱模板默认启用", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of ["GLM-5.4", "glm-5.4"]) {
    const resolved = rules.resolve({ providerId: "p", modelId });
    assert.equal(resolved.properties?.contextWindow, 500000, modelId);
    assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, 128000, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsImage, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsVideo, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsPdf, true, modelId);
    assert.deepEqual(resolved.optionSpecs?.reasoningLevel?.values, ["low", "high", "max"], modelId);
  }
  for (const templateId of [
    "zai-api",
    "bigmodel-api",
    "zai-standard-api",
    "bigmodel-standard-api",
  ]) {
    const resolved = rules.resolve({
      providerId: "p",
      templateId,
      modelId: "GLM-5.4",
    });
    assert.equal(resolved.enabled, true, `${templateId}:GLM-5.4`);
  }
});

test("内置 release revision 随内容递增", async () => {
  const release = decodeZCodeBuiltinRelease(JSON.parse(await readFile(BUILTIN_PATH, "utf8")));
  assert.equal(release.revision, 41);
});

test("gemini 已验证家族规则声明原生输入输出与 JSON Schema 能力", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of [
    "models/gemini-1.5-pro",
    "models/gemini-2.5-flash",
    "gemini-2.5-pro",
    "gemini-3.5-flash",
    "gemini-4-argon",
  ]) {
    const resolved = rules.resolve({
      apiType: "gemini-generate-content",
      modelId,
      providerId: "p",
    });
    assert.equal(resolved.properties?.inputFormat?.supportsText, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsImage, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsPdf, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsAudio, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsVideo, true, modelId);
    assert.equal(resolved.properties?.outputFormat?.supportsText, true, modelId);
    assert.equal(resolved.properties?.supportsToolCall, true, modelId);
    assert.equal(resolved.properties?.supportsJsonSchemaOutput, true, modelId);
    // MCP 本地 #/properties 引用需要在 adapter 提升为 #/$defs，Google 转换器只接受后者。
    assert.equal(resolved.properties?.requiresMfjsToolSchema, true, modelId);
    assert.equal(resolved.properties?.supportsNativeWebSearch, false, modelId);
    assert.equal(resolved.properties?.supportsMidConversationSystem, false, modelId);
  }
});

test("gemini 兜底规则不向未验证型号（gemma/未知 id）授予工具与 JSON 能力", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of ["gemma-3-27b-it", "gemini-unknown", "gemini-2-preview"]) {
    const resolved = rules.resolve({
      apiType: "gemini-generate-content",
      modelId,
      providerId: "p",
    });
    // 兜底必须显式覆盖通用 `.*` 规则的工具能力，只保留 maxOutputTokens 映射；
    // 未验证型号不能因为继承了通用默认而获得工具调用或 JSON Schema 能力。
    assert.equal(resolved.properties?.supportsToolCall, false, modelId);
    assert.equal(resolved.properties?.supportsJsonSchemaOutput, false, modelId);
    assert.equal(resolved.properties?.requiresMfjsToolSchema, false, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsText, true, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsImage, false, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsPdf, false, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsAudio, false, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsVideo, false, modelId);
    assert.equal(resolved.properties?.outputFormat?.supportsText, true, modelId);
    assert.equal(resolved.properties?.supportsNativeWebSearch, false, modelId);
    assert.equal(resolved.properties?.supportsMidConversationSystem, false, modelId);
    assert.ok(resolved.optionSpecs?.maxOutputTokens?.map, modelId);
  }
});

test("CommandCode / ClinePass / Ollama Cloud 模板声明内置 Logo key", async () => {
  const release = decodeZCodeBuiltinRelease(JSON.parse(await readFile(BUILTIN_PATH, "utf8")));
  const cases = [
    ["commandcode", "commandcode"],
    ["commandcode-messages", "commandcode"],
    ["commandcode-responses", "commandcode"],
    ["cline-pass", "cline"],
    ["cline-pass-messages", "cline"],
    ["cline-pass-responses", "cline"],
    ["ollama-cloud", "ollama"],
    ["ollama-cloud-messages", "ollama"],
    ["ollama-cloud-responses", "ollama"],
  ] as const;
  for (const [templateId, logoKey] of cases) {
    assert.deepEqual(release.config.providerTemplates.get(templateId)?.config.logo, {
      type: "builtin",
      key: logoKey,
    });
  }
});

test("三个网关模板按接口格式拆成九张卡片且共用 baseUrl", async () => {
  const release = decodeZCodeBuiltinRelease(JSON.parse(await readFile(BUILTIN_PATH, "utf8")));
  const cards = [
    ["commandcode", "CommandCode (Chat)", "openai-chat-completions"],
    ["commandcode-messages", "CommandCode (Anthropic)", "anthropic-messages"],
    ["commandcode-responses", "CommandCode (Responses)", "openai-responses"],
    ["cline-pass", "ClinePass (Chat)", "openai-chat-completions"],
    ["cline-pass-messages", "ClinePass (Anthropic)", "anthropic-messages"],
    ["cline-pass-responses", "ClinePass (Responses)", "openai-responses"],
    ["ollama-cloud", "Ollama Cloud (Chat)", "openai-chat-completions"],
    ["ollama-cloud-messages", "Ollama Cloud (Anthropic)", "anthropic-messages"],
    ["ollama-cloud-responses", "Ollama Cloud (Responses)", "openai-responses"],
  ] as const;
  const baseUrlByTemplate = new Map<string, string | undefined>();
  for (const [templateId, name, apiType] of cards) {
    const template = release.config.providerTemplates.get(templateId);
    assert.ok(template, templateId);
    assert.equal(template.templateNameMap["zh-CN"], name, templateId);
    assert.equal(template.templateNameMap["en-US"], name, templateId);
    assert.equal(template.config.api?.type, apiType, templateId);
    baseUrlByTemplate.set(templateId, template.config.api?.baseUrl ?? undefined);
  }

  // 同一供应商的三张卡片只是协议不同；baseUrl 里已带 /v1，
  // CLI 的 normalizeAnthropicBaseURL 会保留它并补 /messages。
  for (const prefix of ["commandcode", "cline-pass", "ollama-cloud"]) {
    const urls = new Set([
      baseUrlByTemplate.get(prefix),
      baseUrlByTemplate.get(`${prefix}-messages`),
      baseUrlByTemplate.get(`${prefix}-responses`),
    ]);
    assert.equal(urls.size, 1, prefix);
  }
});

test("CommandCode 按上游 supported_endpoints 拆分模型清单", async () => {
  const release = decodeZCodeBuiltinRelease(JSON.parse(await readFile(BUILTIN_PATH, "utf8")));
  const modelIds = (templateId: string) => [
    ...(release.config.providerTemplates.get(templateId)?.config.builtinModelIds ?? []),
  ];

  const chat = modelIds("commandcode");
  const messages = modelIds("commandcode-messages");
  const responses = modelIds("commandcode-responses");

  // 上游文档：Claude 模型只走 /messages，在 Chat 卡片里选中必然报 wrong endpoint。
  assert.equal(chat.filter((modelId) => modelId.startsWith("claude-")).length, 0);
  assert.equal(messages.length, 11);
  assert.ok(messages.every((modelId) => modelId.startsWith("claude-")));
  assert.equal(responses.length, 53);
  assert.equal(chat.length, 60);

  // 只在 /chat/completions 上提供的模型不能出现在 Responses 卡片。
  for (const modelId of [
    "deepseek/deepseek-v4-flash-fast",
    "z-ai/glm-5.3-flash",
    "Qwen/Qwen3.8-Max-0902",
    "Qwen/Qwen3.8-Flash",
    "tencent/hy4-preview",
    "google/gemini-3.7-flash",
  ]) {
    assert.ok(chat.includes(modelId), `Chat 缺少 ${modelId}`);
    assert.ok(!responses.includes(modelId), `Responses 不应包含 ${modelId}`);
  }

  // 已下线模型无法确认 /responses，只保留在 Chat 里避免打断现有选择。
  assert.ok(chat.includes("inclusionai/ling-3.1-flash:free"));
  assert.ok(!responses.includes("inclusionai/ling-3.1-flash:free"));
});

test("Ollama Cloud 与 ClinePass 的三张卡片共用同一份模型清单", async () => {
  const release = decodeZCodeBuiltinRelease(JSON.parse(await readFile(BUILTIN_PATH, "utf8")));
  const modelIds = (templateId: string) => [
    ...(release.config.providerTemplates.get(templateId)?.config.builtinModelIds ?? []),
  ];
  const cases = [
    ["cline-pass", 18],
    ["ollama-cloud", 23],
  ] as const;
  for (const [prefix, expected] of cases) {
    const chat = modelIds(prefix);
    assert.equal(chat.length, expected, prefix);
    assert.deepEqual(modelIds(`${prefix}-messages`), chat, `${prefix}-messages`);
    assert.deepEqual(modelIds(`${prefix}-responses`), chat, `${prefix}-responses`);
  }
});

test("CommandCode / ClinePass / Ollama Cloud 九张卡片的模型全部默认启用", async () => {
  const rules = await readBuiltinRules();
  const cases = [
    ["commandcode", "gpt-6-sol", "openai-chat-completions"],
    ["commandcode-messages", "claude-opus-5-5", "anthropic-messages"],
    ["commandcode-messages", "claude-haiku-5-5", "anthropic-messages"],
    ["commandcode-responses", "xai/grok-4.7", "openai-responses"],
    ["commandcode-responses", "google/gemini-4-argon", "openai-responses"],
    ["cline-pass", "cline-pass/kimi-k3", "openai-chat-completions"],
    ["cline-pass-messages", "cline-pass/glm-5.3-flash", "anthropic-messages"],
    ["cline-pass-responses", "cline-pass/mimo-v2.6-pro", "openai-responses"],
    ["ollama-cloud", "gpt-oss:120b", "openai-chat-completions"],
    ["ollama-cloud-messages", "glm-5.3", "anthropic-messages"],
    ["ollama-cloud-responses", "mistral-large-4", "openai-responses"],
  ] as const;
  for (const [templateId, modelId, apiType] of cases) {
    const resolved = rules.resolve({
      providerId: `template:${templateId}`,
      templateId,
      modelId,
      apiType,
    });
    assert.equal(resolved.enabled, true, `${templateId}:${modelId}`);
  }
});

test("CommandCode / ClinePass 模板内置完整模型清单并默认启用", async () => {
  const rules = await readBuiltinRules();
  const cases = [
    ["commandcode", "gpt-6-sol"],
    ["commandcode", "xai/grok-4.7"],
    ["commandcode", "google/gemini-4-argon"],
    ["cline-pass", "cline-pass/glm-5.3-flash"],
    ["cline-pass", "cline-pass/mimo-v2.6-pro"],
    ["cline-pass", "cline-pass/kimi-k3"],
    ["ollama-cloud", "gpt-oss:120b"],
    ["ollama-cloud", "glm-5.3"],
    ["ollama-cloud", "mistral-large-4"],
  ] as const;
  for (const [templateId, modelId] of cases) {
    const resolved = rules.resolve({
      providerId: `template:${templateId}`,
      templateId,
      modelId,
      apiType: "openai-chat-completions",
    });
    assert.equal(resolved.enabled, true, `${templateId}:${modelId}`);
  }
});

test("内置规则补齐 MiMo 2.6 与 Muse Wonder", async () => {
  const rules = await readBuiltinRules();
  for (const modelId of ["mimo-v2.6-pro", "mimo-v2.6-flash", "cline-pass/mimo-v2.6-pro"]) {
    const resolved = rules.resolve({ providerId: "p", modelId });
    assert.equal(resolved.properties?.contextWindow, 1048576, modelId);
    assert.equal(resolved.optionSpecs?.maxOutputTokens?.max, 131072, modelId);
    assert.equal(resolved.properties?.inputFormat?.supportsImage, true, modelId);
  }
  const wonder = rules.resolve({ providerId: "p", modelId: "meta/muse-wonder-1.0" });
  assert.equal(wonder.properties?.contextWindow, 1048576);
  assert.equal(wonder.optionSpecs?.maxOutputTokens?.max, 131072);
  assert.equal(wonder.properties?.inputFormat?.supportsPdf, true);
});
