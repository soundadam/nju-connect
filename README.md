# nju-connect

简体中文 · [English](README.en.md) · [项目主页](https://soundadam.com/projects/nju-connect/) · [Releases 下载](https://github.com/soundadam/nju-connect/releases) · [分流与工具接入指南](docs/ecosystem.md)

南京大学校园 VPN 的原生客户端（默认基于 **aTrust** 网关，按需支持 **EasyConnect**）：专为南大师生在**寒暑假、出差或校外远程科研与学习**场景打造，方便稳定直连实验室 GPU 服务器、校内超算与图书馆文献库。提供 **macOS 菜单栏应用**、**Windows 与 Linux 系统托盘及桌面控制面板**，以及三端共用的 **`nju-connect` 命令行**。

连接后只在本机回环地址上提供一个 SOCKS5 端口（默认 `127.0.0.1:1081`），不建虚拟网卡，不改系统路由表、DNS 或防火墙，不在后台留系统级常驻服务；长期密码与会话保存在本机配置目录内仅当前用户可读的文件里，不依赖系统钥匙串。

![macOS 菜单栏面板](site/img/menubar.svg)

![Windows 与 Linux 桌面控制面板及按需分流](site/img/desktop.svg)

![终端命令行状态与校园测速](site/img/terminal.svg)

## 为什么选择 `nju-connect`

### 核心优势

1. **零系统侵入（对比官方 aTrust）**：官方 aTrust 客户端会安装系统级常驻服务与网络组件，修改本机路由、DNS 与网络配置，卸载后常有残留，且容易与 `sing-box`、`Mihomo`、`Tailscale`、`Docker`、`WSL2` 冲突。`nju-connect` 仅以普通用户态进程在 `127.0.0.1:1081` 提供本地 SOCKS5，不动系统网络，退出即干净。
2. **原生直连高性能（对比 `docker-easyconnect` 等容器套壳方案）**：同类方案通常把官方闭源客户端塞进 Docker 容器里运行，需要安装 Docker Desktop 与虚拟化层，内存开销大且多一层容器网络转发。`nju-connect` 是 **Go 原生单二进制直接封装**，零容器与虚拟化开销，常驻内存仅十几 MB，直连延迟低、吞吐强。
3. **活跃常稳、休眠后轻量重连**：只要电脑保持活跃或处于唤醒状态，aTrust 隧道可长时间稳定在线不会无故断联；受限于校方后端会话机制，电脑进入休眠后会自动断开，唤醒后重新点击连接并填写一次验证码即可快速恢复，非常适合寒暑假远程连实验室服务器与超算工作。

| 维度 | 官方 aTrust / EasyConnect | Docker 套壳方案 | `nju-connect` |
| --- | --- | --- | --- |
| 系统侵入性 | 安装系统级服务，修改路由表、DNS 与网络配置 | 依赖 Docker Desktop / 虚拟化层 | 普通用户态进程，只监听 `127.0.0.1:1081`，0 系统配置改动 |
| 性能与开销 | 重型客户端 + 常驻后台进程 | 容器化运行，内存与网络转发开销高 | Go 原生单二进制直接封装，低延迟高吞吐，常驻仅十几 MB |
| 代理与组网共存 | 易与 `sing-box`、`Mihomo`、`Tailscale`、`Docker`、`WSL2` 冲突 | 需手动处理容器端口与宿主机路由 | 天然共存；面板一键复制 `sing-box` / `Mihomo` 防回环分流配置 |
| 桌面与无头支持 | 仅桌面客户端，不适合服务器/SSH 环境 | 偏命令行与容器部署，缺少桌面集成 | macOS 菜单栏、Windows/Linux 托盘面板（默认中文）、全功能 CLI、`systemd --user` 与 Docker |
| 凭据与审计 | 闭源二进制 | 容器内仍运行官方闭源二进制 | `AGPL-3.0-or-later` 开源；本机 `0600` / 受保护 DACL 文件，密码不进参数或日志 |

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

### 图形界面（默认中文）

- **macOS**：启动 `nju-connect.app`，点击菜单栏图标即可填写账号、连接 `aTrust`、查看实时上下行流量或运行 `speed.nju.edu.cn` 校园测速。
- **Windows / Linux**：启动 `nju-connect-desktop`（托盘常驻，左键打开控制面板，右键快捷连接/断开/复制 `127.0.0.1:1081`），面板底部可一键复制 `sing-box` 或 `Mihomo` 分流配置，「…」菜单可复制 `/proxy.pac` 自动分流链接。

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

## 网关后端说明

默认构建直接启用速度更快、维护活跃的 **`aTrust`** 后端（原生封装固定版本的 `mythologyli/zju-connect` 客户端核心并在前台维持会话；在 Linux 上可通过 `systemd --user` 托管后台常驻，架构细节见 [`docs/architecture.md`](docs/architecture.md)）。若仍需旧版 `EasyConnect` 后端，可在源码构建时传入 `EASYCONNECT=1`（即 `-tags easyconnect`）开启：

```sh
nju-connect backends --json                 # 查看当前构建启用的网关后端目录
nju-connect setup --backend atrust --auth-type auth/psw
nju-connect logout                          # 清除已保存的 aTrust 会话状态
make build EASYCONNECT=1                    # 如需旧版 EasyConnect，按需编译开启
```

> [!NOTE]
> **关于休眠与重连**：只要电脑保持活跃或处于唤醒状态，aTrust 连接会持续稳定保持，不会无故断联；受限于校方后端机制，电脑进入休眠后会话会自动断开，唤醒后重新点击连接并填写一次验证码即可恢复。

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
