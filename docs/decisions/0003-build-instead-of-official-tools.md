# Build a save compatibility harness instead of using an official tool

Status: accepted

## Context

Checked on 2026-12-31. Unity Test Framework runs Edit Mode and Play Mode tests from the command line. The [page read](https://docs.unity.com/en-us/engine/6000.3/manual/programming-environment/test-framework-introduction) describes no save compatibility feature. No Unreal page about save versioning was opened, so this record makes no claim about Unreal.

## Decision

Build the missing part: keep saves per released version, load them with the new build, compare the progress and report what was lost. The game's own loader stays in charge of the format, and an engine's test runner can still call the harness.

## Consequences

Each game needs a small adapter that prints its progress. If an engine ships an equivalent feature, this decision must be reviewed.
