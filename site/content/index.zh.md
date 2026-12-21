---
title: nju-connect
excerpt: 南京大学校园 VPN 客户端：不动系统路由，只在本机开一个 SOCKS5 端口。
weight: 20
presentation:
  category: 校园网络 / CLI + macOS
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
    description: 连上南大校园 VPN，系统网络照旧不动。连接后只在本机开一个 SOCKS5 端口 `127.0.0.1:1081`，哪个应用要走校园网，就把哪个应用指过去。
    line: "{title} {version} 以 {license}-or-later 开源，支持 EasyConnect 与 aTrust 两种网关。macOS 提供菜单栏应用与命令行，Linux 与 Windows 提供命令行。"
    actions:
      - label: 安装说明
        url: "{docs}"
      - label: GitHub
        url: "https://github.com/{github}"

  - type: snapshot
    title: 为什么不用官方客户端
    body: 深信服官方的 EasyConnect 与 aTrust 客户端连上后会接管整机网络，改写路由表与 DNS，在后台留常驻服务，容易撞上本机代理、Tailscale 和 Docker 网络。{title} 只在回环地址上开一个 SOCKS5 端口，路由、DNS、防火墙都不碰，进程一退就干净。
    note: 与南京大学、深信服均无隶属关系。macOS 应用为 ad-hoc 签名，未经 Apple 公证。
    metrics:
      - value: SOCKS5
        label: "默认监听 `127.0.0.1:1081`"
      - value: "0"
        label: 路由改动、DNS 改动与常驻服务
      - value: "2"
        label: EasyConnect 与 aTrust 两种网关
      - value: "{version}"
        label: "当前版本 · {license}"

  - type: section
    title: 只有指定的流量走校园网
    lede: 浏览器、终端或下载工具需要访问图书馆数据库与校内服务时，指到 `127.0.0.1:1081` 即可；其余流量照旧直连，原有代理与组网工具不受影响。菜单栏面板实时显示连接状态与最近 30 秒上下行流量，也能直接跑校园测速。

  - type: media
    image: menubar.svg
    alt: nju-connect macOS 菜单栏面板：校园 VPN 已连接，显示 SOCKS5 端点、校园测速结果与最近 30 秒上下行流量
    caption: 菜单栏面板：连接开关、SOCKS5 端点、`speed.nju.edu.cn` 校园测速与实时流量。

  - type: section
    title: 菜单栏背后就是命令行
    lede: "`nju-connect setup` 引导填好网关、账号与密码；`nju-connect connect` 发起连接，EasyConnect 后端可加 `--background` 转入后台。脚本用 `nju-connect status --json` 读状态，用 `nju-connect speedtest campus` 测校园链路。macOS 菜单栏应用直接调用这同一套命令行，不另写协议逻辑。"

  - type: media
    image: terminal.svg
    alt: 终端里的 nju-connect：status 显示已连接与流量计数，speedtest campus 输出校园测速结果
    caption: "`nju-connect status` 与 `nju-connect speedtest campus`。"

  - type: section
    title: 密码和会话只留在本机
    lede: 长期密码与 aTrust 会话存在配置目录的 0600 文件里，仅当前用户可读，不进系统钥匙串，也不写入命令行参数、环境变量或日志；短信验证码只在当次登录使用。状态查询走私有本地 socket，输出先脱敏再返回。
---
