---
title: nju-connect
excerpt: A Nanjing University campus VPN client that leaves system routing alone and opens one local SOCKS5 port.
weight: 20
presentation:
  category: Campus network / CLI + macOS
  command:
    - brew trust --tap soundadam/tap
    - brew install --cask soundadam/tap/nju-connect
registry:
  github: soundadam/nju-connect
  docs: https://github.com/soundadam/nju-connect#readme
release:
  version: "1.2.0"
  license: AGPL-3.0
modules:
  - type: promo
    description: >-
      Connect to the NJU campus VPN without altering system networking. A running session exposes one local SOCKS5 port at `127.0.0.1:1081`; point only the apps that need campus access at it.
    line: >-
      {title} {version} is open source under {license}-or-later and supports EasyConnect and aTrust gateways. macOS ships a menu bar app and CLI; Linux and Windows ship the CLI.
    actions:
      - label: Install guide (Chinese)
        url: "{docs}"
      - label: GitHub
        url: "https://github.com/{github}"

  - type: snapshot
    title: Why not the official client
    body: >-
      Sangfor's EasyConnect and aTrust clients take over the host network on connect: they rewrite routes and DNS and install background services, colliding with local proxies, Tailscale, and Docker networks. {title} opens a single loopback SOCKS5 port instead. Routes, DNS, and firewall rules stay untouched, and nothing lingers after exit.
    note: >-
      Not affiliated with Nanjing University or Sangfor. The macOS app is ad-hoc signed and not notarized by Apple.
    metrics:
      - value: SOCKS5
        label: "Default listener `127.0.0.1:1081`"
      - value: "0"
        label: Route changes, DNS edits, or background services
      - value: "2"
        label: EasyConnect and aTrust gateways
      - value: "{version}"
        label: "Current release · {license}"

  - type: section
    title: Route only what belongs on campus
    lede: >-
      Point a browser, terminal, or downloader at `127.0.0.1:1081` for library databases and internal services. Everything else goes direct, leaving existing proxies and overlay networks intact. The menu bar panel displays connection state, the last 30 seconds of throughput, and campus speed tests.

  - type: media
    image: menubar.svg
    alt: The nju-connect macOS menu bar panel, connected, showing the SOCKS5 endpoint, a campus speed test result and the last 30 seconds of traffic
    caption: "Menu bar panel: connect toggle, SOCKS5 endpoint, `speed.nju.edu.cn` speed test, and live traffic."

  - type: section
    title: The menu bar drives the CLI
    lede: >-
      `nju-connect setup` configures gateway, account, and password; `nju-connect connect` starts the tunnel, with `--background` available on EasyConnect. Scripts query state with `nju-connect status --json` and test the campus path with `nju-connect speedtest campus`. The macOS menu bar app shells out to this same binary rather than duplicating protocol code.

  - type: media
    image: terminal.svg
    alt: nju-connect in a terminal, with status showing a connection and traffic counters and speedtest campus printing a campus speed test result
    caption: "`nju-connect status` and `nju-connect speedtest campus`."

  - type: section
    title: Credentials stay local
    lede: >-
      Long-lived passwords and aTrust sessions are stored in owner-only 0600 files under the config directory rather than the OS keyring, never in CLI flags, environment variables, or logs. SMS codes are used once and discarded. Status queries travel over a private local socket and redact output before returning.
---
