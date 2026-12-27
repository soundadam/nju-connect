# Handoff Prompt: Windows / Linux Desktop Frontend Redesign (`nju-connect-desktop`)

> **适用环境**：请在独立导出的前端工作区（`make desktop-workspace-export` 生成的 `../nju-connect-desktop-ui`）中把本文件交给 Claude Code 执行。  
> **隔离边界**：本工作区仅包含桌面 UI 壳层与 CLI 契约（`cmd/nju-connect-desktop`、`internal/desktopui`、`docs/cli-contract.md`、`testdata/contract/`），不包含任何底层 VPN 协议或密码学代码。

---

## 0. 任务目标

彻底重构 `nju-connect-desktop` 的前端界面（`internal/desktopui/web/` 及配套桌面窗口/托盘交互），解决当前 Windows 端“像网页套壳卡片、信息冗余、观感粗糙”的问题。

请**使用并发（并行子任务 / parallel subagents）方式推进**，将无文件冲突的工作流拆开并行执行，最后统一联调、截屏验收并跑全量测试。

---

## 1. 设计方向（二选一，优先保证极简克制与跨平台质感）

请在开工前先确定并贯彻**统一的设计系统**（建议新建独立样式令牌文件或清晰 token 层，避免散落硬编码色值与间距）：

### 方向 A（优先推荐）：高保真复刻 macOS 原生菜单栏面板的克制美学
对照 macOS SwiftUI 版的核心设计特征，消除一切网页套壳感：
- **铺满窗口的原生平面**：取消外层渐变背景与“窗口里浮着一张 392px 圆角阴影卡片”的双层边框结构；内容直接撑满窗口（`100vw × 100vh`，桌面小窗默认宽度约 `320px–340px`），区块之间仅用 `1px` 细分割线分隔。
- **品牌色与状态色**：
  - 品牌强调色为南大紫（NJU Plum）：浅色 `#5E1A6B` / 深色 `#C894D4`（跟随浅/深色主题）。
  - 唯一状态色语义：已连接 = 绿，连接中/待验证/重连中 = 橙，异常/需关注 = 红，未连接 = 中性灰。
- **紧凑顶部栏（单行完成）**：
  - 左侧：状态圆点 + `nju-connect` + 极简状态词（如 `已连接` / `未连接`）。
  - 右侧：仅在已连接/重连中显示可一键复制的 `SOCKS5 :1081` 等宽胶囊 + 极简语言/主题/账号入口（不要再单独占一整条 SOCKS bar）。
- **后端切换控件**：
  - 紧凑分段控件，**动态根据 `state.catalog.backends` 渲染**；默认只有 `aTrust` 时渲染为简洁的 `关闭 | aTrust`（或开关形态），仅当 catalog 包含 `easyconnect` 时才显示 `EasyConnect`。
- **单图双曲线实时流量（仅已连接/重连中显示）**：
  - 合并成**一张**干净折线图（下行：南大紫填充面积；上行：中性次级线条；不要左右并排两张刺眼的蓝/绿卡片）。
  - 图表下方一行 3 列等宽数据（`tabular-nums`）：下行速率（+ 累计）、上行速率（+ 累计）、活跃连接数。
- **`speed.nju.edu.cn` 测速行**：
  - 折叠时严格保持单行高度（约 `34px–36px`）：状态点 + `speed.nju.edu.cn` + 右侧单值摘要（如 `14 ms` / `842 Mbps`）+ 展开箭头。
  - 展开后再显示紧凑延迟曲线与带宽测试控件。
- **按需出现的上下文区块**：
  - 账号配置、短信验证码、OAuth 回调、异常恢复仅在对应状态出现，不要常驻占位或堆叠空提示条。
- **生态接入（PAC / 代理 / SSH）**：
  - 默认折叠在底部，展开后仅保留标签页 + 代码块 + 复制/下载按钮。

### 方向 B：建立统一 `design` 令牌体系（Windows 11 Fluent / 现代桌面工具风格）
如果你选择先在工作区内建立一套统一的 `design/` 规范与 Design Tokens（颜色、字号、圆角、阴影、控件态、Windows 11 Mica/Acrylic 近似分层、Fluent 滚动条与焦点态），也必须满足上面同样的**信息密度、无套壳、无冗余文案**约束，并保证浅色/深色模式、中英文切换都高度一致。

---

## 2. 文案红线（必须严格执行）

> **核心原则：冗余小字不要，冗余提示不要。界面是工具面板，不是产品说明书。**

1. **禁止营销口号与自证式安全废话**——以下现存文案必须**彻底删除**，不要改写保留：
   - ❌ `零路由侵入` / `Zero route changes`
   - ❌ `未连接 · 系统网络保持原样` / `Disconnected · system routes untouched` → 改为 `未连接` / `Off`
   - ❌ `选择 EasyConnect 或 aTrust 发起校园网连接。` / `Choose EasyConnect or aTrust to connect.`（整条空提示行直接删掉）
   - ❌ `保存在本机 0600 文件，双后端共用` / `Stored in owner-only 0600 file` → 密码框 placeholder 仅留 `密码` / `Password` 或留空
   - ❌ `验证码仅通过本地管道单次传入 CLI，不落盘、不记日志。` / `Sent once over a local pipe...`（整行删掉）
   - ❌ `登录完成后复制浏览器地址栏回调链接粘贴至此，全程仅留在本机。` / `Sign in and paste... it stays local.`（整行删掉）
   - ❌ `PAC · 代理 · SSH` 这种贴在标题旁边的重复 badge（删掉）
   - ❌ `ecoDesc` 下 6 段冗长说明文字（整段删掉；Tab 名字本身 + 代码片段已足够清晰）
