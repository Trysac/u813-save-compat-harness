# Testing

## Running

```sh
go test -cover .          # tests with coverage summary
go run ./scripts/check    # every gate, as CI and the factory run it
```

## Policy

- Statement coverage of the library (every package except `scripts/`) must stay at or above 85 %; the gate fails below it.
- Tests live in package `savecompatharness_test` and exercise the public API. They assert observable effects: return values, returned errors (`errors.Is`) and their messages.
- Every rule (`equal`, `no-decrease`, declared conversion) has a passing and a failing test.
- Prefer table-driven tests with `t.Run` subtests; document usage with runnable `Example` functions, which `go test` verifies through their `// Output:` comments.
- The race detector runs whenever cgo and a C compiler are available; the gate prints why when it has to run without it.
- Each bug fix starts with a failing test that reproduces it.
- Tests are deterministic: no network, no wall clock, no dependence on test order.
- Tests check behaviour, not the literal text of the source.

## Fixtures

The sample game in `internal/samplegame` generates three synthetic versions and their saves in Go code. Failing fixtures cover a format change without a declared conversion and a loader that silently drops a field. Fixtures are synthetic and contain no content from any game.

## Layout

`<file>_test.go` sits next to the file it tests. Fixtures and golden files go in `testdata/`.
