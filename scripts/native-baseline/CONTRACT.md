# Native baseline verification

This repository verification module owns no product state. It reads the ND00 ledger, a frozen registry index and current source through asynchronous filesystem and Git adapters. It reports source drift, missing mappings and invalid evidence; it never updates a snapshot or Git reference automatically.

The public TypeScript contract is [contract.ts](contract.ts). Run `node scripts/native-baseline/check.mjs` for the read-only check and `node --test scripts/native-baseline/test/*.test.mjs` for its formal tests. These commands validate the existing product baseline, not a Go application. The contract, manifest and example have a separate no-emit TypeScript check; the JavaScript implementation is verified by lint and the formal tests, not by the root TypeScript project references.

## Boundaries

- `domain` compares already parsed sets and document sections without IO.
- `adapters` reads source, parses the existing TypeScript syntax and inspects Git references. It never imports product implementation modules.
- `app` coordinates the read-only adapters and domain checks.
- The CLI renders the result and exits unsuccessfully on drift or incomplete coverage.
- `coverage.json` is an evidence index, not a second protocol schema or runtime queue.

Source, scenarios and task numbers must remain traceable. Missing, duplicated or unrecognized registry items fail closed. A passing check proves ledger coverage of the declared registries; it does not prove native interaction, performance or all dynamic branches.

See [ND00 specification](../../specs/native-desktop/nd00/README.md) for the behavior, owner, acceptance cases and migration boundary. The CLI composition root injects file/Git adapters into the app coordinator; app does not import adapter implementations.