2. **极简短词约束**：
   - 状态词 ≤ 4 个汉字（如：`未连接`、`连接中`、`待验证`、`已连接`、`重连中`、`认证失败`、`已断开`）。
   - 异常恢复卡片只保留**简短标题 + 操作按钮**（必要时最多 1 行极短真实错误原因，禁止写两三行“点击重新连接即可恢复本地 SOCKS5 代理”这类废话）。
   - 表单 label 与 placeholder 不重复说同一件事；输入框不需要底下再挂一行灰色解释小字。
   - 统计区块去掉多余的副标题小字（如 `最近 30 秒`、`HTTP 延迟 · 最近 10 次`、`校园网带宽 (LibreSpeed)` 简化为 `实时流量`、`延迟`、`带宽` 或仅保留直观指标）。

---

## 3. 推荐的并发分工方案（Parallel Execution Plan）

请按**文件所有权无冲突**原则并发启动子任务，再由主控合并验收：

| 并行轨道 | 负责范围（独占文件） | 核心产出 |
| --- | --- | --- |
| **Track 1: 设计系统与样式** | `internal/desktopui/web/tokens.css`（新增，如拆分）、`internal/desktopui/web/app.css` | 统一 Design Tokens（浅/深色、南大紫、Fluent/原生质感）、铺满视口的无套壳布局、自定义细滚动条、单图双曲线样式、紧凑间距与 Windows 字体栈（`Segoe UI Variable`, `Microsoft YaHei UI`） |
| **Track 2: 结构与交互逻辑 + 文案瘦身** | `internal/desktopui/web/index.html`、`internal/desktopui/web/app.js` | 清理全部冗余小字/提示；重构 DOM 为扁平分割线结构；合并双曲线实时流量图；顶部栏直出 `SOCKS5 :port` 一键复制；动态适配 `state.catalog.backends`；保持所有已有 API 端点与 SSE 行为完整 |
| **Track 3: 桌面窗口与托盘体验** | `internal/desktopui/browser.go`、`internal/desktopui/tray_windows.go`、`internal/desktopui/dbus_sni.go`、`internal/desktopui/server.go`（如需注册新增静态资源） | 调整 Windows/Linux `--app` 窗口初始尺寸与紧凑面板匹配（避免大片空白或多余滚动条）；精简托盘菜单文案与分隔结构；如新增 CSS 文件确保 `embed.FS` 与 CSP 正确加载 |
| **Track 4: 自动化测试与视觉验收** | `internal/desktopui/*_test.go` + 实机浏览器启动 `make demo` 逐场景检查 | 更新/补充单元测试；启动 `make demo` 在无头/本机浏览器检查 `connected` / `stopped` / `waiting_mfa` / `waiting_oauth` / `forced_disconnect` / `credential_rejected` × `light/dark` × `zh/en` 布局无溢出、无截断、无冗余提示 |

> 注意：如拆分静态文件（例如新增 `tokens.css`），需确保 Track 3 / 主控同步检查 `internal/desktopui/server.go` 的 `embed.FS` 路由与 CSP，且**不放宽**安全策略。

---

## 4. 不可破坏的技术与安全红线

1. **纯 Go 零 CGO**：必须保持 `CGO_ENABLED=0`，能通过 `GOOS=windows go vet ./...`、`GOOS=linux go vet ./...`、`make build-windows`、`make build-linux`。
2. **安全机制不可弱化**：
   - 保持 `127.0.0.1` 仅回环监听、`HttpOnly; SameSite=Strict` 会话 Cookie、`X-NJU-CSRF` 校验、DNS rebinding `Host`/`Origin` 校验。
   - **严格保持无 `'unsafe-inline'` 的 CSP**：不要在 HTML 里写内联 `<script>` 或 `style="..."`（动态样式用 CSS class 或 SVG 属性/JS DOM 属性更新）。
   - 密码与一次性验证码绝不落盘、绝不进入 URL/日志/HTTP 响应。
3. **契约兼容**：所有 CLI 调用和状态结构严格遵守 `docs/cli-contract.md` 与 `testdata/contract/`，不要修改后端 API 字段语义。

---

## 5. 验收标准（完成前必须全部跑通）

1. `make test`（`go test -race ./...`）全部通过。
2. `make vet`（含 `GOOS=windows`、`GOOS=linux`）零警告。
3. `make build-windows && make build-linux` 均编译成功。
4. 启动 `make demo`，按 Windows 实际小窗宽度（约 `340×560`）检查：
   - 浅色 / 深色模式视觉统一、无“窗口套卡片”留白、无多余滚动条；
   - 中文 / 英文下所有按钮、状态词、表单无换行错位；
   - 逐项核对第 2 节“冗余小字/提示清单”已 100% 清除。
5. 汇总修改文件清单、设计决策说明及前后对比要点，便于主仓库执行 `make desktop-workspace-diff` 和 `make desktop-workspace-import` 合回。
