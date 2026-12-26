# nju-connect

简体中文 · [English](README.en.md) · [项目主页](https://soundadam.com/projects/nju-connect/) · [Releases 下载](https://github.com/soundadam/nju-connect/releases) · [分流与工具接入指南](docs/ecosystem.md)

南京大学校园 VPN 的原生客户端：同时支持 **EasyConnect** 与 **aTrust** 两种网关，提供 **macOS 菜单栏应用**、**Windows 与 Linux 系统托盘及桌面控制面板**，以及三端共用的 **`nju-connect` 命令行**。

连接后只在本机回环地址上提供一个 SOCKS5 端口（默认 `127.0.0.1:1081`），不建虚拟网卡，不改系统路由表、DNS 或防火墙，不在后台留系统级常驻服务；长期密码与会话保存在本机配置目录内仅当前用户可读的文件里，不依赖系统钥匙串。

![macOS 菜单栏面板](site/img/menubar.svg)

![Windows 与 Linux 桌面控制面板及按需分流](site/img/desktop.svg)

![终端命令行状态与校园测速](site/img/terminal.svg)

## 为什么不用深信服官方客户端

| 维度 | 官方 EasyConnect / aTrust | `nju-connect` |
| --- | --- | --- |
| 网络影响 | 创建虚拟网卡并改写全局路由表与系统 DNS | 只监听本机回环 SOCKS5（默认 `127.0.0.1:1081`），0 路由与 DNS 改动 |
| 后台驻留 | 安装系统级常驻守护服务与浏览器辅助进程 | 普通用户态进程，断开即退出，无特权后台残留 |
| 代理与组网共存 | 易与 `sing-box`、`Mihomo`、`Tailscale`、`Docker`、`WSL2` 冲突 | 互不干扰；可直接作为 `sing-box` / `Mihomo` 的上游 SOCKS5 出站 |
| 网关支持 | EasyConnect 与 aTrust 需分别安装两套客户端 | 同一程序内切换 EasyConnect 与 aTrust，共用同一监听端口 |
| 桌面与无头支持 | 仅重型桌面客户端，不便在服务器或容器运行 | macOS 菜单栏、Windows/Linux 托盘面板、全功能 CLI、`systemd --user` 与 Docker |
| 凭据与审计 | 闭源二进制 | `AGPL-3.0-or-later` 开源；本机 `0600` / 受保护 DACL 文件，密码不进参数或日志 |

## 安装

### macOS（Apple Silicon & Intel）

使用 Homebrew 安装菜单栏应用 `nju-connect.app`、`nju-connect` 命令及校园测速组件：

```sh
brew trust --tap soundadam/tap
brew install --cask soundadam/tap/nju-connect
```

也可以从 [Releases](https://github.com/soundadam/nju-connect/releases/latest) 直接下载 `nju-connect-<版本>-macos-universal.zip`，把解压出的 `nju-connect.app` 拖入「应用程序」（命令行位于 `nju-connect.app/Contents/Helpers/nju-connect`）。

> [!NOTE]
> macOS 应用为 ad-hoc 签名、未经 Apple 公证。Homebrew 安装时会自动清理隔离属性；手动下载解压后首次打开若被 Gatekeeper 拦截，可在「系统设置 › 隐私与安全性」点「仍要打开」，或执行：
> ```sh
> xattr -dr com.apple.quarantine /Applications/nju-connect.app
> ```

### Windows（`x86_64` & `ARM64`）

Windows 版同时包含命令行 `nju-connect.exe` 与带系统托盘的桌面控制面板 `nju-connect-desktop.exe`（内置校内与文献库自动分流 PAC）：

- **Scoop**（自动配置命令与开始菜单快捷方式）：
  ```powershell
  scoop install https://github.com/soundadam/nju-connect/releases/latest/download/nju-connect.scoop.json
  ```
- **WinGet**：
  ```powershell
  winget install soundadam.nju-connect
  ```
- **便携压缩包**：从 [Releases](https://github.com/soundadam/nju-connect/releases/latest) 下载 `nju-connect-<版本>-windows-<x86_64|aarch64>.zip` 解压即可。Windows 可执行文件未购买商业代码签名，首次运行若弹出 SmartScreen 提示，点「更多信息 › 仍要运行」。

### Linux（`x86_64` & `aarch64`）

Linux 版同时包含 `nju-connect`、`nju-connect-desktop`（D-Bus `StatusNotifierItem` 托盘与桌面控制面板）、桌面启动器图标以及 `systemd --user` 服务单元：

- **Debian / Ubuntu / WSL2（`.deb` 包）**：
  从 [Releases](https://github.com/soundadam/nju-connect/releases/latest) 下载对应架构的 `.deb`：
  ```sh
  sudo apt install ./nju-connect_<版本>_amd64.deb   # ARM64 为 arm64.deb
  ```
- **Arch Linux（AUR）**：
  使用 `yay` / `paru` 安装 `nju-connect-bin`，或使用仓库 [`packaging/aur/PKGBUILD`](packaging/aur/PKGBUILD) 构建。
- **Homebrew on Linux**：
  ```sh
  brew trust --tap soundadam/tap
  brew install --cask soundadam/tap/nju-connect
  ```
- **Nix / NixOS / Home Manager**：
  ```sh
  nix run github:soundadam/nju-connect -- --help
  ```
  [`flake.nix`](flake.nix) 同时导出 `nixosModules.default` 与 `homeManagerModules.default`（`services.nju-connect.enable = true;`）。
- **便携归档**：从 [Releases](https://github.com/soundadam/nju-connect/releases/latest) 下载 `nju-connect-<版本>-linux-<x86_64|aarch64>.tar.gz`。
- **Docker / Homelab / NAS（群晖 / TrueNAS / Unraid）**：
  ```sh
  docker compose run --rm nju-connect setup
  docker compose up -d
  ```
  数据卷 `0700` 权限与局域网/Tailscale 转发说明见 [`compose.yaml`](compose.yaml) 与 [`docs/ecosystem.md`](docs/ecosystem.md#35-linux-服务器homelab-与-nas-容器网关群晖--truenas--unraid)。

### 从源码构建

```sh
go build -o bin/nju-connect ./cmd/nju-connect
CGO_ENABLED=0 go build -o bin/nju-connect-desktop ./cmd/nju-connect-desktop
```

## 快速上手

### 图形界面

- **macOS**：启动 `nju-connect.app`，点击菜单栏盾牌图标即可填写账号、切换 `EasyConnect` / `aTrust`、查看实时上下行流量或运行 `speed.nju.edu.cn` 校园测速。
- **Windows / Linux**：启动 `nju-connect-desktop`（托盘常驻，左键打开控制面板，右键快捷连接/断开/复制 `127.0.0.1:1081`），可在面板「生态接入」卡片一键复制 `/proxy.pac` 自动分流链接、`sing-box`、`Mihomo` 或 `SSH` 配置。

### 命令行

```sh
nju-connect setup                 # 引导式配置网关后端、账号与密码
nju-connect connect               # 在前台发起连接（不带子命令等同于 connect）
nju-connect connect --background  # EasyConnect 后端转入后台运行（macOS / Linux / Windows 均支持）
nju-connect status                # 查看连接状态、SOCKS5 监听地址与流量计数（--json 供脚本读取）
nju-connect speedtest campus      # 测试到 speed.nju.edu.cn 的上下行带宽与延迟
nju-connect disconnect            # 停止正在运行的后台连接
```

## 常用软件与科研场景接入

把流量按需指到 `127.0.0.1:1081` 的完整可复制配置集中在 **[`docs/ecosystem.md`](docs/ecosystem.md)**：

- **[浏览器与文献库自动分流](docs/ecosystem.md#1-浏览器与文献库自动分流)**：独立 `nju-campus.pac`、ZeroOmega / SwitchyOmega、Firefox 容器配置，自动分流 `*.nju.edu.cn` 与知网、IEEE、ACM、Springer、ScienceDirect、Web of Science、Nature 等数据库。
- **[`sing-box` 与 `Clash.Meta / Mihomo` 共存](docs/ecosystem.md#2-代理与组网软件共存)**：在保留 TUN / 全局代理与 `Tailscale` / `Docker` 的前提下把校园网段导向 `:1081`（含网关直连防环路规则与 [`integrations/sing-box/campus.json`](integrations/sing-box/campus.json)）。
- **[SSH 与 VS Code Remote-SSH 直连课题组 GPU 服务器](docs/ecosystem.md#31-ssh-直连鼓楼仙林课题组-gpu-服务器与-escience-超算含-vs-code-remote-ssh)**：macOS / Linux `nc` 与 Windows `connect.exe` 的 `~/.ssh/config` 模板。
- **[Zotero 全文抓取、校内 GitLab、WSL2 与 NAS 容器网关](docs/ecosystem.md#32-zotero-校外抓取论文全文-pdf)**：校外自动拉取已订阅 PDF、按域名限定 `git` 代理、Windows 11 与 WSL2 共享连接，以及 `systemd --user` / Docker 常驻部署。

## 更新

```sh
nju-connect update             # 更新到最新版
nju-connect update --check     # 只检查是否有新版
nju-connect update --auto off  # 关闭终端里的每日更新提示（on 重新开启）
nju-connect --version
```

Homebrew 安装的由 `brew upgrade --cask` 接管；直接下载的二进制或 `.app` 会原地替换自身。终端运行结束时若已知有新版本，每天至多在 `stderr` 提示一行（详见 [appkit](https://github.com/soundadam/appkit#更新)）。

---

## 命令行与配置细节

`nju-connect setup` 将所有状态保存在同一目录 `os.UserConfigDir()/nju-connect`（可通过绝对路径环境变量 `NJU_CONNECT_CONFIG_DIR` 覆盖隔离）：`config.toml` 存放非敏感设置，长期 VPN 密码（`credential`）与 aTrust 会话（`atrust-client-data`）各自存放在仅当前用户可访问的文件中（Unix 为 `0600`，Windows 校验 Owner SID 并施加仅当前用户受保护 DACL）。完整命令行契约见 [`docs/cli-contract.md`](docs/cli-contract.md)。

当网关拒绝已保存的账号或密码时，终端下的 `connect` 会提示重新输入并保存；非终端模式下立即退出并在 `stderr` 输出 `credential_rejected:`。不发起连接直接修改账号或清理凭据：

```sh
nju-connect account                  # 查看当前账号（终端下打开交互菜单）
nju-connect account set-password     # 仅更换保存的密码（脚本可加 --password-stdin）
nju-connect account set-username NEW # 更换账号并清除旧 aTrust 会话
nju-connect account forget --session # 下次重新完整登录 aTrust
```

在不支持光标重绘的终端里，设置 `TERM=dumb` 或 `NJU_CONNECT_ACCESSIBLE=1` 可退回纯文本行提示。`nju-connect dry-run` 可在不启动数据面的情况下验证 EasyConnect 鉴权握手。

## 双协议后端

默认后端为 `EasyConnect`；`aTrust` 后端封装了固定版本的 `mythologyli/zju-connect` 客户端核心并在前台维持会话（在 Linux 上可通过 `systemd --user` 托管后台常驻，架构细节见 [`docs/architecture.md`](docs/architecture.md)）：

```sh
nju-connect backends --json                 # 查看支持的网关后端目录
nju-connect configure --backend atrust      # 切换后端（仅在未连接时允许修改）
nju-connect setup --backend atrust --auth-type auth/psw
nju-connect logout                          # 清除已保存的 aTrust 会话状态
```

## 校园测速 (`speed.nju.edu.cn`)

`nju-connect speedtest` 仅针对南大校内 IPv4 测速站 `speed.nju.edu.cn` 测速：先探测宿主机直连路径，不可达时自动回退到当前运行中的 `nju-connect` 回环 SOCKS5 端口，并在输出中明确标注实际所走路径（`direct` 或 `nju-connect`）。

测速依赖独立的 LGPL 第三方可执行文件 `librespeed-cli-nju-connect`（`nju-connect` 不内嵌也不在运行时私自下载它）。Homebrew Cask 会自动安装 `soundadam/tap/librespeed-cli-nju-connect`；其他平台将其放入系统目录、与 `nju-connect` 同级目录，或通过 `NJU_CONNECT_LIBRESPEED_CLI` 指定绝对路径即可：

```sh
nju-connect speedtest campus --route auto --json
nju-connect speedtest component status --json
nju-connect speedtest last --json
```

<a id="releases"></a>
## 发布与构建 (Releases)

发布产物命名、Homebrew Cask 与 `update` / `version` 行为遵循 [appkit](https://github.com/soundadam/appkit)。推送 `v*` 标签会触发 [`.github/workflows/release.yml`](.github/workflows/release.yml)：

1. `scripts/package.sh` 在 macOS 上构建通用架构 `nju-connect.app`，在 Linux 上交叉编译 Linux（`.tar.gz` 与 `scripts/build-deb.sh` 生成的 `.deb`）及 Windows（`.zip`）的 CLI 与桌面控制面板，并收集全部链接模块的许可证文本到 `third_party_licenses/`；
2. `scripts/render-manifests.sh` 生成 `SHA256SUMS` 并渲染 Homebrew、Scoop、WinGet 与 AUR 清单；
3. 创建不可变 GitHub Release，非预发布标签自动推送更新到 [`soundadam/homebrew-tap`](https://github.com/soundadam/homebrew-tap)。

```sh
make check                   # 格式、单测、race、vet 与 goroutine 泄漏检查
make build-platforms         # 交叉编译全平台 CLI 与桌面面板
make package VERSION=1.2.0   # 在当前平台打包发布产物到 dist/
```

## 项目主页与开发说明

- **项目主页源码**：[`site/`](site/) 作为 Hugo module 被 `soundadam.com` 导入并渲染为 <https://soundadam.com/projects/nju-connect/>（英文页为 `/en/projects/nju-connect/`）。
- **macOS 本地联调**：`make macos-dev` 编译 CLI、菜单栏应用与 OAuth 辅助进程并运行；`make macos-preview` 打开模拟状态预览窗口（见 [`macos/README.md`](macos/README.md)）。
- **贡献说明**：见 [`CONTRIBUTING.md`](CONTRIBUTING.md)；架构与平台对照表见 [`docs/architecture.md`](docs/architecture.md)。

## 致谢与许可

aTrust 协议部分使用了 [mythologyli/zju-connect](https://github.com/mythologyli/zju-connect) 的客户端核心；EasyConnect 部分参考了 [lyc8503/NJUConnect](https://github.com/lyc8503/NJUConnect) 的实现。感谢两个项目的作者与贡献者。

本项目以 **AGPL-3.0-or-later**（GNU AGPL 第 3 版或任何更新版本）发布，第三方依赖许可索引见 [`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES)。本项目与南京大学、深信服科技均无隶属关系。
