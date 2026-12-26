# 推广与发布资料包 (Outreach & Distribution Kit)

本文档整理了 `nju-connect` 的仓库元信息、面向南大师生与技术社区的发布文案，以及主流包管理器索引的提交流程清单。所有文案保持克制、准确的技术说明口吻，按实际发布版本替换 `<版本>` 后即可使用。

---

## 1. GitHub 仓库元信息建议 (Repository About & Topics)

- **Description (英文主描述，简明易检索)**：
  `Native Nanjing University campus VPN client (EasyConnect & aTrust) — local SOCKS5 proxy without altering system routes or DNS, for macOS, Windows & Linux.`
- **Description (中英双语备选)**：
  `南京大学校园 VPN 原生客户端（EasyConnect & aTrust）：只开本机 SOCKS5 端口，不改系统路由与 DNS · macOS / Windows / Linux`
- **Website**：
  `https://soundadam.com/projects/nju-connect/`
- **Topics**：
  `nju` `nanjing-university` `vpn` `socks5` `proxy` `easyconnect` `atrust` `campus-network` `golang` `swiftui` `macos` `windows` `linux` `sing-box` `mihomo`

---

## 2. 南大校内渠道分享文案（百合 BBS / 课题组群 / 树洞 / 小红书）

### 2.1 南大小百合 BBS / 校内技术论坛帖

**标题**：开源了一个不改系统路由的南大校园 VPN 客户端 `nju-connect`（macOS / Windows / Linux，支持 EasyConnect 与 aTrust）

**正文**：

校外连课题组服务器和查图书馆数据库时，深信服官方的 EasyConnect 和 aTrust 客户端有两个长期困扰：
一是连上之后会接管整机路由表和系统 DNS，经常把本机正在跑的代理、`Tailscale`、`Docker` 或 `WSL2` 网络冲掉；二是会在系统后台装常驻服务。

因此写了一个开源的南大校园 VPN 客户端 **`nju-connect`**：
- GitHub：<https://github.com/soundadam/nju-connect>
- 项目主页：<https://soundadam.com/projects/nju-connect/>

**主要特点**：
1. **不动系统路由与 DNS**：连接后只在本机监听一个 SOCKS5 端口（默认 `127.0.0.1:1081`），不建虚拟网卡、不装系统服务，退出即干净。
2. **双网关支持**：同一个程序同时支持南大 `EasyConnect` 与 `aTrust` 两种网关，密码与会话只存在本机仅当前用户可读的配置目录里。
3. **三端图形界面 + 命令行**：
   - **macOS**：原生菜单栏应用（含实时上下行流量曲线与 `speed.nju.edu.cn` 校园测速）+ CLI，支持 Homebrew 一行安装；
   - **Windows & Linux**：无 CGO 依赖的系统托盘与桌面控制面板（`nju-connect-desktop`）+ CLI，内置南大校内与知网/IEEE/ACM/Springer/ScienceDirect 等文献库自动分流 PAC，支持 Scoop、WinGet、`.deb`、AUR、Nix Flake 与 Docker。
