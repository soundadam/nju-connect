# nju-connect

[简体中文](README.md) · English · [Project Page](https://soundadam.com/en/projects/nju-connect/) · [Releases](https://github.com/soundadam/nju-connect/releases) · [Ecosystem & Routing Guide](docs/ecosystem.md)

A native campus VPN client for Nanjing University (using **aTrust** by default, with optional **EasyConnect** via `-tags easyconnect`) across **macOS**, **Windows**, and **Linux** — built for off-campus research, lab GPU servers, HPC clusters, and library databases.

`nju-connect` ships a native SwiftUI menu-bar app on macOS, a `CGO_ENABLED=0` system tray and desktop control panel (`nju-connect-desktop`) on Windows and Linux, and a single shared Go CLI (`nju-connect`) across all platforms. When connected, it exposes one local loopback SOCKS5 proxy (`127.0.0.1:1081` by default) without creating virtual adapters, rewriting system routes or DNS, modifying firewall rules, or installing privileged background daemons.

![macOS menu-bar panel](site/img/menubar.svg)

![Windows and Linux desktop control panel and selective routing](site/img/desktop.svg)

![Terminal CLI status and campus speed test](site/img/terminal.svg)

## Why not the official Sangfor client

| Aspect | Official EasyConnect / aTrust | `nju-connect` |
| --- | --- | --- |
| Host networking | Installs a virtual adapter and rewrites global routes & DNS | Loopback SOCKS5 listener only (`127.0.0.1:1081`); 0 route or DNS edits |
| Background footprint | Privileged root/SYSTEM daemons and browser helpers | Unprivileged user process; nothing lingers after exit |
| Proxy & mesh coexistence | Collides with `sing-box`, `Mihomo`, `Tailscale`, `Docker`, `WSL2` | Zero conflict; plugs straight into `sing-box` / `Mihomo` as a SOCKS5 outbound |
| Gateways | Separate EasyConnect and aTrust desktop clients | Both EasyConnect and aTrust in one binary sharing one SOCKS5 port |
| Desktop & headless use | Heavy desktop GUI only | macOS menu-bar app, Windows/Linux tray & control panel, CLI, `systemd --user`, Docker |
| Credentials & source | Proprietary binaries | `AGPL-3.0-or-later`; owner-only `0600` / protected-DACL files, never in argv or logs |

## Installation

### macOS (Apple Silicon & Intel)

Install the universal menu-bar app `nju-connect.app`, the `nju-connect` CLI, and the campus speed-test helper via Homebrew:

```sh
brew trust --tap soundadam/tap
brew install --cask soundadam/tap/nju-connect
```

Or download `nju-connect-<version>-macos-universal.zip` from [Releases](https://github.com/soundadam/nju-connect/releases/latest) and move `nju-connect.app` into `/Applications` (the CLI binary lives at `nju-connect.app/Contents/Helpers/nju-connect`).

> [!NOTE]
> The macOS app is ad-hoc signed and not notarized by Apple. Homebrew strips the quarantine attribute automatically; if you download the `.zip` manually and Gatekeeper blocks the first launch, allow it in **System Settings › Privacy & Security** or run:
> ```sh
> xattr -dr com.apple.quarantine /Applications/nju-connect.app
> ```

### Windows (`x86_64` & `ARM64`)

Windows packages include both `nju-connect.exe` (CLI) and `nju-connect-desktop.exe` (Win32 system tray and desktop control panel with built-in campus academic PAC):

- **Scoop** (registers CLI commands and Start Menu shortcut):
  ```powershell
  scoop install https://github.com/soundadam/nju-connect/releases/latest/download/nju-connect.scoop.json
  ```
- **WinGet**:
  ```powershell
  winget install soundadam.nju-connect
  ```
- **Portable `.zip`**: Download `nju-connect-<version>-windows-<x86_64|aarch64>.zip` from [Releases](https://github.com/soundadam/nju-connect/releases/latest). Binaries are unsigned; click **More info › Run anyway** if Windows SmartScreen prompts on first run.

### Linux (`x86_64` & `aarch64`)

Linux packages include `nju-connect` (CLI), `nju-connect-desktop` (`StatusNotifierItem` system tray and desktop control panel), a FreeDesktop `.desktop` launcher and SVG icon, and a `systemd --user` service unit:

- **Debian / Ubuntu / WSL2 (`.deb`)**:
  Download the `.deb` package from [Releases](https://github.com/soundadam/nju-connect/releases/latest):
  ```sh
  sudo apt install ./nju-connect_<version>_amd64.deb   # or arm64.deb
  ```
- **Arch Linux (AUR)**:
  Install `nju-connect-bin` from the AUR, or build from [`packaging/aur/PKGBUILD`](packaging/aur/PKGBUILD).
- **Homebrew on Linux**:
  ```sh
  brew trust --tap soundadam/tap
  brew install --cask soundadam/tap/nju-connect
  ```
- **Nix / NixOS / Home Manager**:
  ```sh
  nix run github:soundadam/nju-connect -- --help
  ```
  [`flake.nix`](flake.nix) also exports `nixosModules.default` and `homeManagerModules.default` (`services.nju-connect.enable = true;`).
- **Portable `.tar.gz`**: Download `nju-connect-<version>-linux-<x86_64|aarch64>.tar.gz` from [Releases](https://github.com/soundadam/nju-connect/releases/latest).
- **Docker / Homelab / NAS (Synology / TrueNAS / Unraid)**:
  ```sh
  docker compose run --rm nju-connect setup
  docker compose up -d
  ```
  See [`compose.yaml`](compose.yaml) and [`docs/ecosystem.md`](docs/ecosystem.md) for `0700` volume ownership and Tailscale/LAN forwarding.

### Build from source

```sh
go build -o bin/nju-connect ./cmd/nju-connect
CGO_ENABLED=0 go build -o bin/nju-connect-desktop ./cmd/nju-connect-desktop
```

## Quick start

### Graphical UI

- **macOS**: Open `nju-connect.app`. Click the shield icon in the menu bar to configure credentials, switch between `EasyConnect` and `aTrust`, inspect live 30-second throughput, or run a `speed.nju.edu.cn` speed test.
- **Windows / Linux**: Launch `nju-connect-desktop`. Left-click the tray icon to open the control panel (or right-click for quick connect/disconnect and copying `127.0.0.1:1081`). Copy a ready-to-use `sing-box` or `Mihomo` routing config from the bottom row, or the local `/proxy.pac` URL from the **…** menu.

### Command line

```sh
nju-connect setup                 # guided wizard for backend, gateway, account, and password
nju-connect connect               # start tunnel in the foreground (default when no subcommand is given)
nju-connect connect --background  # run EasyConnect in the background (macOS, Linux, and Windows)
nju-connect status                # inspect state, SOCKS5 endpoint, and traffic counters (--json for scripts)
nju-connect speedtest campus      # measure download/upload/ping against speed.nju.edu.cn
nju-connect disconnect            # stop an active background runtime
```

## Ecosystem & selective routing

Copy-pasteable configurations for routing specific workflows through `127.0.0.1:1081` live in **[`docs/ecosystem.md`](docs/ecosystem.md)**:

- **Browser & Academic Auto-PAC**: standalone `nju-campus.pac`, ZeroOmega / SwitchyOmega, and Firefox Containers covering `*.nju.edu.cn` and NJU Library databases (CNKI, IEEE Xplore, ACM, Springer, ScienceDirect, Web of Science, Nature).
- **Proxy & Mesh Coexistence**: `sing-box` outbound fragment ([`integrations/sing-box/campus.json`](integrations/sing-box/campus.json)) and `Clash.Meta / Mihomo` rule sets with gateway loop-prevention, alongside `Tailscale` and `Docker`.
- **Research & Dev Workflows**: `~/.ssh/config` `ProxyCommand` on macOS/Linux (`nc`) and Windows (`connect.exe`) for NJU Gulou/Xianlin GPU servers and VS Code Remote-SSH, `Zotero` full-text PDF retrieval, domain-scoped `git` proxy, `WSL2` <-> Windows sharing, and headless `systemd --user` / NAS Docker gateways.

## Updating

```sh
nju-connect update             # self-update (delegates to brew upgrade --cask when installed via Homebrew)
nju-connect update --check     # check for a newer release without installing
nju-connect update --auto off  # disable daily terminal update notice (on to re-enable)
nju-connect --version
```

## CLI setup & credential storage

`nju-connect setup` stores all state in `os.UserConfigDir()/nju-connect` (overridable with an absolute `NJU_CONNECT_CONFIG_DIR`): `config.toml` holds non-secret settings, while the VPN password (`credential`) and aTrust session (`atrust-client-data`) live in owner-only files (`0600` on Unix, owner-SID + protected user-only DACLs on Windows). `nju-connect` never uses the OS keyring and never accepts passwords in CLI flags or environment variables (see [`docs/cli-contract.md`](docs/cli-contract.md)).

```sh
nju-connect account                  # show saved account (opens an interactive menu on a terminal)
nju-connect account set-password     # replace only the saved password (supports --password-stdin)
nju-connect account set-username NEW # change account and clear saved aTrust session
nju-connect account forget --session # sign in to aTrust from scratch next time
```

Set `TERM=dumb` or `NJU_CONNECT_ACCESSIBLE=1` to force plain line prompts on terminals that cannot redraw forms in place. Use `nju-connect dry-run` to validate EasyConnect authentication without starting the dataplane.

## Protocol backends

`aTrust` is the default backend: it wraps the pinned AGPL-3.0 `mythologyli/zju-connect` core natively in Go with zero Docker/container overhead (manageable as a background user service on Linux via `systemd --user`; see [`docs/architecture.md`](docs/architecture.md)). Legacy `EasyConnect` support can be enabled at build time with `EASYCONNECT=1` (`-tags easyconnect`).

```sh
nju-connect backends --json                 # presentation-safe backend catalog
nju-connect setup --backend atrust --auth-type auth/psw
nju-connect logout                          # clear saved aTrust session state
make build EASYCONNECT=1                    # opt-in legacy EasyConnect build
```

While your machine stays awake, the aTrust tunnel stays connected without random drops; sleep disconnects by gateway design, and waking back up only takes a quick verification code.

## Campus speed test

`nju-connect speedtest` measures `speed.nju.edu.cn` over IPv4, probing the direct host route first and falling back to the active `nju-connect` loopback SOCKS5 listener when off-campus. Every result explicitly records the measured route (`direct` or `nju-connect`).

LibreSpeed runs as a separate LGPL executable (`librespeed-cli-nju-connect`), installed automatically by the Homebrew Cask or discovered via system paths / `NJU_CONNECT_LIBRESPEED_CLI`:

```sh
nju-connect speedtest campus --route auto --json
nju-connect speedtest component status --json
nju-connect speedtest last --json
```

<a id="releases"></a>
## Releases

Artifact naming, the Homebrew Cask, and `update` / `version` follow [appkit](https://github.com/soundadam/appkit). Pushing a `v*` tag triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which builds the universal macOS `.app` zip, Linux `.tar.gz` and `.deb` packages, and Windows `.zip` archives, bundles all linked third-party license texts into `third_party_licenses/`, renders Homebrew/Scoop/WinGet/AUR manifests and `SHA256SUMS`, publishes an immutable GitHub Release, and updates [`soundadam/homebrew-tap`](https://github.com/soundadam/homebrew-tap) on stable tags.

```sh
make check                   # fmt-check, test, test-race, vet, leak-check
make build-platforms         # cross-compile CLI and desktop UI across Linux, macOS, and Windows
make package VERSION=1.2.0   # build this platform's release artifacts into dist/
```

## Documentation & contributing

- [`docs/architecture.md`](docs/architecture.md) — system architecture, UI shell boundary, background handoff, and platform matrix.
- [`docs/cli-contract.md`](docs/cli-contract.md) — strong and weak CLI contracts, JSON schemas, stdin protocols, and exit codes.
- [`docs/ecosystem.md`](docs/ecosystem.md) — browser PAC, `sing-box`, `Mihomo`, SSH, VS Code, Zotero, WSL2, and NAS/Docker recipes.
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — development workflow, contract fixtures, and AGPL-3.0 license audit rules.

## Acknowledgements & license

The aTrust backend uses the client core from [mythologyli/zju-connect](https://github.com/mythologyli/zju-connect); the EasyConnect implementation was informed by [lyc8503/NJUConnect](https://github.com/lyc8503/NJUConnect). Thanks to the authors and contributors of both projects.

Released under **AGPL-3.0-or-later**; see [`LICENSE`](LICENSE) and [`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES). Not affiliated with Nanjing University or Sangfor Technologies.
