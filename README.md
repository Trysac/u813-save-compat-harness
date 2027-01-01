# save-compat-harness

Engine-neutral harness that keeps saved games from every shipped version, opens them with the new build and checks progress fields against per-field rules. An update that silently drops player progress goes unnoticed when no test covers old saves; this tool makes old saves part of the tests.

## Install

From the repository until the package is published:

```
go install github.com/Trysac/u813-save-compat-harness/cmd/savecompat@latest
```

## Usage

The game provides a command that takes a save path and prints JSON progress fields. The harness never parses the save format.

```
savecompat add --root saves --save slot1.sav --version 1.2.0 --format 1 --summary summary.json --apply
savecompat run --root saves --config limits.json -- ./game-progress-command
savecompat mutate --root saves --config limits.json --apply -- ./game-progress-command
echo "exit code: $?"
```

`add` only writes with `--apply`. `run` and `mutate` work on copies, so stored saves keep their sha256. `--json` prints a tool-report.v1 report. Exit codes: 0 pass or advisory, 1 error findings, 2 usage or configuration, 3 not measured (for example an empty collection).

## Public API

Package `savecompatharness` (module `github.com/Trysac/u813-save-compat-harness`) exposes `Add`, `Run`, `MutateRun`, `Mutants`, `CombineExit`, the `Runner` interface and `ExecRunner`, which only calls the game command.

Errors are `*Error` values with a stable `Code`.

The limits file (`limits.json`) declares:

- `current_format`.
- One rule per field: `equal` or `no-decrease`.
- Conversions per old format, using `multiply`, `add` or `map`.
- Optional `timeout_ms`.

Rules reported: `field-lost`, `conversion-missing`, `empty-overwrite`, `loader-rewrote`, `no-limit`, `missing`, `damaged`, `locked`, and the mutation rules. A field without a limit is reported as `no-limit` and counts as a fail. A missing measure is reported as null, never 0.

Limits: saves 64 MiB, limits and summary files 1 MiB, manifest 16 MiB, 10000 entries, game output 1 MiB, JSON depth 32.

The values in `docs/ARCHITECTURE.md` are examples.

## Adapters

Documented adapters for Unity (C#) and for C++ with u726 are in `docs/examples/`. Both are untested sketches. The sample game used by the tests is synthetic.

## Report schema

The schema the reports are validated against is in `docs/schemas/c5-tool-report.v1.schema.json`.

## Security

See [docs/SECURITY.md](docs/SECURITY.md) for the threat model.

## Development

```
go run ./scripts/check
```

See `docs/ARCHITECTURE.md`. Out of scope: converting saves, cloud saves.
