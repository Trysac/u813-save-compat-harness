# save-compat-harness

> **Level: L2.** Tested on 2027-01-01 with Unity 6000.3.27f1 and a C++ program, on Windows. CI does not run the engine. Cases, results and limits: [evidence/2027-01-01](evidence/2027-01-01/README.md).

Engine-neutral harness that keeps saved games from every shipped version, opens them with the new build and checks progress fields against per-field rules. An update that silently drops player progress goes unnoticed when no test covers old saves; this tool makes old saves part of the tests.

## Install

From the repository until the package is published:

```
go install github.com/Trysac/u813-save-compat-harness/cmd/savecompat@latest
```

## Usage

The game provides a command that takes a save path and prints its progress on standard output. The harness never parses the save format.

Standard output must hold either one JSON object and nothing else, or exactly one line that starts with `savecompat:` followed by the JSON object. Use the marked line when the engine writes its own lines to standard output; the harness then ignores the rest.

```
savecompat add --root saves --save slot1.sav --version 1.2.0 --format 1 --summary summary.json --apply
savecompat run --root saves --config limits.json -- ./game-progress-command
savecompat mutate --root saves --config limits.json --apply -- ./game-progress-command
echo "exit code: $?"
```

`add` only writes with `--apply`. `run` and `mutate` work on copies, so stored saves keep their sha256. `mutate` first opens each unchanged save and fails with `intact-save-not-loaded` if it does not load. `--json` prints a tool-report.v1 report. Exit codes: 0 pass or advisory, 1 error findings, 2 usage or configuration, 3 not measured (for example an empty collection).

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

A `map` conversion applies only to the values it lists. A value that is not listed, with no `multiply` or `add`, is reported as `conversion-missing`.

The harness cannot tell whether a save recovered from a backup holds the right progress after a mutation: it accepts any controlled recovery.

[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) shows an example of each file.

## Adapters

[examples/](examples/README.md) holds an adapter for Unity (C#) and one for C++ with [u726](https://github.com/Trysac/u726-versioned-save), with the commands to build and run them. Both were run by hand against three save versions; the automated tests use a synthetic sample game and do not build them.

A Unity player writes standard output to the file given with `-logFile`. Pass `-logFile -` so the harness can read it.

## Report schema

The schema the reports are validated against is in `docs/schemas/c5-tool-report.v1.schema.json`. It is an unmodified copy of the shared contract, SHA-256 `f02112787ac614e62a795cd60e159a6399c6a4866e74eb1d4458455fc00cd3a2`.

## Security

See [docs/SECURITY.md](docs/SECURITY.md) for the threat model.

## Development

```
go run ./scripts/check
```

See `docs/ARCHITECTURE.md`. Out of scope: converting saves, cloud saves.
