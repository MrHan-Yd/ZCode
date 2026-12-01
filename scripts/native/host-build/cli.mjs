#!/usr/bin/env node
import { bundleHost } from "./bundle.mjs";
import { checkHost } from "./check.mjs";
import { prepareHost } from "./prepare.mjs";

const command = process.argv[2] ?? "all";

async function main() {
  switch (command) {
    case "bundle":
      await bundleHost();
      break;
    case "prepare":
      await prepareHost();
      break;
    case "check":
      await checkHost();
      break;
    case "all":
      await bundleHost();
      await prepareHost();
      await checkHost();
      break;
    default:
      throw new Error(`未知命令：${command}（可用：bundle|prepare|check|all）`);
  }
}

main().catch((error) => {
  console.error("[host]", error.message ?? error);
  process.exitCode = 1;
});
