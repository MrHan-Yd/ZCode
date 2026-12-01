import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";

import { loadBuiltinProviderConfig } from "../../builtin-provider-config.mjs";
import { bundleFile, bundleDir, metafileFile, repoRoot } from "./paths.mjs";

const requireFromServer = createRequire(path.join(repoRoot, "packages/server/package.json"));

const nativeAddonPlugin = {
  name: "native-addon",
  setup(build) {
    build.onResolve({ filter: /\.node$/ }, (args) => ({ path: args.path, external: true }));
  },
};

export async function bundleHost() {
  const { build } = requireFromServer("esbuild");
  const version = JSON.parse(await readFile(path.join(repoRoot, "package.json"), "utf8")).version;
  const { content } = await loadBuiltinProviderConfig({ root: repoRoot });

  await mkdir(bundleDir, { recursive: true });
  const result = await build({
    absWorkingDir: path.join(repoRoot, "packages/server"),
    entryPoints: ["src/entry-stdio.ts"],
    bundle: true,
    outfile: bundleFile,
    platform: "node",
    format: "cjs",
    target: "node24",
    external: ["node-pty"],
    plugins: [nativeAddonPlugin],
    banner: {
      js: 'var __import_meta_url = require("url").pathToFileURL(__filename).href; var __import_meta_dirname = __dirname;',
    },
    define: {
      "import.meta.url": "__import_meta_url",
      "import.meta.dirname": "__import_meta_dirname",
      __ZCODE_VERSION__: JSON.stringify(version),
      __ZCODE_BUILTIN_PROVIDER_CONFIG_JSON__: JSON.stringify(content),
    },
    metafile: true,
    logLevel: "info",
  });

  await writeFile(metafileFile, `${JSON.stringify(result.metafile, null, 2)}\n`, "utf8");
  console.log(`[host] bundled ${path.relative(repoRoot, bundleFile)} (${version})`);
  return { version, metafile: result.metafile };
}
