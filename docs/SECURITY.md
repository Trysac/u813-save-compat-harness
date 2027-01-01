# Security notes

## Threat model

`github.com/Trysac/u813-save-compat-harness` is a library and command line tool. It reads save files and runs the game command, given by the user, with a save path argument. It makes no network calls. The main risks are:

- **Supply chain**: a compromised dependency or CI action. Mitigation: standard library only, `go.sum` verification, `govulncheck` in the local gates, Dependabot weekly updates, actions pinned by commit SHA, minimal workflow permissions.
- **Leaked secrets**: tokens committed by mistake. Mitigation: `gitleaks` runs in the local gates and in CI; `.env` files are git-ignored.
- **Insecure code**: disabled TLS verification, weak crypto, command injection. Mitigation: a `security` gate (gosec, high severity fails, `#nosec` ignored); fix the code instead of silencing it.
- **Untrusted input**: save files and game output may be hostile. Mitigation: bounded reads (saves 64 MiB, limits and summaries 1 MiB, manifest 16 MiB, game output 1 MiB, JSON depth 32), a game command timeout (`timeout_ms`), explicit typed errors, and checks on copies so stored originals are never modified.

## Not defended

- The game command is trusted. It runs with the privileges of the user who invokes the harness; the harness does not sandbox it.
- A save that the harness cannot read or verify is reported as `missing`, `damaged` or `locked`; the harness does not repair it.
- The harness does not parse save formats, so it cannot detect corruption that the game command reports as valid progress.
- The limits are fixed in the code; saves or outputs above them are rejected, not streamed.

## Publishing

Releases are git tags served through the Go module proxy and checksum database. No registry token is stored in the repository.

To report a vulnerability, see [SECURITY.md](../SECURITY.md).
