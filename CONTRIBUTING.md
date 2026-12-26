# Contributing to nju-connect

Thank you for contributing to `nju-connect`. Before opening a pull request,
read [`docs/architecture.md`](docs/architecture.md) and
[`docs/cli-contract.md`](docs/cli-contract.md) so changes stay aligned with the
project's boundaries.

## Architecture invariants

1. **Loopback SOCKS5 only.** `nju-connect` exposes a numeric loopback SOCKS5
   listener (`127.0.0.1:1081` by default) and never creates a kernel TUN,
   modifies host routing tables, edits DNS/firewall settings, or installs a
   privileged daemon.
2. **One protocol core, thin UI shells.** `cmd/nju-connect` owns configuration,
   credential files, protocol backends, and runtime state. Both the macOS
   SwiftUI app (`macos/`) and the Windows/Linux desktop shell
   (`cmd/nju-connect-desktop`, `internal/desktopui`) drive the CLI via child
   processes and parse only strong-contract output.
3. **Zero leaked secrets.** Passwords, one-time verification codes, cookies,
   gateway tokens, and aTrust session data must never appear in CLI flags,
   environment variables, logs, HTTP responses, or unredacted status snapshots.
   Persistent files in `os.UserConfigDir()/nju-connect` must go through
   `internal/owneronly` (`0700` dirs / `0600` files on Unix; protected
   user-only DACLs on Windows).

## Local build and verification

Requires Go (matching [`go.mod`](go.mod)) and, for the macOS menu-bar target,
Xcode / Swift on macOS.

```sh
# Format, unit tests, race detector, go vet, and runtime goroutine leak checks
make check

# Cross-compile CLI and desktop UI across Linux, macOS, and Windows (CGO_ENABLED=0)
make build-platforms

# Full pre-release check on macOS (adds swift test and git diff --check)
make release-check
```

To preview UI shells locally without touching live campus credentials:

```sh
# macOS SwiftUI menu-bar preview
make macos-preview

# Windows / Linux desktop control panel demo mode (also works on macOS)
go run ./cmd/nju-connect-desktop --demo --no-tray
```

## CLI contract and golden fixtures

The JSON schemas, NDJSON event streams, stderr error prefixes, and exit codes
documented in [`docs/cli-contract.md`](docs/cli-contract.md) are **strong
contract** shared between the Go CLI, the macOS Swift tests, and
`internal/desktopui`.

- Do not break strong-contract output unless updating all consumers and
  `testdata/contract/*` in the same pull request.
- When an intentional CLI output change is made, regenerate fixtures and review
  every line of `git diff`:

```sh
go test ./cmd/nju-connect -update
```

## Dependencies and AGPL-3.0 compliance

`nju-connect` is distributed under **AGPL-3.0-or-later**. Every binary release
bundles [`LICENSE`](LICENSE), [`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES), and
upstream module license files via `scripts/package.sh`.

- Prefer the Go standard library and dependencies already pinned in `go.mod`.
- `cmd/nju-connect` and `cmd/nju-connect-desktop` must build cleanly with
  `CGO_ENABLED=0` on `linux/{amd64,arm64}` and `windows/{amd64,arm64}`.
- If a change adds or updates a Go module in `go.mod`, re-audit linked modules
  across `linux`, `darwin`, and `windows` (`GOOS=<os> go list -deps ./cmd/...`),
  update [`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES), and update `vendorHash`
  in [`flake.nix`](flake.nix).
