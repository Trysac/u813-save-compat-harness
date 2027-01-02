# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Add the results of the engine run of 2027-01-01 in `evidence/`, and state the tested level and engine in the README.
- Add the save-compat-harness library and `savecompat` command (add, run, mutate) with per-field rules, declared conversions, mutation checks, tool-report.v1 reports and a synthetic sample game.
- Accept progress on one line marked `savecompat:`, so engines that print their own lines to standard output can be used.
- Add runnable adapters for Unity (C#) and C++ with u726 in `examples/`, replacing the sketches in `docs/examples/`.
- Initial project structure from the factory utility template.

### Fixed

- Report a value missing from a `map` conversion as `conversion-missing` instead of comparing it unconverted.
- Fail `mutate` with `intact-save-not-loaded` when the game does not load the unchanged save, instead of counting its refusals as passes.
- Refuse to add the same save again with a different format or summary.
- Reject a collection file with trailing data, and remove the temporary file when a write cannot be completed.
- Replace the report schema with the unmodified shared contract.
