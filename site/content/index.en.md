---
title: nju-connect
excerpt: A Nanjing University campus VPN client that leaves system routing alone and opens one local SOCKS5 port.
weight: 20
presentation:
  category: Campus network / macOS · Windows · Linux
  command:
    - brew trust --tap soundadam/tap
    - brew install --cask soundadam/tap/nju-connect
registry:
  github: soundadam/nju-connect
  docs: https://github.com/soundadam/nju-connect/blob/main/README.en.md
release:
  version: "1.4.0"
  license: AGPL-3.0
modules:
  - type: promo
    description: >-
      A lightweight native NJU campus VPN client built for off-campus research, lab GPU servers, HPC clusters, and library databases. It leaves system networking untouched and exposes a single local SOCKS5 port at `127.0.0.1:1081`.
    line: >-
      {title} {version} is open source under {license}-or-later and wraps the aTrust gateway natively in Go (with optional EasyConnect via `-tags easyconnect`). macOS ships a menu bar app, Windows and Linux ship a system tray and desktop control panel, and all three platforms share one CLI.
    actions:
      - label: Install guide
        url: "{docs}"
      - label: GitHub
        url: "https://github.com/{github}"

  - type: snapshot
    title: Why not the official client or Docker wrappers
    body: >-
      Sangfor's official aTrust client installs persistent system services and alters host routes, DNS, and network settings, colliding with local proxies, Tailscale, and Docker; container-wrapped alternatives still haul a full Docker virtualization layer and closed-source binary. {title} is a native Go binary with zero container overhead and strong throughput—exposing only `127.0.0.1:1081`. While your machine stays awake the tunnel stays up without random drops; sleep disconnects by gateway design, and waking back up only takes a quick verification code.
    note: >-
      Not affiliated with Nanjing University or Sangfor. The macOS app is ad-hoc signed and not notarized by Apple.
    metrics:
      - value: SOCKS5
        label: "Default listener `127.0.0.1:1081`"
      - value: "0"
        label: Route changes, DNS edits, or system daemons
      - value: "3"
        label: macOS, Windows, and Linux desktop & CLI
      - value: "{version}"
        label: "Current release · {license}"

  - type: section
    title: Route only what belongs on campus
    lede: >-
      Point a browser, reference manager, SSH client, or proxy router at `127.0.0.1:1081` for library databases and internal servers. Everything else goes direct, leaving existing proxies and overlay networks intact. The macOS menu bar panel displays connection state, the last 30 seconds of throughput, and campus speed tests.

  - type: media
    image: menubar.svg
    alt: The nju-connect macOS menu bar panel, connected, showing the SOCKS5 endpoint, a campus speed test result and the last 30 seconds of traffic
    caption: "macOS menu bar panel: connect toggle, SOCKS5 endpoint, `speed.nju.edu.cn` speed test, and live traffic."

  - type: section
    title: Desktop control panel and local routing on Windows and Linux
    lede: >-
      `nju-connect-desktop` provides a native system tray and desktop control panel on Windows and Linux. It serves a campus academic PAC file covering `*.nju.edu.cn`, CNKI, IEEE, ACM, Springer, ScienceDirect, and NJU IPv4 blocks, alongside ready-to-copy routing snippets for `sing-box`, `Mihomo`, `SSH ProxyCommand`, and Zotero.

  - type: media
    image: desktop.svg
    alt: nju-connect-desktop control panel and system tray on Windows and Linux, routing 127.0.0.1:1081 selectively to browser PAC, sing-box, SSH, and Zotero
    caption: "Windows and Linux desktop control panel, system tray, and selective routing from `127.0.0.1:1081`."

  - type: section
    title: Every UI shell drives the same CLI
    lede: >-
      `nju-connect setup` configures gateway, account, and password; `nju-connect connect` starts the tunnel, with `--background` available on macOS, Linux, and Windows for EasyConnect. Scripts query state with `nju-connect status --json` and test the campus path with `nju-connect speedtest campus`. Packages are available for Homebrew, Scoop, WinGet, `.deb`, AUR, Nix Flake, and Docker.

  - type: media
    image: terminal.svg
    alt: nju-connect in a terminal, with status showing a connection and traffic counters and speedtest campus printing a campus speed test result
    caption: "`nju-connect status` and `nju-connect speedtest campus`."

  - type: section
    title: Credentials stay local
    lede: >-
      Long-lived passwords and aTrust sessions are stored in owner-only files under the config directory (`0600` on Unix, protected user-only DACLs on Windows) rather than the OS keyring, never in CLI flags, environment variables, or logs. SMS codes are used once and discarded. Status queries travel over a private local control endpoint and redact output before returning.
---
