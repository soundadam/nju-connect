---
title: nju-connect
excerpt: 南京大学校园 VPN 原生客户端：寒暑假校外直连实验室超算与文献库，不改系统网络，只开一个本机 SOCKS5 端口。
weight: 20
presentation:
  category: 校园网络 / macOS · Windows · Linux
  command:
    - brew trust --tap soundadam/tap
    - brew install --cask soundadam/tap/nju-connect
registry:
  github: soundadam/nju-connect
  docs: https://github.com/soundadam/nju-connect#readme
release:
  version: "1.4.0"
  license: AGPL-3.0
modules:
  - type: promo
    description: 面向南大师生寒暑假与校外远程科研的轻量校园 VPN 客户端。连上校园网，系统网络照旧不动——只在本机回环开一个 SOCKS5 端口 `127.0.0.1:1081`，SSH、实验室超算、浏览器与文献库按需走校园网。
    line: "{title} {version} 以 {license}-or-later 开源，原生 Go 单二进制直连 aTrust 网关（按需可选 EasyConnect）。macOS 提供菜单栏应用，Windows 与 Linux 提供系统托盘与桌面控制面板，默认全中文界面，三端共用同一套命令行。"
    actions:
      - label: 安装说明
        url: "{docs}"
      - label: GitHub
        url: "https://github.com/{github}"

  - type: snapshot
    title: 为什么不用官方客户端或 Docker 套壳方案
    body: 官方 aTrust 客户端会安装系统级常驻服务并改写路由、DNS 与网络配置，卸载常留痕迹，也容易与本机代理、Tailscale、Docker 冲突；而常见的 Docker 封装方案需要额外跑虚拟化层与容器网络，重且慢。{title} 是 Go 原生直接封装，零容器开销、性能极强，只监听 `127.0.0.1:1081`，退出即零残留。电脑保持唤醒状态可长时间稳定不断联；受限于校方后端机制，休眠后会自动断开，唤醒后重新填一次验证码即可快速恢复。
    note: 专为寒暑假与校外远程连接实验室服务器、超算与图书馆文献库设计。与南京大学、深信服均无隶属关系。macOS 应用为 ad-hoc 签名，未经 Apple 公证。
    metrics:
      - value: SOCKS5
        label: "默认监听 `127.0.0.1:1081`"
      - value: "0"
        label: 路由改动、DNS 改动、虚拟化与系统常驻服务
      - value: "3"
        label: macOS、Windows 与 Linux 默认中文桌面及 CLI
      - value: "{version}"
        label: "当前版本 · {license}"

  - type: section
    title: 只有指定的流量走校园网
    lede: SSH、VS Code Remote-SSH、实验室 GPU 服务器、校内超算、Zotero 或浏览器需要访问校内资源与图书馆数据库时，指到 `127.0.0.1:1081` 即可；其余流量照旧直连，原有代理与组网工具不受影响。macOS 菜单栏面板实时显示连接状态与上下行流量，也能直接跑校园测速。

  - type: media
    image: menubar.svg
    alt: nju-connect macOS 菜单栏面板：校园 VPN 已连接，显示 SOCKS5 端点、校园测速结果与实时上下行流量
    caption: macOS 菜单栏面板：连接开关、SOCKS5 端点、`speed.nju.edu.cn` 校园测速与实时流量。

  - type: section
    title: Windows 与 Linux 桌面面板及本地分流
    lede: "`nju-connect-desktop` 在 Windows 与 Linux 上提供原生系统托盘与紧凑桌面控制面板，底部可一键复制含防回环规则的 `sing-box` / `Mihomo` 分流配置，「…」菜单可复制内置 `/proxy.pac` 自动分流链接（覆盖 `*.nju.edu.cn`、主流中外文文献库与 10 段南大校内 IPv4 网段，不触碰 Docker 网段）。"

  - type: media
    image: desktop.svg
    alt: Windows 与 Linux 上的 nju-connect-desktop 控制面板与系统托盘，以及 127.0.0.1:1081 到浏览器 PAC、sing-box、SSH 与 Zotero 的按需分流示意
    caption: Windows 与 Linux 桌面控制面板、系统托盘，以及 `127.0.0.1:1081` 的按需分流。

  - type: section
    title: 界面背后就是同一套命令行
    lede: "`nju-connect setup` 引导填好账号与密码；`nju-connect connect` 一键发起原生直连。脚本用 `nju-connect status --json` 读状态，用 `nju-connect speedtest campus` 测校园链路。除 Homebrew 外，Windows 可用 Scoop 与 WinGet 安装，Linux 提供 `.deb`、AUR、Nix Flake 与容器部署方式。"

  - type: media
    image: terminal.svg
    alt: 终端里的 nju-connect：status 显示已连接与流量计数，speedtest campus 输出校园测速结果
    caption: "`nju-connect status` 与 `nju-connect speedtest campus`。"

  - type: section
    title: 密码和会话只留在本机
    lede: 长期密码与 aTrust 会话存在配置目录的仅本人可读文件里（Unix 上为 `0600`，Windows 上为仅当前用户可访问的受保护 DACL），不进系统钥匙串，也不写入命令行参数、环境变量或日志；短信验证码只在当次登录使用。状态查询走私有本地控制通道，输出先脱敏再返回。
---
