# nju-connect architecture

nju-connect is a campus VPN client built around a single Go CLI (`cmd/nju-connect`)
that owns every protocol, secret, and runtime, paired with thin UI shells that
drive the CLI over its strong contract: a native SwiftUI menu-bar app on macOS
(`macos/`) and a `CGO_ENABLED=0` system tray and desktop control panel on
Windows and Linux (`cmd/nju-connect-desktop`). It defaults to the **aTrust**
backend (through the pinned AGPL-3.0 `mythologyli/zju-connect` client). The
legacy **EasyConnect** backend (including its uTLS/RSA/gVisor dataplane) is
isolated behind the optional `-tags easyconnect` build tag (`EASYCONNECT=1`)
and excluded from default builds. Traffic leaves through one numeric loopback
SOCKS5 listener (`127.0.0.1:1081` by default).
nju-connect never creates a kernel TUN, installs routes, changes DNS or
firewall rules, or installs a persistent vendor service.

The observable CLI surface (commands, exit codes, JSON, and UI shell command
lines) is specified in [`cli-contract.md`](cli-contract.md). Downstream browser,
proxy, and research tool integrations are documented in
[`ecosystem.md`](ecosystem.md).

```mermaid
flowchart LR
    MAC["macOS SwiftUI menu-bar app"]
    DESK["Windows / Linux tray & desktop UI"]
    CLI["nju-connect CLI"]
    CONFIG["config.toml + owner-only secret files"]
    STATUS["private runtime control endpoint"]
    EASY["EasyConnect backend"]
    ATRUST["aTrust backend seam"]
    CORE["zju-connect protocol core"]
    CLIENTS["PAC / sing-box / Mihomo / SSH / Zotero"]

    MAC -->|child processes| CLI
    DESK -->|child processes| CLI
    CLI --> CONFIG
    CLI --> EASY
    CLI --> ATRUST
    ATRUST --> CORE
    CLI --> STATUS
    STATUS --> MAC
    STATUS --> DESK
    CLIENTS -->|127.0.0.1:1081| CLI
```

## Ownership

| Layer | Owns | Must not own |
| --- | --- | --- |
| `cmd/nju-connect` | Cobra commands, output formatting, exit codes | business logic |
| `cmd/nju-connect-desktop`, `internal/desktopui` | Win32 / Linux SNI system tray, loopback control panel (`127.0.0.1`), campus PAC & routing snippets, CLI child orchestration | passwords on disk, protocol requests, direct runtime sockets |
| `internal/app` | setup, account, connect lifecycle, background handoff, speed test; every dependency injected through `app.Deps` | terminal rendering |
| `internal/tui` | huh forms on a terminal, line prompts otherwise | protocol state |
| `internal/config` | backend, gateway, authentication selection, loopback listener | cookies, OAuth browser state, passwords |
| `internal/credential` | owner-only secret files in the state directory | anything but opaque secret bytes |
| `internal/owneronly` | Unix `euid` + `0700`/`0600` checks; Windows owner SID + protected user-only DACLs | configuration semantics |
| `internal/backend` | backend vocabulary, catalog, endpoints | UI state, secret storage |
| `internal/backend/easyconnect` | EasyConnect authentication and native session handoff | aTrust resources |
| `internal/backend/atrust` | `Core`/`Session`/`Tunnel`/`Prompter`, the zju-connect adapter, resource model, SOCKS routing, OAuth callback validation | EasyConnect tokens |
| `internal/runtime`, `internal/core` | the EasyConnect userspace dataplane | configuration, credentials |
| `internal/runtimecontrol` | Unix domain socket (`darwin`/`linux`) and token-authenticated loopback TCP endpoint (`windows`) for status/disconnect | runtime state (it only reports it) |
| `NJUConnectUI` (Swift) | macOS menu-bar backend selection and sanitized presentation | passwords, protocol requests, sockets |
| `ATrustOAuthHelper` (Swift) | an isolated WebKit profile for browser login; returns only the authorization code | aTrust session state, passwords |

The Go core never depends on Swift. CI checks the Go core (including cross-builds
for Linux, macOS, and Windows) and the Swift shell in separate jobs.

## UI shells (macOS menu bar & Windows/Linux desktop)

Both the macOS app (`Contents/Helpers/nju-connect`) and `nju-connect-desktop`
(sibling `nju-connect` / `nju-connect.exe` or `$NJU_CONNECT_HELPER`) run the CLI
as child processes and parse only strong-contract output:

1. The user picks Off, EasyConnect, or aTrust. The UI stops an active runtime
   first, then runs `configure --backend <name>`, which writes only
   non-secret settings and refuses while a runtime is live.
2. It starts `connect --verification-code-stdin`. EasyConnect adds
   `--background` and hands off to the detached runtime; aTrust runs as a
   foreground child whose lifetime is the session.
