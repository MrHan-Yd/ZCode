import { fileURLToPath, pathToFileURL } from "node:url";
import { checkBaselineCoverage } from "./app/check.mjs";
import {
  checkLocalLinks,
  readBaselineSnapshot,
  readLedgerDocument,
  readLedgerFiles,
  readRegistryCatalog,
  readTaskIds,
} from "./adapters/repository.mjs";
import { checkGitBaseline } from "./adapters/git-baseline.mjs";

const adapters = {
  readBaselineSnapshot,
  readRegistryCatalog,
  readTaskIds,
  readLedgerDocument,
  readLedgerFiles,
  checkLocalLinks,
  checkGitBaseline,
};

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const result = await checkBaselineCoverage(
    { repositoryRoot: fileURLToPath(new URL("../../", import.meta.url)) },
    adapters,
  );
  process.stdout.write(`ND00 coverage: ${result.ok ? "OK" : "FAILED"}\n`);
  for (const registry of result.registries)
    process.stdout.write(`- ${registry.id}: ${registry.items} items\n`);
  process.stdout.write(`mappings: ${result.mappings}\nscenarios: ${result.scenarios}\n`);
  for (const error of result.errors) process.stderr.write(`- ${error}\n`);
  process.exitCode = result.ok ? 0 : 1;
}
