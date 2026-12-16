import { build } from "esbuild";
import { mkdir, rm, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// 把插件 MCP server 构建到 dist/：server.mjs 自包含（运行时不读 node_modules）。
// 本地 fork 没有官方 UI plugin host（mcp-apps 面板运行时），因此只产出静态占位 panel.html，
// 部署与访问统计由 skill + commands + zcode-site CLI + MCP 资源提供。
const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const dist = join(root, "dist");
await rm(dist, { recursive: true, force: true });
await mkdir(join(dist, "ui"), { recursive: true });

await build({
  metafile: true,
  entryPoints: [join(root, "src/server/main.ts")],
  outfile: join(dist, "server.mjs"),
  bundle: true,
  platform: "node",
  format: "esm",
  target: "node24",
  legalComments: "none",
  alias: {
    "@zcode/shared/zcodeEndpoint": resolve(
      root,
      "..",
      "..",
      "..",
      "..",
      "packages",
      "shared",
      "src",
      "zcodeEndpoint.ts",
    ),
  },
  banner: {
    js: 'import { createRequire as __createRequire } from "node:module"; const require=__createRequire(import.meta.url);',
  },
});

await writeFile(
  join(dist, "ui", "panel.html"),
  `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>ZCode Sites</title>
  </head>
  <body>
    <main>
      <h1>ZCode Sites</h1>
      <p>This build provides the Sites skill, slash commands, CLI, and MCP resources.
      Use <code>/site-status</code>, <code>/site-analytics</code>, or <code>zcode-site analytics</code>
      to inspect deployments and visit statistics. The interactive panel requires the ZCode UI plugin host.</p>
    </main>
  </body>
</html>
`,
);