3. It reads `status --json`, and `status --json --watch` while the panel is
   open. The status `profile` (`community-utls` or `atrust-tcp`) names the
   backend that owns the runtime; on launch the UI adopts an existing runtime.

Switching backends never mutates a live session: stop, replace, and start is
the boundary, which lets both backends share the one SOCKS listener.

Secrets reach the CLI only through a child pipe: `setup --password-stdin` for
the password, and the running `connect` process's stdin for one-time codes or
OAuth callback URLs. Neither UI shell puts secrets in arguments, environment
variables, HTTP responses, or logs. Gateway defaults and authentication
capabilities come from `backends --json`.

On Windows and Linux, `nju-connect-desktop` compiles with `CGO_ENABLED=0`:

- **Windows**: pure-Go Win32 system tray (`Shell_NotifyIconW`) with single-instance
  mutex, programmatic 32×32 ARGB state icons, native right-click context menu,
  and app-window launcher (`--app=`).
- **Linux**: pure-Go D-Bus `StatusNotifierItem` session-bus registration (with
  automatic standalone app-window fallback on environments without a tray
  watcher, such as WSLg or minimal window managers).
- **Loopback control server**: binds `127.0.0.1:0` (or explicit loopback port),
  authenticates the browser session via a 32-byte random bootstrap token
  exchanged for an `HttpOnly; SameSite=Strict` cookie, enforces CSRF and
  loopback `Host`/`Origin` checks on mutations, streams state over SSE, and
  serves `/proxy.pac` for selective campus academic routing.

## EasyConnect runtime

```mermaid
flowchart TD
    cfg["internal/config"] --> auth["easyconnect/auth\nHTTPS auth and bootstrap"]
    cred["internal/credential"] --> auth
    auth --> plan["internal/core\nDataplanePlan"]
    auth --> token["NativeGatewayToken"]
    plan --> app["easyconnect/session\napplication adapter"]
    token --> app
    app --> owner["runtime.Owner\nreadiness and watchdog"]
    owner --> command["command runner\nassigned IPv4 + heartbeat"]
    owner --> cohort["RX + TX cohort"]
    owner --> socks["SOCKS runner"]
    command --> userspace["gVisor userspace stack"]
    userspace --> cohort
    userspace --> socks
    cohort --> profile["ProtocolProfile\nversion-sensitive framing"]
```

`runtime.NativeSession` owns the token copy, the channel-backed gVisor stack,
the stream cohort, the SOCKS listener, and their shutdown. `ProtocolProfile`
owns only version-sensitive command and data framing.

`runtime.Owner` is the single state authority. Its readiness set is exactly
command, RX, TX, and SOCKS:

```text
all four ready                                 -> connected
any component drops after connected            -> reconnecting
initial or partial readiness                   -> connecting
reconnecting without recovery before watchdog  -> renewal_required
```

RX and TX are one failure domain: the first worker failure cancels the
generation, closes both streams, and waits for both before the next generation
opens. The observer is a sanitized, serialized projection of this state; it
never exports gateway addresses, cookies, tokens, wire bytes, or raw errors.

### Background runtime and private control endpoint

`connect --background` (EasyConnect) authenticates in the foreground, then
re-executes the binary as the hidden `_native-runtime` command. Only the
configuration, the dataplane plan, the 48-byte `NativeGatewayToken`, the
profile, and the `.sock` control path cross an inherited pipe; nothing goes
into argv, the environment, or disk, and both sides zero their token copies:

- **Linux and macOS**: the JSON handoff travels over inherited **fd 3**, the
  child writes the 1-byte readiness signal (`0x01`) on **fd 4**, and
  `internal/runtimecontrol` serves an owner-only (`0600`) Unix domain socket
  inside a `0700` per-user runtime directory.
- **Windows**: `_native-runtime` spawns detached with
  `CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW`, reads the JSON handoff from a
  pipe on `Stdin`, writes the 1-byte readiness signal (`0x01`) to a pipe on
  `Stdout`, logs sanitized output to a DACL-restricted `runtime.log`, and
  `internal/runtimecontrol` binds `127.0.0.1:0` with a 32-byte random bearer
  token stored in an owner-only, protected-DACL `.sock` metadata file verified
  with constant-time comparison.

## aTrust backend

`NewCore` adapts the upstream `client/atrust` package to `Core`:

- `Discover` calls the public `authConfig` discovery through
  `Endpoint.DialHost()`. `backend.ATrustEndpoint` keeps `vpn.nju.edu.cn` as
  the TLS and OAuth identity while dialing `219.219.118.20`, because public
  DNS still resolves the name to the EasyConnect appliance. Profiles naming
  the retired `ztna.nju.edu.cn` are redirected.
