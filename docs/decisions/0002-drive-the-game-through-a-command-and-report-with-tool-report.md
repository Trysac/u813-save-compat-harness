# Drive the game through a command and report with tool-report.v1

Status: accepted (generated, pending human review)

## Context

Old saves must be opened by a new build without the harness knowing any engine or save format, and the results must be machine-readable and reproducible without touching the stored saves.

## Decision

The harness copies each save to a temporary working file and calls a game command with that path as its only argument; the command prints progress JSON, alone or on one line marked `savecompat:` when the engine prints other lines. Exit code 10 or an error key is a controlled refusal, recovered_from_backup marks a recovery, anything else is a crash or timeout. Field rules (equal, no-decrease, declared conversions per old format) live in one limits file. Results are a tool-report.v1 document with typed findings, exit codes 0/1/2/3, and an empty collection is not_measured. Mutations are built from bytes without reading the format.

## Consequences

The harness works with any engine through a small adapter and never needs a format parser. Correctness of progress fields depends on the adapter reporting honestly. Rewrites by the loader are detected only through the sha256 of the working copy. Conversions are limited to multiply, add and map per field.
