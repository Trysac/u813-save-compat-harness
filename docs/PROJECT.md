# Project record

## Objective

Engine-neutral harness that keeps saved games from every shipped version, opens them with the new build and checks progress fields against per-field rules.

## Scope

- In scope: the Go library `savecompatharness`, the `savecompat` command line (add, run, mutate), and a synthetic sample game with three versions used by the tests. The public API is documented in [README.md](../README.md) and tested.
- Out of scope: converting saves, cloud saves, and anything that needs dependencies or I/O without an accepted ADR.

## Timeline

| Date | Event                                                 |
| ---- | ----------------------------------------------------- |
| 2027 | Repository created from the factory utility template. |

## Effort metrics

Measured values only; a value that has not been measured stays "pending measurement".

| Metric                  | Value               |
| ----------------------- | ------------------- |
| Tokens (input / output) | 478659 / 123842     |
| Hours (human)           | pending measurement |
| Cost (USD)              | 0.9182              |