- `Authenticate` collects the password or OAuth code through the `Prompter`
  before calling upstream `Setup`. The upstream client reads later factors
  (SMS code, captcha) with `fmt.Scanln` after logging a prompt, so the adapter
  installs a scoped bridge that swaps `os.Stdin` for a pipe, watches the
  upstream log lines, and answers each prompt through the `Prompter`. The bridge
  also recognizes a rejected password (`Code: N` after
  `/passport/v1/auth/psw`). Upstream logins are serialized because the bridge
  is process-wide.
- The standard logger belongs to the adapter from `NewCore` on (`upstreamLog`),
  because the upstream client also logs during discovery and for the whole
  session. Its lines never reach the terminal; the host may route them to a
  debug sink with `SetUpstreamDebugLog` (the CLI does so for
  `NJU_CONNECT_DEBUG=1`).
- `Resume` runs `Setup` with the saved client data and refuses every prompt;
  any non-network rejection is `ErrSessionExpired`.
- `Session.Resources` translates upstream IP, domain, and DNS resources, and
  `Tunnel.DialTCP` passes the original SOCKS domain to the node.

The saved client data is opaque outside the core and lives in its own
owner-only file, `atrust-client-data`. On macOS, the optional OAuth helper
keeps a separate WebKit profile; on Windows, Linux, or headless sessions, OAuth
sign-in works via the browser login URL and pasted callback URL in either the
CLI or `nju-connect-desktop`.

Known gaps, inherited from the upstream client: it dials with its own dialer
(a configured upstream proxy is ignored), does not verify gateway or node
certificates, and has no gateway-side logout. Detached `--background` handoff,
graphical captcha, UDP/L3, and IPv6 resources are not implemented on aTrust
(on Linux, `systemd --user` manages foreground `nju-connect connect` for both
EasyConnect and resumed aTrust sessions).

## Campus speed test

`speedtest` runs a pinned LibreSpeed helper against only `speed.nju.edu.cn`
over IPv4. It probes the direct path first and falls back to the live
runtime's loopback SOCKS listener only when the direct probe fails. The helper
ignores ambient proxy variables, disables telemetry and sharing, and is a
separately executed LGPL component: with Homebrew, the
`librespeed-cli-nju-connect` Formula builds it from the source kept in
`soundadam/pace`; on Linux and Windows without Homebrew, the CLI discovers an
owner-validated `librespeed-cli-nju-connect[.exe]` next to the binary, in
standard system paths, or via `NJU_CONNECT_LIBRESPEED_CLI`.

## Platforms

| Capability | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Build (`CGO_ENABLED=0` Go binaries) | amd64, arm64 | amd64, arm64 (+ universal `.app`) | amd64, arm64 |
| Config and secret ownership checks | `euid` + `0700`/`0600` mode | `euid` + `0700`/`0600` mode | owner SID + DACL (only current user, SYSTEM, Administrators); new paths get a protected user-only DACL |
| Runtime status & disconnect control | owner-only Unix domain socket | owner-only Unix domain socket | owner-only `.sock` metadata + bearer-token loopback TCP |
| Background runtime (`connect --background`, EasyConnect) | yes (fd 3 / fd 4 pipes) | yes (fd 3 / fd 4 pipes) | yes (pipe stdin/stdout, `CREATE_NO_WINDOW`) |
| Desktop / tray UI | `nju-connect-desktop` (SNI tray + control panel) | SwiftUI menu-bar app (`nju-connect.app`) | `nju-connect-desktop.exe` (Win32 tray + control panel) |
| Packaging | Homebrew, `.deb`, AUR, Nix Flake, `.tar.gz`, Docker | Homebrew Cask, universal `.zip`, Nix Flake | Scoop, WinGet, `.zip` |

Secrets are owner-only files on every platform rather than the OS keyring:
one code path, no keyring prompts or re-prompts after a rebuild, and moving
the state directory moves everything. Any process running as the user can
read them, which the macOS Keychain through `/usr/bin/security` allowed as
well.

## Releases and dependencies

nju-connect is AGPL-3.0-or-later; it must be AGPL because it links
zju-connect, and `sing-tun` and `sing` are GPL-3.0-or-later.
`THIRD_PARTY_NOTICES` indexes every linked module, and a binary release must
ship their license texts and the corresponding source. Re-derive the linked set
with `go list -deps ./cmd/nju-connect ./cmd/nju-connect-desktop` for each OS
when imports change.

Before a release, from a clean worktree:

```sh
make check              # fmt-check, test, test-race, vet, leak-check
make build build-platforms
make release-check      # adds swift test
```

The tag then drives the build; see [Releases](../README.md#releases).
Developer ID signing and notarization are not configured, so macOS app builds
are ad-hoc signed.
