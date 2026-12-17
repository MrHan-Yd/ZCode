import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { fileURLToPath } from "node:url";
import {
  ProviderApiConfig,
  ProviderConfig,
  ProviderConfigMap,
  ZhipuAccountAccessConfig,
} from "@zcode/provider";
import { decodeZCodeBuiltinRelease } from "@zcode/provider-node";
import { zcodeProviderAccountAccessSchema } from "@zcode/shared";
import {
  createAccountProviderConnectionResolver,
  resolveCurrentAccountAccess,
} from "../src/model-provider/accountProviderConnectionResolver.js";

const BUILTIN_PATH = fileURLToPath(
  new URL("../../../config/provider/zcode-builtin.json", import.meta.url),
);

const HIGHSPEED_RULE = {
  providerId: "account:zai-highspeed-card",
  providerName: "Z.AI Highspeed card",
  config: {
    group: "zai-family",
    builtinModelIds: ["GLM-5.3", "GLM-5.3-Flash"],
    visibility: "hidden",
    access: {
      type: "zhipu-account",
      mode: "highspeed",
      accountType: "zai",
    },
    api: {
      type: "anthropic-messages",
      baseUrl: "https://zcode.z.ai/api/v1/highspeed/anthropic",
    },
    logo: { type: "builtin", key: "zai" },
  },
};

function zhipuConfig(
  mode: "individual-coding-plan" | "highspeed",
  visibility: "visible" | "hidden",
) {
  return new ProviderConfig({
    group: "zai-family",
    access: new ZhipuAccountAccessConfig({ accountType: "zai", mode }),
    api: new ProviderApiConfig({
      type: "anthropic-messages",
      baseUrl: "https://api.z.ai/api/anthropic",
    }),
    builtinModelIds: ["GLM-5.3"],
    visibility,
  });
}

function makeResolver(input: {
  readonly selectedPlan?: "individual-coding-plan" | "team-coding-plan";
  readonly familyDomain?: "zai" | "bigmodel" | null;
  readonly availability?: "available" | "unavailable";
  readonly seenPlanKinds?: string[];
}) {
  const providers = new ProviderConfigMap([
    ["account:zai-individual-coding-plan", zhipuConfig("individual-coding-plan", "visible")],
    ["account:zai-highspeed-card", zhipuConfig("highspeed", "hidden")],
  ]);
  const resolver = createAccountProviderConnectionResolver({
    readSettings: async () => ({
      providerFamilyDomain: input.familyDomain === undefined ? "zai" : input.familyDomain,
      selections:
        input.selectedPlan === undefined
          ? {}
          : input.selectedPlan === "individual-coding-plan"
            ? { zai: { kind: "individual-coding-plan" } }
            : {
                zai: {
                  kind: "team-coding-plan",
                  productId: "product-1",
                  organizationId: "org-1",
                  projectId: "project-1",
                },
              },
    }),
    loadCodingPlanApiKey: async () => "test-plan-key",
    loadAccountIdentity: async () => "account-1",
    resolveFamilyAvailability: async ({ providers: availabilityProviders }) => {
      input.seenPlanKinds?.push(...availabilityProviders.map((provider) => provider.planKind));
      return Object.fromEntries(
        availabilityProviders.map((provider) => [
          provider.providerId,
          input.availability === "unavailable"
            ? ({ kind: "unavailable", reason: "coding_plan_not_entitled" } as const)
            : ({ kind: "available" } as const),
        ]),
      );
    },
  });
  return { providers, resolver };
}

test("decodeZCodeBuiltinRelease 接受远端新增的隐藏 highspeed Provider", async () => {
  const release = JSON.parse(await readFile(BUILTIN_PATH, "utf8")) as {
    revision: number;
    config: {
      providerConfigRules: {
        providerRules: unknown[];
      } & Record<string, unknown>;
    } & Record<string, unknown>;
  };
  release.revision += 1;
  release.config.providerConfigRules.providerRules.push(HIGHSPEED_RULE);

  const decoded = decodeZCodeBuiltinRelease(release);
  const provider = decoded.config.providers.get("account:zai-highspeed-card");
  assert.ok(provider, "highspeed Provider 应进入解码后的 ProviderConfigMap");
  assert.equal(provider.access?.type, "zhipu-account");
  assert.equal(provider.access?.mode, "highspeed");
  assert.equal(provider.visibility, "hidden");

  const parsedAccess = zcodeProviderAccountAccessSchema.parse({
    ...HIGHSPEED_RULE.config.access,
    entitled: true,
  });
  assert.equal(parsedAccess.mode, "highspeed");
});

test("账号连接解析不把 highspeed 当独立套餐查询，状态跟随当前 Coding Plan", async () => {
  const seenPlanKinds: string[] = [];
  const { providers, resolver } = makeResolver({
    selectedPlan: "individual-coding-plan",
    seenPlanKinds,
  });

  const connections = await resolver({
    configRevision: "rev-1",
    configuredProviders: providers,
    reasons: [],
  });

  assert.deepEqual(seenPlanKinds, ["individual-coding-plan"]);
  const highspeed = connections.find(
    (connection) => connection.providerId === "account:zai-highspeed-card",
  );
  assert.equal(highspeed?.status, "available");

  const noPlan = makeResolver({ familyDomain: "zai" });
  const noPlanConnections = await noPlan.resolver({
    configRevision: "rev-1",
    configuredProviders: noPlan.providers,
    reasons: [],
  });
  assert.equal(
    noPlanConnections.find((connection) => connection.providerId === "account:zai-highspeed-card")
      ?.status,
    "unavailable",
  );
});

test("resolveCurrentAccountAccess 对 highspeed 使用派生规则而非直接比对 selection.kind", async () => {
  const access = {
    type: "zhipu-account",
    accountType: "zai",
    mode: "highspeed",
    entitled: true,
  } as const;
  const loadAccountIdentity = async () => "account-1";

  const individual = await resolveCurrentAccountAccess({
    access,
    readSettings: async () => ({
      providerFamilyDomain: "zai",
      selections: { zai: { kind: "individual-coding-plan" } },
    }),
    loadAccountIdentity,
  });
  assert.deepEqual(individual, {
    type: "zhipu-account",
    family: "zai",
    planKind: "individual-coding-plan",
  });

  const noSelection = await resolveCurrentAccountAccess({
    access,
    readSettings: async () => ({ providerFamilyDomain: "zai", selections: {} }),
    loadAccountIdentity,
  });
  assert.equal(noSelection, null);
});
