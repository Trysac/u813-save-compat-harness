// Package savecompatharness keeps saved games from every shipped version of a game,
// opens them with a new build through a game command, and checks the progress fields
// that command prints against per-field rules.
//
// The harness never parses a save format. The game command receives one argument, the
// path of a working copy of the save, and prints a JSON object with progress fields.
// Exit code 10 or a JSON object with an error key means a controlled refusal; the
// key recovered_from_backup marks a recovery. Any other failure is a crash.
//
// Reports follow the tool-report.v1 contract. Nothing in the collection is modified
// by a check, and nothing is written without an explicit apply option.
package savecompatharness
