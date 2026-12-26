(function () {
  "use strict";

  const csrfMeta = document.querySelector('meta[name="nju-csrf"]');
  const CSRF_TOKEN = csrfMeta ? csrfMeta.getAttribute("content") : "";
  const urlParams = new URLSearchParams(window.location.search);
  if (urlParams.get("oneshot") === "1") {
    document.documentElement.classList.add("no-anim");
  }

  const I18N = {
    zh: {
      toggleLang: "EN",
      zeroRoute: "零路由侵入",
      copy: "复制",
      copied: "已复制",
      off: "关闭",
      accountSettings: "账号设置",
      accountShort: "账号",
      liveTraffic: "实时流量",
      last30s: "最近 30 秒",
      download: "下行",
      upload: "上行",
      sampling: "正在采样…",
      idleTraffic: "未连接",
      sessionTotal: "累计",
      activeConns: "连接数",
      activeUnit: "活跃",
      routePending: "待探测",
      routeDirect: "校园直连",
      routeTunnel: "经 nju-connect",
      latencyTitle: "HTTP 延迟 · 最近 10 次",
      probeBtn: "探测延迟",
      noLatency: "暂无延迟样本",
      median: "中位数",
      min: "最小",
      max: "最大",
      bandwidthTitle: "校园网带宽 (LibreSpeed)",
      startSpeed: "开始测速",
      retestSpeed: "重新测速",
      cancelSpeed: "取消",
      installHelper: "安装组件",
      noBandwidth: "尚未运行带宽测速",
      dlBw: "下行带宽",
      ulBw: "上行带宽",
      ecoTitle: "生态接入",
      ecoBadge: "PAC · 代理 · SSH",
      tabPac: "PAC 分流",
      tabSSH: "SSH 集群",
      tabTerm: "终端 / Git",
      copySnippet: "复制配置",
      downloadPac: "下载 .pac",
      setupTitle: "配置南大校园网账号",
      resetTitle: "重置账号与密码",
      lblServer: "网关地址",
      lblAuthType: "aTrust 登录方式",
      optPsw: "账号密码登录 (auth/psw)",
      optOauth: "统一身份认证网页登录 (OAuth)",
      lblUser: "学号 / 工号",
      lblPass: "统一身份认证 / VPN 密码",
      phUser: "例如 221250001",
      phPass: "保存在本机 0600 文件，双后端共用",
      forgetSession: "清除 aTrust 会话",
      cancel: "取消",
      saveConnect: "保存并连接",
      mfaTitle: "短信 / 动态验证码",
      mfaPlaceholder: "输入一次性验证码",
      mfaSubmit: "提交",
      mfaHint: "验证码仅通过本地管道单次传入 CLI，不落盘、不记日志。",
      oauthTitle: "南大统一身份认证 (aTrust OAuth)",
      oauthOpen: "打开南大统一身份认证页面",
      oauthPlaceholder: "粘贴回调 https://vpn.nju.edu.cn/passport/v1/auth/httpsOauth2?...",
      oauthSubmit: "完成",
      oauthHint: "登录完成后复制浏览器地址栏回调链接粘贴至此，全程仅留在本机。",
      degradedDropTitle: "连接意外中断",
      degradedDropDetail: "校园 VPN 隧道已断开，点击重新连接即可恢复本地 SOCKS5 代理。",
      degradedAuthTitle: "账号或会话验证未通过",
      degradedAuthDetail: "网关拒绝了当前凭据或会话已过期，请更新密码或清除会话。",
      degradedFailTitle: "连接未完成",
      reconnect: "重新连接",
      resetCreds: "重置凭据",
      statusSetup: "需要配置南大账号",
      statusStopped: "未连接 · 系统网络保持原样",
      statusConnecting: "正在建立隧道…",
      statusMFA: "等待输入验证码…",
      statusOAuth: "等待完成统一身份认证…",
      statusConnected: "已连接",
      statusReconnecting: "正在自动重连…",
      statusAuthFailed: "认证未通过",
      statusTransportFailed: "连接已中断",
      chooseNotice: "选择 EasyConnect 或 aTrust 发起校园网连接。",
      ecoDesc: {
        pac: "系统代理或浏览器填入 PAC 地址：南大网段与知网、IEEE、ACM、Springer、Nature 走 SOCKS5，其余直连。",
        switchyomega: "浏览器零侵入分流：推荐使用 PAC 情景模式，或按通配符规则自动切到 127.0.0.1:1081。",
        singbox: "与现有 sing-box 规则共存：将 nju-campus 出站挂在路由规则前段，互不抢占 TUN 或 DNS。",
        mihomo: "Clash.Meta / Mihomo 分流片段：IP-CIDR 规则附带 no-resolve，避免校内私有域名本地解析超时。",
        ssh: "直连鼓楼/仙林课题组 GPU 服务器与高性能计算集群，同样适用于 VS Code Remote-SSH。",
        terminal: "当前终端会话与校内 GitLab 按需走 socks5h:// 代理，远端解析校内域名。"
      }
    },
    en: {
      toggleLang: "中文",
      zeroRoute: "Zero route changes",
      copy: "Copy",
      copied: "Copied",
      off: "Off",
      accountSettings: "Account",
      accountShort: "Account",
      liveTraffic: "Live traffic",
      last30s: "Last 30 s",
      download: "Download",
      upload: "Upload",
      sampling: "Sampling…",
      idleTraffic: "Offline",
      sessionTotal: "Session",
      activeConns: "Conn.",
      activeUnit: "active",
      routePending: "Pending",
      routeDirect: "Direct campus",
      routeTunnel: "Via nju-connect",
      latencyTitle: "HTTP latency · last 10",
      probeBtn: "Probe",
      noLatency: "No latency probes yet",
      median: "Median",
      min: "Min",
      max: "Max",
      bandwidthTitle: "Campus bandwidth (LibreSpeed)",
      startSpeed: "Start",
      retestSpeed: "Test Again",
      cancelSpeed: "Cancel",
      installHelper: "Install Helper",
      noBandwidth: "No bandwidth run yet",
      dlBw: "Download",
      ulBw: "Upload",
      ecoTitle: "Ecosystem Routing",
      ecoBadge: "PAC · Proxy · SSH",
      tabPac: "Auto-PAC",
      tabSSH: "SSH / GPU",
      tabTerm: "Shell / Git",
      copySnippet: "Copy Config",
      downloadPac: "Download .pac",
      setupTitle: "Configure NJU Account",
      resetTitle: "Reset Credentials",
      lblServer: "Gateway server",
      lblAuthType: "aTrust sign-in method",
      optPsw: "Account & password (auth/psw)",
      optOauth: "NJU Unified OAuth (httpsOauth2)",
      lblUser: "NJU account ID",
      lblPass: "VPN / Unified Auth password",
      phUser: "e.g. 221250001",
      phPass: "Stored in owner-only 0600 file",
      forgetSession: "Forget aTrust session",
      cancel: "Cancel",
      saveConnect: "Save & Connect",
      mfaTitle: "Verification Code",
      mfaPlaceholder: "One-time verification code",
      mfaSubmit: "Submit",
      mfaHint: "Sent once over a local pipe to the CLI; never saved or logged.",
      oauthTitle: "NJU Unified Sign-In (aTrust OAuth)",
      oauthOpen: "Open NJU Sign-In in Browser",
      oauthPlaceholder: "Paste https://vpn.nju.edu.cn/passport/v1/auth/httpsOauth2?...",
      oauthSubmit: "Complete",
      oauthHint: "Sign in and paste the resulting callback URL here; it stays local.",
      degradedDropTitle: "Session disconnected unexpectedly",
      degradedDropDetail: "The campus VPN tunnel stopped. Reconnect to restore local SOCKS5 routing.",
      degradedAuthTitle: "Authentication rejected",
      degradedAuthDetail: "The gateway rejected the saved credentials or the session expired.",
      degradedFailTitle: "Connection failed",
      reconnect: "Reconnect",
      resetCreds: "Reset Credentials",
      statusSetup: "Setup required",
      statusStopped: "Disconnected · system routes untouched",
      statusConnecting: "Connecting…",
      statusMFA: "Waiting for verification code…",
      statusOAuth: "Waiting for NJU OAuth sign-in…",
      statusConnected: "Connected",
      statusReconnecting: "Reconnecting…",
      statusAuthFailed: "Authentication failed",
      statusTransportFailed: "Disconnected unexpectedly",
      chooseNotice: "Choose EasyConnect or aTrust to connect.",
      ecoDesc: {
        pac: "Point system proxy or browser to this PAC URL: NJU subnets & IEEE/ACM/CNKI/Nature use SOCKS5; all else goes DIRECT.",
        switchyomega: "Zero-intrusion browser split: use PAC Profile or Auto Switch wildcards pointing to 127.0.0.1:1081.",
        singbox: "Coexist cleanly with sing-box: route campus domains and NJU IPv4 blocks to the nju-campus SOCKS outbound.",
        mihomo: "Clash.Meta / Mihomo ruleset with no-resolve on campus CIDRs so internal DNS resolves over the tunnel.",
        ssh: "Reach Gulou/Xianlin lab GPU servers & eScience HPC directly from SSH or VS Code Remote-SSH.",
        terminal: "Route shell tools and campus GitLab over socks5h:// with remote campus DNS resolution."
      }
    }
  };

  let lang = urlParams.get("lang") === "en" ? "en" : (localStorage.getItem("nju_lang") || "zh");
  if (lang !== "en" && lang !== "zh") lang = "zh";

  let theme = urlParams.get("theme") || localStorage.getItem("nju_theme") || "light";
  let speedExpanded = false;
  let ecoExpanded = false;
  let activeEcoTab = urlParams.get("tab") || "pac";
  let editingSetup = false;
  let latestState = null;

  const expandParam = urlParams.get("expand");
  if (expandParam === "speed") speedExpanded = true;
  if (expandParam === "ecosystem" || expandParam === "eco") ecoExpanded = true;
  if (expandParam === "both") {
    speedExpanded = true;
    ecoExpanded = true;
  }

  function t(key) {
    return (I18N[lang] && I18N[lang][key]) || I18N.zh[key] || key;
  }

  function applyTheme(nextTheme) {
    theme = nextTheme === "dark" ? "dark" : "light";
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("nju_theme", theme);
  }

  applyTheme(theme);

  const el = (id) => document.getElementById(id);

  async function apiPost(path, payload) {
    const res = await fetch(path, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-NJU-CSRF": CSRF_TOKEN
      },
      body: JSON.stringify(payload || {})
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || ("HTTP " + res.status));
    }
    if (data && data.scenario) {
      renderState(data);
    }
    return data;
  }

  function formatBytes(bytes) {
    const n = Number(bytes) || 0;
    if (n < 1024) return n.toFixed(0) + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    if (n < 1024 * 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + " MB";
    return (n / (1024 * 1024 * 1024)).toFixed(2) + " GB";
  }

  function formatRate(bps) {
    return formatBytes(bps) + "/s";
  }

  // Plots crisp SVG polyline + filled polygon, handling 0, 1, and N samples cleanly
  // (1 sample plots a full-width horizontal line from x=0 to x=W so there is never an invisible 1-point path!).
  function renderSparkline(polyEl, lineEl, emptyEl, samples, width, height, emptyText) {
    const clean = Array.isArray(samples)
      ? samples.filter((v) => typeof v === "number" && Number.isFinite(v) && v >= 0)
      : [];

    if (clean.length === 0) {
      if (polyEl) polyEl.setAttribute("points", "");
      if (lineEl) lineEl.setAttribute("points", "");
      if (emptyEl) {
        emptyEl.textContent = emptyText || "";
        emptyEl.classList.remove("hidden");
      }
      return;
    }

    if (emptyEl) emptyEl.classList.add("hidden");

    const minVal = 0;
    const maxVal = Math.max(...clean, 1);
    const span = Math.max(maxVal - minVal, 1);
    const padTop = 3;
    const padBot = 2;
    const usableH = Math.max(height - padTop - padBot, 4);

    const coords = [];
    if (clean.length === 1) {
      const norm = Math.min(Math.max((clean[0] - minVal) / span, 0), 1);
      const y = (padTop + usableH * (1 - norm)).toFixed(1);
      coords.push(`0,${y}`, `${width},${y}`);
    } else {
      for (let i = 0; i < clean.length; i++) {
        const x = ((width * i) / (clean.length - 1)).toFixed(1);
        const norm = Math.min(Math.max((clean[i] - minVal) / span, 0), 1);
        const y = (padTop + usableH * (1 - norm)).toFixed(1);
        coords.push(`${x},${y}`);
      }
    }

    if (lineEl) {
      lineEl.setAttribute("points", coords.join(" "));
    }
    if (polyEl) {
      const firstX = coords[0].split(",")[0];
      const lastX = coords[coords.length - 1].split(",")[0];
      const polyPoints = [...coords, `${lastX},${height}`, `${firstX},${height}`].join(" ");
      polyEl.setAttribute("points", polyPoints);
    }
  }

  function copyTextWithFeedback(text, btnEl, labelEl, defaultLabel) {
    const done = () => {
      const target = labelEl || btnEl;
      target.textContent = t("copied") + " ✓";
      setTimeout(() => {
        target.textContent = defaultLabel();
      }, 1400);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done).catch(() => fallbackCopy(text, done));
    } else {
      fallbackCopy(text, done);
    }
  }

  function fallbackCopy(text, cb) {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand("copy"); } catch (_) {}
    document.body.removeChild(ta);
    cb();
  }

  function syncStaticLabels() {
    el("btn-lang").textContent = t("toggleLang");
    el("zero-route-badge").textContent = t("zeroRoute");
    el("copy-socks-label").textContent = t("copy");
    el("seg-off").textContent = t("off");
    el("btn-open-setup").textContent = t("accountSettings");
    el("btn-edit-account").textContent = t("accountShort");

    el("lbl-live-traffic").textContent = t("liveTraffic");
    el("lbl-last-30s").textContent = t("last30s");
    el("lbl-download").textContent = t("download");
    el("lbl-upload").textContent = t("upload");
    el("lbl-session-total").textContent = t("sessionTotal");
    el("lbl-active-conns").textContent = t("activeConns");

    el("lbl-latency").textContent = t("latencyTitle");
    el("btn-speed-probe").textContent = t("probeBtn");
    el("lbl-lat-med").textContent = t("median");
    el("lbl-lat-min").textContent = t("min");
    el("lbl-lat-max").textContent = t("max");
    el("lbl-bandwidth").textContent = t("bandwidthTitle");
    el("lbl-bw-dl").textContent = t("dlBw");
    el("lbl-bw-ul").textContent = t("ulBw");

    el("lbl-eco-title").textContent = t("ecoTitle");
    el("lbl-eco-badge").textContent = t("ecoBadge");
    el("tab-pac").textContent = t("tabPac");
    el("tab-ssh").textContent = t("tabSSH");
    el("tab-terminal").textContent = t("tabTerm");
    el("btn-copy-eco").textContent = t("copySnippet");
    el("btn-download-pac").textContent = t("downloadPac");

    el("lbl-server").textContent = t("lblServer");
    el("lbl-authtype").textContent = t("lblAuthType");
    el("opt-psw").textContent = t("optPsw");
    el("opt-oauth").textContent = t("optOauth");
    el("lbl-username").textContent = t("lblUser");
    el("lbl-password").textContent = t("lblPass");
    el("setup-username").placeholder = t("phUser");
    el("setup-password").placeholder = t("phPass");
    el("btn-setup-forget").textContent = t("forgetSession");
    el("btn-setup-cancel").textContent = t("cancel");
    el("btn-setup-save").textContent = t("saveConnect");

    el("mfa-title").textContent = t("mfaTitle");
    el("mfa-input").placeholder = t("mfaPlaceholder");
    el("btn-mfa-submit").textContent = t("mfaSubmit");
    el("mfa-hint").textContent = t("mfaHint");

    el("oauth-title").textContent = t("oauthTitle");
    el("btn-oauth-open").textContent = t("oauthOpen");
    el("oauth-input").placeholder = t("oauthPlaceholder");
    el("btn-oauth-submit").textContent = t("oauthSubmit");
    el("oauth-hint").textContent = t("oauthHint");
  }

  function syncFolds() {
    el("speed-body").classList.toggle("hidden", !speedExpanded);
    el("speed-chevron").classList.toggle("open", speedExpanded);
    el("btn-toggle-speed").setAttribute("aria-expanded", String(speedExpanded));

    el("eco-body").classList.toggle("hidden", !ecoExpanded);
    el("eco-chevron").classList.toggle("open", ecoExpanded);
    el("btn-toggle-eco").setAttribute("aria-expanded", String(ecoExpanded));
  }

  function renderEcosystem(state) {
    if (!state || !state.ecosystem) return;
    const tabs = document.querySelectorAll(".eco-tab");
    tabs.forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.tab === activeEcoTab);
    });
    const descMap = I18N[lang].ecoDesc;
    el("eco-desc").textContent = descMap[activeEcoTab] || descMap.pac;
    const snippet = state.ecosystem[activeEcoTab] || state.ecosystem.pac || "";
    el("eco-code").textContent = snippet;
    el("btn-download-pac").classList.toggle("hidden", activeEcoTab !== "pac");
  }

  function backendTitle(b) {
    return b === "atrust" ? "aTrust" : "EasyConnect";
  }

  function renderState(state) {
    const prevScenario = latestState ? latestState.scenario : null;
    latestState = state;

    if (state.scenario === "connected" && prevScenario !== "connected") {
      editingSetup = false;
    }

    // Header & status dot
    const dot = el("status-dot");
    dot.className = "status-dot";
    if (state.icon_state === "connected") dot.classList.add("state-connected");
    else if (state.icon_state === "in_progress") dot.classList.add("state-progress");
    else if (state.icon_state === "needs_attention") dot.classList.add("state-attention");

    el("gateway-tag").textContent = state.gateway_server || "vpn.nju.edu.cn";
    el("socks-addr").textContent = state.socks_listen || "127.0.0.1:1081";

    const bTitle = backendTitle(state.backend);
    let subtitle = "";
    switch (state.scenario) {
      case "setup": subtitle = t("statusSetup"); break;
      case "stopped": subtitle = t("statusStopped"); break;
      case "connecting": subtitle = `${bTitle} · ${t("statusConnecting")}`; break;
      case "waiting_mfa": subtitle = `${bTitle} · ${t("statusMFA")}`; break;
      case "waiting_oauth": subtitle = `${bTitle} · ${t("statusOAuth")}`; break;
      case "connected": subtitle = `${bTitle} · ${t("statusConnected")}`; break;
      case "reconnecting": subtitle = `${bTitle} · ${t("statusReconnecting")}`; break;
      case "credential_rejected": subtitle = `${bTitle} · ${t("statusAuthFailed")}`; break;
      case "transport_failed": subtitle = `${bTitle} · ${t("statusTransportFailed")}`; break;
      default: subtitle = state.scenario;
    }
    el("status-subtitle").textContent = subtitle;

    // Segmented switch
    const activeSeg = state.service_enabled ? state.backend : "off";
    ["off", "easyconnect", "atrust"].forEach((mode) => {
      const btn = el("seg-" + mode);
      btn.classList.toggle("active", activeSeg === mode);
      btn.disabled = Boolean(state.performing_action);
    });

    // Degraded card (Forced Disconnect / Credential Rejected)
    const showSetup = state.scenario === "setup" || editingSetup;
    const isDegraded = state.phase === "degraded" && !showSetup;
    const degradedCard = el("degraded-card");
    degradedCard.classList.toggle("hidden", !isDegraded);
    if (isDegraded) {
      const isCred = state.scenario === "credential_rejected";
      const isDrop = state.degraded_reason === "unexpected_disconnect";
      el("degraded-title").textContent = isCred
        ? t("degradedAuthTitle")
        : (isDrop ? t("degradedDropTitle") : t("degradedFailTitle"));
      let detailText = state.action_message || "";
      if (isDrop && lang === "zh" && (!detailText || detailText.startsWith("VPN session"))) {
        detailText = t("degradedDropDetail");
      } else if (!detailText) {
        detailText = isCred ? t("degradedAuthDetail") : t("degradedDropDetail");
      }
      el("degraded-detail").textContent = detailText;
      el("btn-degraded-primary").textContent = isCred ? t("resetCreds") : t("reconnect");
      el("btn-forget-degraded").textContent = t("forgetSession");
      el("btn-forget-degraded").classList.toggle("hidden", !(isCred && state.backend === "atrust"));
    }

    // Notice row
    const showMFA = !showSetup && state.scenario === "waiting_mfa";
    const showOAuth = !showSetup && state.scenario === "waiting_oauth";
    let noticeMsg = "";
    if (!showSetup && !isDegraded && !showMFA && !showOAuth) {
      if (state.action_message) {
        noticeMsg = state.action_message;
      } else if (state.scenario === "stopped") {
        noticeMsg = t("chooseNotice");
      }
    }
    const noticeRow = el("notice-row");
    noticeRow.classList.toggle("hidden", !noticeMsg);
    if (noticeMsg) {
      el("notice-text").textContent = noticeMsg;
      el("notice-spinner").classList.toggle("hidden", !state.performing_action);
    }

    // MFA & OAuth prompts
    el("mfa-form").classList.toggle("hidden", !showMFA);
    if (showMFA) {
      el("mfa-dest").textContent = state.mfa_destination || "";
    }
    el("oauth-form").classList.toggle("hidden", !showOAuth);

    // Setup drawer
    const setupForm = el("setup-form");
    const wasHidden = setupForm.classList.contains("hidden");
    setupForm.classList.toggle("hidden", !showSetup);
    if (showSetup) {
      el("setup-title").textContent = editingSetup ? t("resetTitle") : t("setupTitle");
      el("setup-backend-tag").textContent = bTitle;
      el("atrust-auth-wrap").classList.toggle("hidden", state.backend !== "atrust");
      el("btn-setup-cancel").classList.toggle("hidden", state.scenario === "setup" && !state.configured);
      el("btn-setup-forget").classList.toggle("hidden", !(state.backend === "atrust" && state.atrust_session_state === "saved"));
      if (wasHidden) {
        if (state.gateway_server) el("setup-server").value = state.gateway_server;
        if (state.username) el("setup-username").value = state.username;
        if (state.auth_type === "httpsOauth2") el("setup-authtype").value = "httpsOauth2";
        syncAuthTypeVisibility();
      }
    }

    // Live Traffic (shown while active/reconnecting, matching macOS DashboardView so offline/degraded panels have zero dead space)
    const tr = state.traffic || {};
    const isOnline = state.scenario === "connected" || state.scenario === "reconnecting";
    el("traffic-section").classList.toggle("hidden", !isOnline);
    if (isOnline) {
      el("val-dl-rate").textContent = formatRate(tr.download_bps || 0);
      el("val-ul-rate").textContent = formatRate(tr.upload_bps || 0);
      renderSparkline(el("poly-dl"), el("line-dl"), el("empty-dl"), tr.download_samples, 156, 44, t("sampling"));
      renderSparkline(el("poly-ul"), el("line-ul"), el("empty-ul"), tr.upload_samples, 156, 44, t("sampling"));
      el("val-totals").textContent = `↓ ${formatBytes(tr.download_bytes || 0)} · ↑ ${formatBytes(tr.upload_bytes || 0)}`;
      el("val-conns").textContent = `${tr.active_connections || 0} ${t("activeUnit")}`;
    }

    // Campus Speed Test
    const sp = state.speedtest || {};
    const sDot = el("speed-dot");
    sDot.className = "reach-dot";
    if (sp.reachability === "reachable") sDot.classList.add("ok");
    else if (sp.reachability === "slow" || sp.reachability === "probing") sDot.classList.add("warn");
    else if (sp.reachability === "failed") sDot.classList.add("err");

    el("speed-route-pill").textContent = sp.route === "direct"
      ? t("routeDirect")
      : (sp.route === "nju-connect" ? t("routeTunnel") : t("routePending"));

    const summaryParts = [];
    if (typeof sp.latency_ms === "number") summaryParts.push(`${Math.round(sp.latency_ms)} ms`);
    if (typeof sp.download_mbps === "number" && typeof sp.upload_mbps === "number") {
      summaryParts.push(`↓${Math.round(sp.download_mbps)} ↑${Math.round(sp.upload_mbps)} Mbps`);
    } else if (typeof sp.download_mbps === "number") {
      summaryParts.push(`↓${Math.round(sp.download_mbps)} Mbps`);
    }
    el("speed-summary").textContent = summaryParts.length > 0 ? summaryParts.join(" · ") : "—";

    renderSparkline(el("poly-lat"), el("line-lat"), el("empty-lat"), sp.latency_samples, 336, 38, t("noLatency"));
    el("val-lat-med").textContent = typeof sp.latency_median_ms === "number" ? `${Math.round(sp.latency_median_ms)} ms` : "—";
    el("val-lat-min").textContent = typeof sp.latency_min_ms === "number" ? `${Math.round(sp.latency_min_ms)} ms` : "—";
    el("val-lat-max").textContent = typeof sp.latency_max_ms === "number" ? `${Math.round(sp.latency_max_ms)} ms` : "—";

    const hasBw = (Array.isArray(sp.download_samples) && sp.download_samples.length > 0) ||
      (Array.isArray(sp.upload_samples) && sp.upload_samples.length > 0);
    renderSparkline(el("poly-bw-dl"), el("line-bw-dl"), el("empty-bw"), sp.download_samples, 336, 42, t("noBandwidth"));
    renderSparkline(null, el("line-bw-ul"), null, sp.upload_samples, 336, 42, "");
    if (hasBw) el("empty-bw").classList.add("hidden");

    el("val-bw-dl").textContent = typeof sp.download_mbps === "number" ? `${sp.download_mbps.toFixed(1)} Mbps` : "—";
    el("val-bw-ul").textContent = typeof sp.upload_mbps === "number" ? `${sp.upload_mbps.toFixed(1)} Mbps` : "—";
    el("val-bw-ping").textContent = typeof sp.ping_ms === "number" ? `${sp.ping_ms.toFixed(1)} ms` : "—";

    const speedRunning = sp.phase === "probing" || sp.phase === "measuring" || sp.phase === "downloading";
    const speedBtn = el("btn-speed-action");
    if (speedRunning) {
      speedBtn.textContent = t("cancelSpeed");
      speedBtn.dataset.action = "cancel";
    } else if (sp.phase === "component_required" && sp.component_ready) {
      speedBtn.textContent = t("installHelper");
      speedBtn.dataset.action = "install";
    } else {
      speedBtn.textContent = typeof sp.download_mbps === "number" ? t("retestSpeed") : t("startSpeed");
      speedBtn.dataset.action = "start";
    }

    const showSpeedMsg = sp.message && sp.phase !== "completed" && sp.phase !== "idle";
    el("speed-msg").classList.toggle("hidden", !showSpeedMsg);
    if (showSpeedMsg) el("speed-msg").textContent = sp.message;

    // Ecosystem Snippets
    renderEcosystem(state);

    // Demo Footer
    const showDemo = Boolean(state.demo_mode) && urlParams.get("nodemo") !== "1";
    el("demo-bar").classList.toggle("hidden", !showDemo);
    if (showDemo) {
      document.querySelectorAll(".demo-chip").forEach((chip) => {
        chip.classList.toggle("active", chip.dataset.demo === state.demo_scenario);
      });
    }
  }

  function syncAuthTypeVisibility() {
    const isOAuth = latestState && latestState.backend === "atrust" && el("setup-authtype").value === "httpsOauth2";
    el("password-field-wrap").classList.toggle("hidden", Boolean(isOAuth));
  }

  // Event bindings
  el("btn-lang").addEventListener("click", () => {
    lang = lang === "zh" ? "en" : "zh";
    localStorage.setItem("nju_lang", lang);
    syncStaticLabels();
    if (latestState) renderState(latestState);
  });

  el("btn-theme").addEventListener("click", () => {
    applyTheme(theme === "dark" ? "light" : "dark");
  });

  el("btn-copy-socks").addEventListener("click", () => {
    const addr = (latestState && latestState.socks_listen) || "127.0.0.1:1081";
    copyTextWithFeedback(addr, el("btn-copy-socks"), el("copy-socks-label"), () => t("copy"));
  });

  ["off", "easyconnect", "atrust"].forEach((mode) => {
    el("seg-" + mode).addEventListener("click", async () => {
      try {
        editingSetup = false;
        if (mode === "off") {
          await apiPost("/api/disconnect");
        } else {
          await apiPost("/api/connect", { backend: mode });
        }
      } catch (err) {
        if (latestState) {
          latestState.action_message = err.message;
          renderState(latestState);
        }
      }
    });
  });

  el("btn-open-setup").addEventListener("click", () => {
    editingSetup = true;
    if (latestState) renderState(latestState);
  });

  el("btn-edit-account").addEventListener("click", () => {
    editingSetup = !editingSetup;
    if (latestState) renderState(latestState);
  });

  el("btn-setup-cancel").addEventListener("click", () => {
    editingSetup = false;
    el("setup-error").classList.add("hidden");
    if (latestState) renderState(latestState);
  });

  el("setup-authtype").addEventListener("change", syncAuthTypeVisibility);

  el("setup-form").addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const errEl = el("setup-error");
    errEl.classList.add("hidden");
    const backend = (latestState && latestState.backend) || "easyconnect";
    const server = el("setup-server").value.trim() || "vpn.nju.edu.cn";
    const username = el("setup-username").value.trim();
    const authType = backend === "atrust" ? el("setup-authtype").value : "";
    const password = el("setup-password").value;
    try {
      el("setup-password").value = "";
      editingSetup = false;
      await apiPost("/api/setup", {
        backend: backend,
        server: server,
        username: username,
        auth_type: authType,
        password: password
      });
    } catch (err) {
      editingSetup = true;
      errEl.textContent = err.message;
      errEl.classList.remove("hidden");
    }
  });

  el("btn-setup-forget").addEventListener("click", async () => {
    try {
      await apiPost("/api/forget-session");
    } catch (err) {
      el("setup-error").textContent = err.message;
      el("setup-error").classList.remove("hidden");
    }
  });

  el("btn-degraded-primary").addEventListener("click", async () => {
    if (latestState && latestState.scenario === "credential_rejected") {
      editingSetup = true;
      renderState(latestState);
      return;
    }
    try {
      await apiPost("/api/retry");
    } catch (_) {}
  });

  el("btn-forget-degraded").addEventListener("click", async () => {
    try {
      await apiPost("/api/forget-session");
    } catch (_) {}
  });

  el("mfa-form").addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const input = el("mfa-input");
    const code = input.value.trim();
    if (!code) return;
    input.value = "";
    try {
      await apiPost("/api/verify-code", { code: code });
    } catch (_) {}
  });

  el("btn-oauth-open").addEventListener("click", async () => {
    try {
      await apiPost("/api/open-oauth");
    } catch (_) {
      if (latestState && latestState.oauth_login_url) {
        window.open(latestState.oauth_login_url, "_blank", "noopener,noreferrer");
      }
    }
  });

  el("oauth-form").addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const input = el("oauth-input");
    const callbackURL = input.value.trim();
    if (!callbackURL) return;
    input.value = "";
    try {
      await apiPost("/api/oauth-callback", { callback_url: callbackURL });
    } catch (_) {}
  });

  el("btn-toggle-speed").addEventListener("click", () => {
    speedExpanded = !speedExpanded;
    syncFolds();
  });

  el("btn-toggle-eco").addEventListener("click", () => {
    ecoExpanded = !ecoExpanded;
    syncFolds();
  });

  el("btn-speed-probe").addEventListener("click", async () => {
    try { await apiPost("/api/speedtest/probe"); } catch (_) {}
  });

  el("btn-speed-action").addEventListener("click", async () => {
    const action = el("btn-speed-action").dataset.action || "start";
    try {
      if (action === "cancel") await apiPost("/api/speedtest/cancel");
      else if (action === "install") await apiPost("/api/speedtest/install");
      else await apiPost("/api/speedtest/start");
    } catch (_) {}
  });

  document.querySelectorAll(".eco-tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      activeEcoTab = btn.dataset.tab || "pac";
      if (latestState) renderEcosystem(latestState);
    });
  });

  el("btn-copy-eco").addEventListener("click", () => {
    const code = el("eco-code").textContent || "";
    copyTextWithFeedback(code, el("btn-copy-eco"), null, () => t("copySnippet"));
  });

  document.querySelectorAll(".demo-chip").forEach((chip) => {
    chip.addEventListener("click", async () => {
      try {
        await apiPost("/api/demo/scenario", { scenario: chip.dataset.demo });
      } catch (_) {}
    });
  });

  syncStaticLabels();
  syncFolds();

  // Initial state fetch + live Server-Sent Events stream
  fetch("/api/state", { cache: "no-store" })
    .then((r) => (r.ok ? r.json() : Promise.reject(new Error("unauthorized"))))
    .then((snap) => renderState(snap))
    .catch(() => {});

  function connectSSE() {
    const es = new EventSource("/api/events");
    es.addEventListener("state", (ev) => {
      try {
        const snap = JSON.parse(ev.data);
        renderState(snap);
      } catch (_) {}
      if (urlParams.get("oneshot") === "1") {
        es.close();
      }
    });
    es.onerror = () => {
      es.close();
      setTimeout(connectSSE, 2000);
    };
  }
  connectSSE();
})();
