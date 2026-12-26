# CLI validation and release

Check changes against the [v3 compatibility rules](../guides/compatibility.md). Run local tests with mock backends. Do not use production credentials. For build and test commands, see [common commands](../../AGENTS.md#common-commands).

## Generated references

Change the command definitions or generator inputs. Run `make docs` and review the [command reference](../usage.md) and [output schema](../output-schema.md). Run `make docs-check` to detect drift. Keep both feature lists synchronized.

## Release evidence

Update the [changelog](../../CHANGELOG.md) before tagging. Use the matching section for the release notes. Record cross-compilation separately from tests on each operating system.

The [v3 report](../reports/2026-10-29-v3/README.md) links to later regression and recovery evidence. Additional completion values, health diagnostics and exceptional API states remain candidates for evaluation. Do not assume that those cases have test coverage.
