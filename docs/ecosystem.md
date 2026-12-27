# 分流与工具接入指南 (Ecosystem & Routing Cookbook)

`nju-connect` 连接成功后，只在本机监听一个无认证的回环 SOCKS5 端口（默认 `127.0.0.1:1081`），不修改系统路由表、DNS 或防火墙。你可以精确指定哪些浏览器域名、科研工具或终端命令走校园网，其余流量维持原有直连或代理规则。

> [!IMPORTANT]
> 需要解析仅校内可见的域名（例如课题组内网主机名或仅校内 DNS 可解的 `*.nju.edu.cn` 子域）时，请务必使用远端 DNS 解析（即 `socks5h://127.0.0.1:1081`、Firefox 的 `socks_remote_dns` 或 PAC 中的 `SOCKS5`）。

---

## 目录

1. [浏览器与文献库自动分流 (Auto-PAC / ZeroOmega / Firefox)](#1-浏览器与文献库自动分流)
2. [代理与组网软件共存 (`sing-box` / `Mihomo` / `Tailscale` / `Docker`)](#2-代理与组网软件共存)
3. [科研与开发工作流 (`SSH` / `VS Code` / `Zotero` / `Git` / `WSL2` / `NAS`)](#3-科研与开发工作流)

---

## 1. 浏览器与文献库自动分流

校外查文献时，通常只有两类网站需要走南大校园网：
- 校内站点（`*.nju.edu.cn`、`*.njulib.cn` 与南大公网/内网 IPv4 段）；
- 南大图书馆购买了 IP 授权的中外文数据库（知网 CNKI、IEEE Xplore、ACM Digital Library、SpringerLink、ScienceDirect、Web of Science、Nature、APS、Wiley、JSTOR、Oxford Academic、Taylor & Francis、万方等）。

### 1.1 使用 `nju-connect-desktop` 内置 PAC（Windows / Linux）

启动 `nju-connect-desktop` 后，控制面板内置了本地 PAC 地址（在面板「…」菜单点「复制 PAC 地址」，托盘菜单里也有）。将该 PAC URL 填入系统代理的「自动配置脚本」或浏览器扩展即可。

### 1.2 独立 `nju-campus.pac` 文件（全平台通用）

如果你只使用 macOS 菜单栏应用或命令行 `nju-connect`，可将下面内容保存为本地 `nju-campus.pac`（或托管在本地静态服务上），把 `127.0.0.1:1081` 替换为你实际配置的 `socks_listen`：

```javascript
// nju-campus.pac — 仅将南大校内服务与图书馆订阅数据库导向 127.0.0.1:1081
var CAMPUS_PROXY = "SOCKS5 127.0.0.1:1081; SOCKS 127.0.0.1:1081; DIRECT";

// VPN 网关本身必须直连，避免浏览器 OAuth 登录或网关探测死循环
var DIRECT_HOSTS = {
  "vpn.nju.edu.cn": true,
  "ztna.nju.edu.cn": true
};

var CAMPUS_SUFFIXES = [
  // 南大校内域名
  "nju.edu.cn",
  "njulib.cn",
  // 中文学术数据库
  "cnki.net",
  "cnki.com.cn",
  "wanfangdata.com.cn",
  "cqvip.com",
  // 英文期刊与会议数据库（南大图书馆 IP 订阅）
  "ieeexplore.ieee.org",
  "ieee.org",
  "acm.org",
  "springer.com",
  "springerlink.com",
  "nature.com",
  "sciencedirect.com",
  "els-cdn.com",
  "elsevier.com",
  "webofscience.com",
  "clarivate.com",
  "jstor.org",
  "aps.org",
  "wiley.com",
  "onlinelibrary.wiley.com",
  "oup.com",
  "tandfonline.com",
  "acs.org",
  "rsc.org",
  "aip.org",
  "iop.org",
  "siam.org",
  "science.org",
  "pnas.org",
  "cell.com",
  "annualreviews.org"
];

function hostMatchesSuffix(host, suffix) {
  return host === suffix ||
    (host.length > suffix.length &&
     host.substring(host.length - suffix.length - 1) === "." + suffix);
}

function FindProxyForURL(url, host) {
  host = host.toLowerCase();
  if (DIRECT_HOSTS[host]) {
    return "DIRECT";
  }
  for (var i = 0; i < CAMPUS_SUFFIXES.length; i++) {
    if (hostMatchesSuffix(host, CAMPUS_SUFFIXES[i])) {
      return CAMPUS_PROXY;
    }
  }
  // 南大校内公网/CERNET IPv4 网段（不含 172.16.0.0/12 以免与 Docker/WSL2 冲突；
  // 如需访问 172.16.x 校内私网主机，可自行追加 isInNet 规则）
  if (/^\d+\.\d+\.\d+\.\d+$/.test(host)) {
    if (isInNet(host, "58.192.32.0", "255.255.240.0") ||
        isInNet(host, "58.192.48.0", "255.255.248.0") ||
        isInNet(host, "58.193.224.0", "255.255.224.0") ||
        isInNet(host, "114.212.0.0", "255.255.0.0") ||
        isInNet(host, "180.209.0.0", "255.255.240.0") ||
        isInNet(host, "202.119.32.0", "255.255.224.0") ||
        isInNet(host, "202.127.247.0", "255.255.255.0") ||
        isInNet(host, "210.28.128.0", "255.255.240.0") ||
        isInNet(host, "210.29.240.0", "255.255.240.0") ||
        isInNet(host, "219.219.112.0", "255.255.240.0")) {
      return CAMPUS_PROXY;
    }
  }
  return "DIRECT";
}
```

### 1.3 SwitchyOmega / ZeroOmega（Chrome / Edge / Brave）

推荐使用兼容 Manifest V3 的 [ZeroOmega](https://github.com/zero-peak/ZeroOmega)：

1. 新建情景模式 `NJU-Campus`（代理协议）：
   - 协议：`SOCKS5`
   - 代理服务器：`127.0.0.1`
   - 代理端口：`1081`
2. 在 `auto switch`（自动切换）情景模式中添加规则（排在默认规则上方）：

| 条件类型 | 条件设置 | 情景模式 |
| --- | --- | --- |
| 域名通配符 | `vpn.nju.edu.cn` | `直接连接` |
| 域名通配符 | `ztna.nju.edu.cn` | `直接连接` |
| 域名通配符 | `*.nju.edu.cn` | `NJU-Campus` |
| 域名通配符 | `*.njulib.cn` | `NJU-Campus` |
| 域名通配符 | `*.cnki.net` | `NJU-Campus` |
| 域名通配符 | `*.ieee.org` | `NJU-Campus` |
| 域名通配符 | `*.acm.org` | `NJU-Campus` |
| 域名通配符 | `*.springer.com` | `NJU-Campus` |
| 域名通配符 | `*.sciencedirect.com` | `NJU-Campus` |
| 域名通配符 | `*.els-cdn.com` | `NJU-Campus` |
| 域名通配符 | `*.webofscience.com` | `NJU-Campus` |
| 域名通配符 | `*.clarivate.com` | `NJU-Campus` |
| 域名通配符 | `*.nature.com` | `NJU-Campus` |

若你本身有海外代理情景模式，只需把其余流量的默认情景模式保持为原有代理即可，查文献无需来回切开关。

### 1.4 Firefox 多账户容器 (Multi-Account Containers)

Firefox 支持按标签页容器隔离代理与 Cookie，适合把「校园网/图书馆」固定在独立容器里：

1. 安装官方扩展 **Firefox Multi-Account Containers** 与 **Container Proxy**（或直接在容器高级代理设置中填写 `socks://127.0.0.1:1081`）。
2. 在 `about:config` 中确认：
   ```text
   network.proxy.socks_remote_dns = true
   ```
3. 将 `*.nju.edu.cn`、`cnki.net`、`ieeexplore.ieee.org` 等站点绑定到 `NJU` 容器，打开时自动走 `127.0.0.1:1081`。

---

## 2. 代理与组网软件共存

官方 EasyConnect / aTrust 客户端之所以经常把 `sing-box`、`Clash.Meta / Mihomo`、`Tailscale` 或 `Docker` 搞断，是因为官方客户端会强行接管默认路由和系统 DNS。

使用 `nju-connect` 时，正确的拓扑是：**让 `sing-box` 或 `Mihomo` 继续掌管系统 TUN / 系统代理，把 `127.0.0.1:1081` 作为它的一个上游 `socks5` 出站（Outbound）**。

> [!WARNING]
> **防环路必读**：在 TUN 模式下，`vpn.nju.edu.cn`、`ztna.nju.edu.cn` 以及 aTrust 隧道节点（`219.219.112.0/20` 的 TCP `441` 端口）**必须走 `DIRECT`（直连）**，且规则排在南大网段规则之前；否则 `nju-connect` 自身的握手流量会被塞回 `127.0.0.1:1081` 造成回环。

### 2.1 `sing-box` 配置（推荐）

仓库内提供了可直接合并的配置片段 [`integrations/sing-box/campus.json`](../integrations/sing-box/campus.json)。核心出站与路由规则如下：

```json
{
  "outbounds": [
    {
      "type": "socks",
      "tag": "campus-local-socks",
      "server": "127.0.0.1",
      "server_port": 1081,
      "version": "5",
      "network": "tcp"
    },
    {
      "type": "selector",
      "tag": "campus",
      "outbounds": ["direct", "campus-local-socks"],
      "default": "direct",
      "interrupt_exist_connections": false
    }
  ],
  "route": {
    "rules": [
      {
        "domain": ["vpn.nju.edu.cn", "ztna.nju.edu.cn"],
        "action": "route",
        "outbound": "direct"
      },
      {
        "network": "tcp",
        "port": 441,
        "ip_cidr": ["219.219.112.0/20"],
        "action": "route",
        "outbound": "direct"
      },
      {
        "domain_suffix": [
          "nju.edu.cn",
          "njulib.cn",
          "cnki.net",
          "ieeexplore.ieee.org",
          "acm.org",
          "springer.com",
          "sciencedirect.com",
          "els-cdn.com",
          "webofscience.com",
          "nature.com"
        ],
        "network": "tcp",
        "action": "route",
        "outbound": "campus"
      },
      {
        "network": "tcp",
        "ip_cidr": [
          "58.192.32.0/20",
          "58.192.48.0/21",
          "58.193.224.0/19",
          "114.212.0.0/16",
          "180.209.0.0/20",
          "202.119.32.0/19",
          "202.127.247.0/24",
          "210.28.128.0/20",
          "210.29.240.0/20",
          "219.219.112.0/20"
        ],
        "action": "route",
        "outbound": "campus"
      }
    ]
  }
}
```

平时 `campus` 选择器保持 `direct`；启动 `nju-connect` 后在面板中将 `campus` 切到 `campus-local-socks` 即可（仅转发 TCP，因为 `nju-connect` 提供 SOCKS5 TCP CONNECT）。

### 2.2 `Clash.Meta` / `Mihomo`（Verge Rev / Party 等内核）

在配置文件中加入 `nju-campus` 出站与对应分流规则：

```yaml
proxies:
  - name: "nju-campus"
    type: socks5
    server: 127.0.0.1
    port: 1081
    udp: false

proxy-groups:
  - name: "NJU-Campus"
    type: select
    proxies:
      - DIRECT
      - nju-campus

rules:
  # 1. VPN 网关与 aTrust 隧道端口必须直连，防止 TUN 回环
  - DOMAIN,vpn.nju.edu.cn,DIRECT
  - DOMAIN,ztna.nju.edu.cn,DIRECT
  - AND,((NETWORK,TCP),(DST-PORT,441),(IP-CIDR,219.219.112.0/20,no-resolve)),DIRECT

  # 2. 校内域名与常用文献库（需要时将 NJU-Campus 策略组切至 nju-campus）
  - DOMAIN-SUFFIX,nju.edu.cn,NJU-Campus
  - DOMAIN-SUFFIX,njulib.cn,NJU-Campus
  - DOMAIN-SUFFIX,cnki.net,NJU-Campus
  - DOMAIN-SUFFIX,ieeexplore.ieee.org,NJU-Campus
  - DOMAIN-SUFFIX,acm.org,NJU-Campus
  - DOMAIN-SUFFIX,springer.com,NJU-Campus
  - DOMAIN-SUFFIX,sciencedirect.com,NJU-Campus
  - DOMAIN-SUFFIX,els-cdn.com,NJU-Campus
  - DOMAIN-SUFFIX,webofscience.com,NJU-Campus
  - DOMAIN-SUFFIX,nature.com,NJU-Campus

  # 3. 南大校内 IPv4 网段（仅 TCP）
  - AND,((NETWORK,TCP),(IP-CIDR,58.192.32.0/20,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,58.192.48.0/21,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,58.193.224.0/19,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,114.212.0.0/16,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,180.209.0.0/20,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,202.119.32.0/19,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,202.127.247.0/24,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,210.28.128.0/20,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,210.29.240.0/20,no-resolve)),NJU-Campus
  - AND,((NETWORK,TCP),(IP-CIDR,219.219.112.0/20,no-resolve)),NJU-Campus
```

### 2.3 `Tailscale`、`ZeroTier` 与前置代理链

- **与 Tailscale / Docker 天然共存**：`nju-connect` 不创建虚拟网卡，不触碰 `100.64.0.0/10`（Tailscale CGNAT / MagicDNS）与 `172.17.0.0/16`（Docker 网桥），两边同时开启无需额外排除路由。
- **海外或受限网络前置代理（EasyConnect 后端）**：如果当前网络直连 `vpn.nju.edu.cn` 较慢，可以让 EasyConnect 后端先经过本地另一个 SOCKS5 代理再拨入南大网关：
  ```sh
  nju-connect configure --upstream-proxy socks5://127.0.0.1:7890
  ```
  （注：aTrust 后端上游内核使用自带拨号器，暂不支持 `upstream_proxy`。）

---

## 3. 科研与开发工作流

### 3.1 SSH 直连鼓楼/仙林课题组 GPU 服务器与 eScience 超算（含 VS Code Remote-SSH）

无需全局 VPN，在 `~/.ssh/config`（Windows 为 `C:\Users\<用户名>\.ssh\config`）里给校内服务器加上 `ProxyCommand`，`ssh`、`scp`、`rsync` 以及 **VS Code Remote-SSH / Cursor Remote-SSH** 都会自动走 `127.0.0.1:1081`：

#### macOS 与 Linux（OpenBSD `nc`）

```ssh-config
# 课题组 GPU 服务器（仙林 / 鼓楼校内网段示例）
Host nju-gpu-* 114.212.* 210.28.* 172.16.* *.nju.edu.cn
    ProxyCommand nc -X 5 -x 127.0.0.1:1081 %h %p
    ServerAliveInterval 30
    ServerAliveCountMax 3

Host gpu-4090
    HostName 114.212.81.100
    User alice
```

> [!TIP]
> 部分 Linux 发行版（如 Fedora / RHEL）的 `nc` 来自 `nmap-ncat`，语法为：
> `ProxyCommand ncat --proxy 127.0.0.1:1081 --proxy-type socks5 %h %p`

#### Windows（使用 Git for Windows 自带的 `connect.exe`）

Windows 安装 Git 后自带 `connect.exe`，无需额外装软件，VS Code Remote-SSH 可直接调用：

```ssh-config
Host nju-gpu-* 114.212.* 210.28.* *.nju.edu.cn
    ProxyCommand "C:\Program Files\Git\mingw64\bin\connect.exe" -S 127.0.0.1:1081 %h %p
    ServerAliveInterval 30
    ServerAliveCountMax 3
```

连通性快速自检：

```sh
ssh -o ProxyCommand='nc -X 5 -x 127.0.0.1:1081 %h %p' alice@114.212.81.100 true
```

### 3.2 Zotero 校外抓取论文全文 PDF

Zotero 的「查找可用 PDF (Find Available PDF)」以及浏览器 Zotero Connector 抓全文，只要数据库域名经过南大校园 IP，即可直接下载已订阅 PDF，无需每次跳 WebVPN 改写域名：

- **方式 A（推荐，配合系统 PAC 或 `sing-box` / `Mihomo`）**：将上文 [1.2 节的 `nju-campus.pac`](#12-独立-nju-campuspac-文件全平台通用) 设为系统自动代理配置（或启用 `sing-box` / `Mihomo` 分流）。Zotero 默认遵循系统代理规则：访问 IEEE / ACM / Elsevier / Nature 抓 PDF 时自动走 `127.0.0.1:1081`，而 Zotero WebDAV / 官方云同步（`zotero.org`）保持直连。
- **方式 B（仅让单次启动的 Zotero 走校园代理，Linux / macOS）**：
  ```sh
  ALL_PROXY=socks5h://127.0.0.1:1081 zotero
  ```
- **Zotero Connector 浏览器抓文提示**：不要用 WebVPN 改写后的网址保存条目（会导致元数据 URL 变成 WebVPN 内部链接）；用原始期刊网址（如 `https://ieeexplore.ieee.org/document/...`）配合 PAC/ZeroOmega 访问并点击 Zotero Connector，保存的 DOI、URL 与 PDF 均保持干净。

### 3.3 Git（仅针对校内 GitLab 生效）与终端按需代理

只给南大校内代码托管（如 `git.nju.edu.cn`）配置代理，不影响 `github.com` 或其他仓库：

```sh
# HTTP/HTTPS 克隆与推送校内 GitLab
git config --global http.https://git.nju.edu.cn.proxy socks5h://127.0.0.1:1081
```

若校内 GitLab 使用 SSH 协议（`git@git.nju.edu.cn:...`），按上文 [3.1 节](#31-ssh-直连鼓楼仙林课题组-gpu-服务器与-escience-超算含-vs-code-remote-ssh) 配置 `*.nju.edu.cn` 的 `ProxyCommand` 即可。

在 `.zshrc` 或 `.bashrc` 中放一个按需包装函数，只在需要走校园网的那条命令上生效，不污染整个终端会话：

```sh
# 用法：with-nju curl -I https://ese.nju.edu.cn
with-nju() {
  ALL_PROXY="socks5h://127.0.0.1:1081" \
  HTTPS_PROXY="socks5h://127.0.0.1:1081" \
  HTTP_PROXY="socks5h://127.0.0.1:1081" \
  "$@"
}
```

### 3.4 Windows 宿主机与 WSL2 共享校园连接

- **Windows 11 镜像网络模式（推荐）**：在 `%USERPROFILE%\.wslconfig` 中启用 `networkingMode=mirrored` 后，Windows 宿主机上的 `nju-connect-desktop.exe`（监听 `127.0.0.1:1081`）在 WSL2 Linux 内同样可直接通过 `127.0.0.1:1081` 访问，反过来在 WSL2 内运行 `nju-connect` 也可供 Windows 浏览器直接使用：
  ```ini
  [wsl2]
  networkingMode=mirrored
  ```
- **直接把 `nju-connect` 装在 WSL2 内**：如果保持默认 NAT 模式，可在 WSL2 Ubuntu/Debian 中直接安装 `nju-connect_<版本>_amd64.deb`，让 WSL2 内的 `ssh`、`git`、Python 数据下载直接访问 `127.0.0.1:1081`。

### 3.5 Linux 服务器、Homelab 与 NAS 容器网关（群晖 / TrueNAS / Unraid）

仓库根目录提供了多阶段非 root [`Dockerfile`](../Dockerfile) 与 [`compose.yaml`](../compose.yaml)，适合部署在家用服务器或 NAS 上，配合 Tailscale 让手机、iPad 或多台开发机随时按需走校园网。

#### 首次初始化与启动

```sh
# 1. 交互式引导配置（在 0700 数据卷内生成 0600 的 config.toml 与凭据文件）
docker compose run --rm nju-connect setup

# 2. 后台启动校园连接与端口转发侧车
docker compose up -d

# 3. 查看状态
docker compose exec nju-connect nju-connect status
```

#### 目录权限注意事项（`0700` / UID `10001`）

`nju-connect` 启动时会校验配置目录的归属用户与权限位（拒绝任意组/其他用户可读写的数据目录）。
- 默认 [`compose.yaml`](../compose.yaml) 使用 Docker 命名卷（Named Volume），首次创建时自动继承容器内 `10001:10001` 与 `0700` 权限，无需手动处理。
- 如果在群晖（`/volume1/docker/nju-connect`）、TrueNAS 或 Unraid 上改用宿主机目录挂载（Bind Mount），请先在宿主机上设定归属与 `0700` 权限：
  ```sh
  mkdir -p ./nju-connect-data
  chown 10001:10001 ./nju-connect-data
  chmod 700 ./nju-connect-data
  ```

#### 安全的局域网 / Tailscale 暴露方式

`nju-connect` 自身的 `socks_listen` 强制校验数值回环地址（如 `127.0.0.1:1081`），因为该端口本身不带 SOCKS5 账号密码校验。
- 在 [`compose.yaml`](../compose.yaml) 中，`socks-gateway` 侧车与 `nju-connect` 共享同一容器网络命名空间（`network_mode: "service:nju-connect"`），默认仅在宿主机 `127.0.0.1:1081` 暴露。
- 若要在自己的 Tailscale 私网中共享给其他设备，将宿主机绑定地址限定在 Tailscale 网卡 IP 上（切勿直接暴露在公网 IP 上）：
  ```sh
  NJU_GATEWAY_BIND=100.100.10.20:1081 docker compose up -d
  ```
- 若需要在多人共用的局域网中开放，建议把 `socks-gateway` 换成带 `users` 账号密码鉴权的 `sing-box` SOCKS5 入站，后端再指向容器内的 `127.0.0.1:1081`。

#### Linux 无桌面常驻（`systemd --user`）

通过 `.deb`、AUR 或 Nix 安装后，可直接用用户级 `systemd` 管理常驻连接（无需 `root` 运行进程）：

```sh
nju-connect setup
systemctl --user daemon-reload
systemctl --user enable --now nju-connect.service
systemctl --user status nju-connect.service

# 若希望退出 SSH 后依然保持后台常驻：
loginctl enable-linger "$USER"
```