4. **按需分流接入**：仓库里的 [`docs/ecosystem.md`](https://github.com/soundadam/nju-connect/blob/main/docs/ecosystem.md) 整理了现成可复制的配置：
   - 浏览器 PAC / ZeroOmega 查文献（不影响其他网页访问）；
   - `sing-box` 与 `Clash.Meta / Mihomo` 分流出站共存（含防环路规则）；
   - `~/.ssh/config` `ProxyCommand` 直连鼓楼/仙林课题组 GPU 服务器与 VS Code Remote-SSH；
   - Zotero 校外自动抓取已订阅 PDF 全文。

代码以 AGPL-3.0-or-later 开源（aTrust 核心基于 `mythologyli/zju-connect`，EasyConnect 参考了 `lyc8503/NJUConnect`）。欢迎试用和提 Issue 补充校内文献域名或使用反馈。

---

### 2.2 课题组微信群 / QQ 群简短转发版

> 分享一个咱们学校好用的开源校园 VPN 客户端 `nju-connect`（支持 macOS / Windows / Linux，EasyConnect 和 aTrust 都能连）：
> <https://github.com/soundadam/nju-connect>
>
> 和官方深信服客户端最大的区别是**不改系统路由和 DNS、不装后台服务**，连上后只在本机开一个 `127.0.0.1:1081` 的 SOCKS5 端口：
> - VS Code Remote-SSH / 终端连组里 GPU 服务器：在 `.ssh/config` 加一行 `ProxyCommand` 就能直连；
> - 浏览器查知网 / IEEE / ACM / Springer / Nature 或 Zotero 抓全文 PDF：用自带的 PAC 自动分流，只有校内和文献网走校园网，不会把梯子、Docker 或 WSL 搞断。
>
> macOS 可用 `brew install --cask soundadam/tap/nju-connect` 装菜单栏版，Windows（Scoop / WinGet / Zip）和 Linux（`.deb` / AUR / Docker）也都有带系统托盘的桌面版。

---

### 2.3 树洞 / 小红书 图文简版

**标题**：南大校外查文献/连组里服务器，不用再装官方 EasyConnect 了

每次校外下知网、IEEE 论文或者连实验室 GPU 服务器，一开官方 EasyConnect / aTrust，整台电脑的路由和 DNS 都被改掉，梯子、Docker、WSL 全断，关掉之后后台还有残留进程。

做了一个开源替代客户端 **`nju-connect`**（GitHub 搜 `soundadam/nju-connect`），macOS、Windows、Linux 都能用：
- 连上后只在本机开一个 `127.0.0.1:1081` 端口，**0 路由改动、0 DNS 改动、0 系统后台服务**
- 同时支持南大 EasyConnect 和 aTrust 两种登录
- macOS 有原生菜单栏小面板，Windows 和 Linux 有系统托盘 + 桌面控制面板
- 自带校内和知网 / IEEE / ACM / Springer / ScienceDirect / Nature 自动分流规则：查文献和连校内走校园网，其他网页和软件完全不受影响
- 附了 VS Code Remote-SSH 连校内服务器、Zotero 自动下全文 PDF、`sing-box` / `Mihomo` 共存的现成配置

配图建议：直接使用仓库内的 `site/img/menubar.svg`、`site/img/desktop.svg` 与 `site/img/terminal.svg` 渲染图。

---

## 3. 开发者社区发布文案（Linux.do / V2EX / GitHub Release）

### 3.1 V2EX (`[分享创造]`) / Linux.do 技术帖

**标题**：`nju-connect`：把深信服 EasyConnect / aTrust 收进本机 `127.0.0.1:1081` 的跨平台校园 VPN 客户端（Go + SwiftUI，三端 GUI 与全包管理器支持）

**正文**：

高校和不少机构用的深信服 EasyConnect / aTrust 官方客户端，默认会装系统级后台服务并改写路由表与 DNS，对于同时开着 `sing-box` / `Mihomo` TUN、`Tailscale`、`Docker` 或 `WSL2` 的开发机非常不友好。

**`nju-connect`**（<https://github.com/soundadam/nju-connect>）是面向南京大学校园网写的开源客户端（架构上把网关协议与 UI 壳彻底解耦，其他用同类网关的场景也可参考代码结构）：

**工程设计与取舍**：
1. **纯用户态网络栈 + 单一回环出口**：EasyConnect 后端在进程内通过 `gVisor` 用户态网络栈终结 L3 流量，aTrust 后端封装 `zju-connect` 核心；对外统一只暴露数值回环地址上的 SOCKS5 监听（默认 `127.0.0.1:1081`），不碰内核 TUN、路由表和系统 DNS。
2. **单一 Go CLI 核心 + 双端零协议薄壳 UI**：
   - 所有配置、凭据存储、鉴权握手、后台守护与测速全部由 `cmd/nju-connect` 持有，对外由一份带 golden fixture 校验的强契约（[`docs/cli-contract.md`](https://github.com/soundadam/nju-connect/blob/main/docs/cli-contract.md)）固定 JSON / NDJSON / 退出码行为；
   - macOS 端是原生 SwiftUI `MenuBarExtra` 应用；
   - Windows 与 Linux 端是 `CGO_ENABLED=0` 的单文件 `nju-connect-desktop`（Windows 纯 Go Win32 `Shell_NotifyIconW` 托盘，Linux 纯 Go D-Bus `StatusNotifierItem` 托盘 + 本地随机令牌鉴权控制面板），内置校内学术文献 PAC 服务与 `sing-box` / `Mihomo` / `SSH` 配置生成。
3. **跨平台后台运行与本地权限隔离**：
   - 不依赖各平台行为不一的系统钥匙串，统一使用配置目录内的仅所有者可读文件（Unix `0700`/`0600`，Windows 校验 Owner SID 并施加受保护的仅当前用户 DACL）；
   - 后台运行时（`connect --background`）在 Unix 上通过继承管道 fd 3/4 传递内存态会话令牌，在 Windows 上通过匿名管道与受保护的本地随机 Bearer Token 控制通道通信，密码和令牌全程不进 `argv`、环境变量或日志。
4. **分发覆盖**：Homebrew（macOS & Linux）、Scoop、WinGet、Debian/Ubuntu `.deb`、Arch AUR、Nix Flake（含 NixOS / Home Manager 模块）以及非 root 多阶段 Docker Compose（适配 NAS / Homelab 网关）。

项目主页：<https://soundadam.com/projects/nju-connect/>
源码与文档：<https://github.com/soundadam/nju-connect>（AGPL-3.0-or-later）

---

### 3.2 GitHub Release Notes 模板

```markdown
## Highlights

- **Full macOS, Windows & Linux desktop and runtime support**:
  - **macOS**: Universal `nju-connect.app` menu-bar panel + bundled CLI (`brew install --cask soundadam/tap/nju-connect`).
  - **Windows (`x86_64` & `arm64`)**: Detached background runtime, owner-only loopback control, and `nju-connect-desktop.exe` Win32 system tray + control panel (Scoop, WinGet, or `.zip`).
  - **Linux (`x86_64` & `aarch64`)**: `nju-connect-desktop` StatusNotifierItem tray + control panel, `.deb` packages, AUR `PKGBUILD`, Nix Flake (`homeManagerModules` & `nixosModules`), Homebrew, and non-root Docker Compose stack.
- **Built-in Campus Routing & Ecosystem Cookbook**:
  - Built-in `/proxy.pac` academic domain routing (`*.nju.edu.cn`, CNKI, IEEE, ACM, Springer, ScienceDirect, Web of Science, Nature) and copy-paste recipes for `sing-box`, `Mihomo`, `SSH ProxyCommand` / VS Code Remote-SSH, `Zotero`, `WSL2`, and NAS gateways in [`docs/ecosystem.md`](https://github.com/soundadam/nju-connect/blob/main/docs/ecosystem.md).

## Checksums

See the attached `SHA256SUMS` file for SHA-256 digests of all release archives and `.deb` packages.
```

---

## 4. 上游包管理器与导航索引提交清单

每次正式发版后，`release.yml` 会自动将渲染好版本号与 SHA-256 的清单打包在 Actions 的 `package-manifests` 产物中（本地也可运行 `scripts/render-manifests.sh <version> dist manifests` 生成）。

### 4.1 `microsoft/winget-pkgs` (WinGet)

1. 从 `manifests/winget/` 取出渲染好的 4 个清单文件：
   - `soundadam.nju-connect.yaml`
   - `soundadam.nju-connect.installer.yaml`
   - `soundadam.nju-connect.locale.en-US.yaml`
   - `soundadam.nju-connect.locale.zh-CN.yaml`
2. 在 Windows 上做本地校验与沙盒安装测试：
   ```powershell
   winget validate --manifest .\manifests\winget\
   winget install --manifest .\manifests\winget\
   ```
3. 放入 `microsoft/winget-pkgs` 仓库路径：
   `manifests/s/soundadam/nju-connect/<version>/` 并提交 PR（后续版本可直接用 `wingetcreate update soundadam.nju-connect --version <version> --urls ... --submit`）。

### 4.2 Scoop (`ScoopInstaller/Extras` 或自建 Bucket)

- Release 产物已直接附带渲染好的 `nju-connect.scoop.json`，用户无需等待上游审核即可直接执行：
  ```powershell
  scoop install https://github.com/soundadam/nju-connect/releases/latest/download/nju-connect.scoop.json
  ```
- 提交至 `ScoopInstaller/Extras`（包含 GUI 快捷方式的开源桌面工具属于 `Extras` bucket）：
  1. 复制 `manifests/scoop/nju-connect.json` 至 `bucket/nju-connect.json`；
  2. 运行 Scoop 官方校验：`./bin/checkver.ps1 nju-connect -u` 与 `./bin/formatjson.ps1 nju-connect`；
  3. 提交 PR 至 `ScoopInstaller/Extras`。

### 4.3 Arch Linux AUR (`nju-connect-bin`)

1. 克隆 AUR 仓库：`git clone ssh://aur@aur.archlinux.org/nju-connect-bin.git`
2. 复制 `manifests/aur/PKGBUILD` 至仓库根目录；
3. 在 Arch Linux 环境下生成 `.SRCINFO` 并验证构建：
   ```sh
   makepkg --printsrcinfo > .SRCINFO
   makepkg -si
   ```
4. 提交 `PKGBUILD` 与 `.SRCINFO` 并推送到 `aur.archlinux.org`。

### 4.4 `Awesome-NJU` 及校内开源资料索引

可向校内常用开源仓库索引提交如下条目：

```markdown
- [nju-connect](https://github.com/soundadam/nju-connect) - 南京大学校园 VPN 原生客户端（支持 EasyConnect 与 aTrust），连接后只在本机提供 SOCKS5 代理而不修改系统路由与 DNS，覆盖 macOS 菜单栏应用及 Windows / Linux 系统托盘与命令行。
```
