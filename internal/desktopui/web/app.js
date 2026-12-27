(function () {
  "use strict";

  const csrfMeta = document.querySelector('meta[name="nju-csrf"]');
  const CSRF_TOKEN = csrfMeta ? csrfMeta.getAttribute("content") : "";
  const urlParams = new URLSearchParams(window.location.search);
  const root = document.documentElement;
  if (urlParams.get("oneshot") === "1") root.classList.add("no-anim");

  const DEFAULT_SOCKS = "127.0.0.1:1081";

  const I18N = {
    zh: {
      more: "更多",
      account: "账号",
      themeDark: "深色",
      themeLight: "浅色",
      otherLang: "English",
      copy: "复制",
      copied: "已复制",
      backend: "连接方式",
      off: "关闭",
      status: {
        setup: "未配置",
        stopped: "未连接",
        connecting: "连接中",
        waiting_mfa: "待验证",
        waiting_oauth: "待验证",
        connected: "已连接",
        reconnecting: "重连中",
        credential_rejected: "认证失败",
        transport_failed: "已断开"
      },
      alertDrop: "连接中断",
      alertAuth: "账号或密码错误",
      alertNoPassword: "未保存密码",
      alertExpired: "会话已过期",
      alertFail: "连接失败",
      alertNoCLI: "未找到 nju-connect",
      reconnect: "重新连接",
      resetCreds: "修改密码",
      forgetSession: "清除会话",
      sessionCleared: "会话已清除",
      mfaTitle: "短信验证码",
      submit: "提交",
      oauthTitle: "统一身份认证",
      oauthOpen: "打开登录页",
      oauthPaste: "粘贴回调链接",
      done: "完成",
      server: "网关",
      authType: "登录方式",
      authPassword: "账号密码",
      username: "学号/工号",
      password: "密码",
      cancel: "取消",
      saveConnect: "保存并连接",
      traffic: "实时流量",
      sampling: "采样中",
      download: "下行",
      upload: "上行",
      conns: "连接数",
      latency: "延迟",
      probe: "探测",
      median: "中位",
      min: "最小",
      max: "最大",
      bandwidth: "带宽",
      start: "测速",
      again: "重测",
      install: "安装组件",
      noData: "暂无数据",
      unreachable: "不可达",
      needHelper: "缺少测速组件",
      needVPN: "请先连接",
      speedFailed: "测速失败",
      copyConfig: "复制分流配置",
      copyPac: "复制 PAC 地址"
    },
    en: {
      more: "More",
      account: "Account",
      themeDark: "Dark",
      themeLight: "Light",
      otherLang: "中文",
      copy: "Copy",
      copied: "Copied",
      backend: "Backend",
      off: "Off",
      status: {
        setup: "Not set up",
        stopped: "Off",
        connecting: "Connecting",
        waiting_mfa: "Verify",
        waiting_oauth: "Verify",
        connected: "Connected",
        reconnecting: "Reconnecting",
        credential_rejected: "Auth failed",
        transport_failed: "Disconnected"
      },
      alertDrop: "Connection lost",
      alertAuth: "Sign-in rejected",
      alertNoPassword: "No saved password",
      alertExpired: "Session expired",
      alertFail: "Connection failed",
      alertNoCLI: "nju-connect not found",
      reconnect: "Reconnect",
      resetCreds: "Update",
      forgetSession: "Clear session",
      sessionCleared: "Session cleared",
      mfaTitle: "SMS code",
      submit: "Submit",
      oauthTitle: "Unified sign-in",
      oauthOpen: "Open sign-in page",
      oauthPaste: "Paste callback URL",
      done: "Done",
      server: "Gateway",
      authType: "Sign-in",
      authPassword: "Password",
      username: "NJU ID",
      password: "Password",
      cancel: "Cancel",
      saveConnect: "Save & Connect",
      traffic: "Live traffic",
      sampling: "Sampling",
      download: "Down",
      upload: "Up",
      conns: "Connections",
      latency: "Latency",
      probe: "Probe",
      median: "Median",
      min: "Min",
      max: "Max",
      bandwidth: "Bandwidth",
      start: "Test",
      again: "Test again",
      install: "Install helper",
      noData: "No data",
      unreachable: "Unreachable",
      needHelper: "Helper not installed",
      needVPN: "Connect first",
      speedFailed: "Test failed",
      copyConfig: "Copy routing config",
      copyPac: "Copy PAC URL"
    }
  };

  // ---- View state -----------------------------------------------------------

  let lang = urlParams.get("lang") || readPref("nju_lang") || "zh";
  if (lang !== "en" && lang !== "zh") lang = "zh";

  // null follows the system appearance until the user picks a theme.
  let theme = urlParams.get("theme") || readPref("nju_theme");
  if (theme !== "dark" && theme !== "light") theme = null;

  const expandParam = urlParams.get("expand");
  let speedExpanded = expandParam === "speed" || expandParam === "both";

  let editingSetup = false;
  let localError = "";
  let latestState = null;

  function readPref(key) {
    try { return localStorage.getItem(key); } catch (_) { return null; }
  }

  function writePref(key, value) {
    try { localStorage.setItem(key, value); } catch (_) {}
  }

  const el = (id) => document.getElementById(id);
  const t = (key) => I18N[lang][key];

  // The stream repaints every second: write only real changes, so text
  // selections, focus and "copied" feedback survive.
  function setText(node, text) {
    if (!node.dataset.held && node.textContent !== text) node.textContent = text;
  }

  function show(node, visible) {
    node.classList.toggle("hidden", !visible);
  }

  function setDot(node, tone) {
    ["is-ok", "is-busy", "is-error"].forEach((c) => node.classList.toggle(c, c === tone));
  }

  // ---- Theme ----------------------------------------------------------------

  const systemDark = window.matchMedia("(prefers-color-scheme: dark)");
  const isDark = () => (theme ? theme === "dark" : systemDark.matches);

  function applyTheme() {
    if (theme) root.setAttribute("data-theme", theme);
    else root.removeAttribute("data-theme");
    // Chromium tints the app window's title bar with this color.
    document.querySelector('meta[name="theme-color"]').content =
      getComputedStyle(document.body).backgroundColor;
    setText(el("menu-theme"), isDark() ? t("themeLight") : t("themeDark"));
  }

  // ---- API ------------------------------------------------------------------

  async function apiPost(path, payload) {
    const res = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-NJU-CSRF": CSRF_TOKEN },
      body: JSON.stringify(payload || {})
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || "HTTP " + res.status);
    if (data && data.scenario) renderState(data);
    return data;
  }

  // Runs a user action and surfaces its failure in the notice row.
  async function act(path, payload) {
    localError = "";
    try {
      await apiPost(path, payload);
    } catch (err) {
      localError = err.message;
      rerender();
    }
  }

  function rerender() {
    if (latestState) renderState(latestState);
  }

  // ---- Formatting -----------------------------------------------------------

  function formatBytes(bytes) {
    const n = Number(bytes) || 0;
    if (n < 1024) return n.toFixed(0) + " B";
    if (n < 1024 ** 2) return (n / 1024).toFixed(1) + " KB";
    if (n < 1024 ** 3) return (n / 1024 ** 2).toFixed(1) + " MB";
    return (n / 1024 ** 3).toFixed(2) + " GB";
  }

  const formatRate = (bps) => formatBytes(bps) + "/s";
  const isNum = (v) => typeof v === "number" && Number.isFinite(v);
  const ms = (v) => (isNum(v) ? `${Math.round(v)} ms` : "—");
  const mbps = (v) => (isNum(v) ? `${Math.round(v)} Mbps` : "—");

  // Reduces a CLI error line to the reason itself: no stable token prefix, no
  // `run "…"` hint and no follow-up sentence.
  function shortReason(message) {
    return String(message || "")
      .replace(/^[a-z]+(_[a-z]+)+:\s*/, "")
      .replace(/;\s*run ".*$/, "")
      .split(/\.\s/)[0]
      .replace(/\.$/, "")
      .trim();
  }

  // ---- Charts ---------------------------------------------------------------

  const cleanSamples = (samples) =>
    (Array.isArray(samples) ? samples : []).filter((v) => isNum(v) && v >= 0);

  // Draws every series against one shared zero-based scale.
  function renderChart(series, emptyEl, emptyText) {
    const cleaned = series.map((s) => cleanSamples(s.samples));
    const peak = Math.max(1, ...cleaned.flat()) * 1.1;
    series.forEach((s, i) => {
      const { width, height } = s.line.ownerSVGElement.viewBox.baseVal;
      let samples = cleaned[i];
      if (samples.length === 1) samples = [samples[0], samples[0]];
      const points = samples.map((v, n) => {
        const x = (width * n) / (samples.length - 1);
        return `${x.toFixed(1)},${(height * (1 - v / peak)).toFixed(1)}`;
      });
      s.line.setAttribute("points", points.join(" "));
      if (s.area) {
        s.area.setAttribute("points", points.length ? [`0,${height}`, ...points, `${width},${height}`].join(" ") : "");
      }
    });
    const empty = cleaned.every((s) => s.length === 0);
    show(emptyEl, empty);
    setText(emptyEl, empty ? emptyText : "");
  }

  // ---- Copy -----------------------------------------------------------------

  async function copyText(text, btn) {
    try {
      await navigator.clipboard.writeText(text);
    } catch (_) {
      if (!legacyCopy(text)) return;
    }
    if (btn.dataset.held) return;
    const label = btn.textContent;
    btn.style.minWidth = btn.offsetWidth + "px";
    btn.textContent = t("copied");
    btn.classList.add("is-copied");
    btn.dataset.held = "1";
    setTimeout(() => {
      delete btn.dataset.held;
      btn.classList.remove("is-copied");
      btn.style.minWidth = "";
      btn.textContent = label;
      syncStaticLabels();
      rerender();
    }, 1200);
  }

  function legacyCopy(text) {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try { ok = document.execCommand("copy"); } catch (_) {}
    ta.remove();
    return ok;
  }

  // ---- Rendering ------------------------------------------------------------

  function syncStaticLabels() {
    root.lang = lang === "zh" ? "zh-CN" : "en";
    el("btn-menu").setAttribute("aria-label", t("more"));
    el("backend-switch").setAttribute("aria-label", t("backend"));
    el("oauth-input").placeholder = t("oauthPaste");
    el("oauth-input").setAttribute("aria-label", t("oauthPaste"));
    const labels = {
      "menu-account": "account",
      "menu-lang": "otherLang",
      "btn-alert-forget": "forgetSession",
      "mfa-title": "mfaTitle",
      "btn-mfa-submit": "submit",
      "oauth-title": "oauthTitle",
      "btn-oauth-open": "oauthOpen",
      "btn-oauth-submit": "done",
      "lbl-server": "server",
      "lbl-authtype": "authType",
      "opt-psw": "authPassword",
      "opt-oauth": "oauthTitle",
      "lbl-username": "username",
      "lbl-password": "password",
      "btn-setup-forget": "forgetSession",
      "btn-setup-cancel": "cancel",
      "btn-setup-save": "saveConnect",
      "lbl-traffic": "traffic",
      "lbl-dl": "download",
      "lbl-ul": "upload",
      "lbl-conns": "conns",
      "lbl-latency": "latency",
      "btn-speed-probe": "probe",
      "lbl-lat-med": "median",
      "lbl-lat-min": "min",
      "lbl-lat-max": "max",
      "lbl-bandwidth": "bandwidth",
      "lbl-bw-dl": "download",
      "lbl-bw-ul": "upload",
      "lbl-copy-config": "copyConfig",
      "menu-pac": "copyPac"
    };
    Object.keys(labels).forEach((id) => setText(el(id), t(labels[id])));
    applyTheme();
  }

  function syncFolds() {
    show(el("speed-body"), speedExpanded);
    el("btn-toggle-speed").setAttribute("aria-expanded", String(speedExpanded));
  }

  // Off plus one segment per backend the CLI advertises.
  function renderSwitch(state) {
    const box = el("backend-switch");
    const advertised = (state.catalog && state.catalog.backends) || [];
    const modes = [{ id: "off", label: t("off") }];
    (advertised.length ? advertised : [{ id: "atrust", display_name: "aTrust" }])
      .forEach((b) => modes.push({ id: b.id, label: b.display_name || b.id }));
    const active = state.service_enabled ? state.backend : "off";
    // A runtime started elsewhere may use a backend this CLI does not advertise.
    if (!modes.some((m) => m.id === active)) {
      modes.push({ id: active, label: active === "easyconnect" ? "EasyConnect" : active });
    }

    const key = modes.map((m) => m.id + "=" + m.label).join("|");
    if (box.dataset.key !== key) {
      box.dataset.key = key;
      box.replaceChildren(...modes.map((m) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "seg";
        btn.dataset.mode = m.id;
        btn.textContent = m.label;
        btn.addEventListener("click", () => {
          editingSetup = false;
          if (m.id === "off") act("/api/disconnect");
          else act("/api/connect", { backend: m.id });
        });
        return btn;
      }));
    }
    box.querySelectorAll(".seg").forEach((btn) => {
      btn.setAttribute("aria-pressed", String(btn.dataset.mode === active));
      btn.disabled = Boolean(state.performing_action);
    });
  }

  function renderHeader(state, online) {
    const tones = { connected: "is-ok", in_progress: "is-busy", needs_attention: "is-error" };
    setDot(el("status-dot"), tones[state.icon_state]);
    setText(el("status-word"), t("status")[state.scenario] || state.scenario);

    const socks = state.socks_listen || DEFAULT_SOCKS;
    const capsule = el("btn-copy-socks");
    show(capsule, online);
    setText(capsule, "SOCKS5 :" + socks.slice(socks.lastIndexOf(":") + 1));
    capsule.title = socks;
    capsule.setAttribute("aria-label", `${t("copy")} SOCKS5 ${socks}`);
  }

  function renderAlert(state, visible) {
    show(el("alert-row"), visible);
    if (!visible) return;
    const message = state.action_message || "";
    const rejected = state.degraded_reason === "credential_rejected";
    let title = t("alertFail");
    let reason = "";
    if (rejected) {
      title = message.includes("no saved VPN password") ? t("alertNoPassword") : t("alertAuth");
    } else if (state.degraded_reason === "session_expired") {
      title = t("alertExpired");
    } else if (/CLI binary was not found/.test(message)) {
      title = t("alertNoCLI");
    } else {
      if (state.degraded_reason === "unexpected_disconnect") title = t("alertDrop");
      // Only a concrete error earns a second line; the generic ones repeat the title.
      if (!/^(VPN session|Connection attempt failed|Saved aTrust session cleared)/.test(message)) {
        reason = shortReason(message);
      }
    }
    setText(el("alert-title"), title);
    setText(el("alert-reason"), reason);
    el("alert-reason").title = reason ? message : "";
    show(el("alert-reason"), Boolean(reason));

    const primary = el("btn-alert-primary");
    primary.dataset.action = rejected ? "edit" : "retry";
    setText(primary, rejected ? t("resetCreds") : t("reconnect"));
    primary.disabled = Boolean(state.performing_action);
    show(el("btn-alert-forget"),
      state.scenario === "credential_rejected" && state.backend === "atrust" && state.atrust_session_state !== "missing");
  }

  // Progress is already told by the status word, so only errors and results show.
  function renderNotice(state, contextual) {
    let text = localError;
    if (!text && !contextual && state.action_message && !state.performing_action &&
        (state.scenario === "stopped" || state.scenario === "connected")) {
      text = /^Saved aTrust session cleared/.test(state.action_message)
        ? t("sessionCleared")
        : (/…$/.test(state.action_message) ? "" : state.action_message);
    }
    show(el("notice-row"), Boolean(text));
    setText(el("notice-text"), text);
    el("notice-text").title = text;
  }

  // Shows a form and focuses its first field when it first appears.
  function toggleForm(form, visible, focusEl) {
    const appearing = visible && form.classList.contains("hidden");
    show(form, visible);
    if (appearing) focusEl.focus({ preventScroll: true });
    return appearing;
  }

  function renderSetup(state, visible) {
    const form = el("setup-form");
    if (visible && form.classList.contains("hidden")) {
      if (state.gateway_server) el("setup-server").value = state.gateway_server;
      if (state.username) el("setup-username").value = state.username;
      el("setup-authtype").value = state.auth_type === "httpsOauth2" ? "httpsOauth2" : "auth/psw";
    }
    const atrust = state.backend === "atrust";
    show(el("field-authtype"), atrust);
    show(el("btn-setup-cancel"), editingSetup);
    show(el("btn-setup-forget"), atrust && state.atrust_session_state === "saved");
    el("btn-setup-save").disabled = Boolean(state.performing_action);
    syncAuthType();
    toggleForm(form, visible, el("setup-username").value ? el("setup-password") : el("setup-username"));
    if (!visible) {
      show(el("setup-error"), false);
      el("setup-password").value = "";
    }
  }

  function syncAuthType() {
    const oauth = latestState && latestState.backend === "atrust" && el("setup-authtype").value === "httpsOauth2";
    show(el("field-password"), !oauth);
  }

  function renderTraffic(state, visible) {
    show(el("traffic-section"), visible);
    if (!visible) return;
    const tr = state.traffic || {};
    renderChart([
      { samples: tr.download_samples, line: el("line-dl"), area: el("area-dl") },
      { samples: tr.upload_samples, line: el("line-ul") }
    ], el("empty-traffic"), t("sampling"));
    setText(el("val-dl-rate"), formatRate(tr.download_bps));
    setText(el("val-dl-total"), formatBytes(tr.download_bytes));
    setText(el("val-ul-rate"), formatRate(tr.upload_bps));
    setText(el("val-ul-total"), formatBytes(tr.upload_bytes));
    setText(el("val-conns"), String(tr.active_connections || 0));
  }

  function renderSpeed(state) {
    const sp = state.speedtest || {};
    const running = ["probing", "measuring", "downloading"].includes(sp.phase);
    const tones = { reachable: "is-ok", slow: "is-busy", probing: "is-busy", failed: "is-error" };
    setDot(el("speed-dot"), running ? "is-busy" : tones[sp.reachability]);

    let summary = "";
    if (running) {
      const live = sp.active_test === "upload" ? sp.upload_mbps : sp.download_mbps;
      summary = sp.phase === "measuring" && isNum(live) ? mbps(live) : "…";
    } else if (sp.reachability === "failed") {
      summary = t("unreachable");
    } else if (isNum(sp.latency_ms)) {
      summary = ms(sp.latency_ms);
    } else if (isNum(sp.download_mbps)) {
      summary = mbps(sp.download_mbps);
    }
    setText(el("speed-summary"), summary);

    renderChart([{ samples: sp.latency_samples, line: el("line-lat"), area: el("area-lat") }],
      el("empty-lat"), t("noData"));
    setText(el("val-lat-med"), ms(sp.latency_median_ms));
    setText(el("val-lat-min"), ms(sp.latency_min_ms));
    setText(el("val-lat-max"), ms(sp.latency_max_ms));
    el("btn-speed-probe").disabled = running || sp.reachability === "probing";

    renderChart([
      { samples: sp.download_samples, line: el("line-bw-dl"), area: el("area-bw-dl") },
      { samples: sp.upload_samples, line: el("line-bw-ul") }
    ], el("empty-bw"), running ? t("sampling") : t("noData"));
    setText(el("val-bw-dl"), mbps(sp.download_mbps));
    setText(el("val-bw-ul"), mbps(sp.upload_mbps));
    setText(el("val-bw-ping"), ms(sp.ping_ms));

    const btn = el("btn-speed-action");
    const installable = sp.phase === "component_required" && sp.component_ready;
    btn.dataset.action = running ? "cancel" : (installable ? "install" : "start");
    setText(btn, running ? t("cancel")
      : (installable ? t("install") : (isNum(sp.download_mbps) ? t("again") : t("start"))));

    const problems = {
      component_required: installable ? "" : t("needHelper"),
      connection_required: t("needVPN"),
      failed: t("speedFailed")
    };
    const problem = problems[sp.phase] || "";
    show(el("speed-msg"), Boolean(problem));
    setText(el("speed-msg"), problem);
    el("speed-msg").title = problem ? (sp.message || "") : "";
  }

  function renderDemo(state) {
    const visible = Boolean(state.demo_mode) && urlParams.get("nodemo") !== "1";
    show(el("demo-bar"), visible);
    if (!visible) return;
    const current = String(state.demo_scenario || "").replace("connected_atrust", "connected");
    document.querySelectorAll(".demo-chip").forEach((chip) => {
      chip.setAttribute("aria-pressed", String(chip.dataset.demo === current));
    });
  }

  function renderState(state) {
    const previous = latestState;
    latestState = state;
    if (previous && previous.scenario !== state.scenario) {
      localError = "";
      if (state.scenario === "connected") editingSetup = false;
    }

    const setup = state.scenario === "setup" || editingSetup;
    const degraded = !setup && state.phase === "degraded";
    const mfa = !setup && state.scenario === "waiting_mfa";
    const oauth = !setup && state.scenario === "waiting_oauth";
    const online = state.scenario === "connected" || state.scenario === "reconnecting";

    renderHeader(state, online);
    renderSwitch(state);
    renderAlert(state, degraded);
    renderNotice(state, setup || degraded || mfa || oauth);
    toggleForm(el("mfa-form"), mfa, el("mfa-input"));
    setText(el("mfa-dest"), state.mfa_destination || "");
    toggleForm(el("oauth-form"), oauth, el("btn-oauth-open"));
    renderSetup(state, setup);
    renderTraffic(state, online && !setup);
    renderSpeed(state);
    renderDemo(state);
  }

  // ---- Menu -----------------------------------------------------------------

  const menu = el("menu");
  const menuBtn = el("btn-menu");

  function setMenu(open) {
    show(menu, open);
    menuBtn.setAttribute("aria-expanded", String(open));
    if (open) menu.querySelector(".menu-item").focus();
  }

  menuBtn.addEventListener("click", () => setMenu(menu.classList.contains("hidden")));
  document.addEventListener("pointerdown", (ev) => {
    if (!ev.target.closest(".menu-anchor")) setMenu(false);
  });
  menu.addEventListener("keydown", (ev) => {
    const items = [...menu.querySelectorAll(".menu-item")];
    const at = items.indexOf(document.activeElement);
    if (ev.key === "ArrowDown") items[(at + 1) % items.length].focus();
    else if (ev.key === "ArrowUp") items[(at - 1 + items.length) % items.length].focus();
    else if (ev.key === "Escape") { setMenu(false); menuBtn.focus(); }
    else if (ev.key === "Tab") { setMenu(false); return; }
    else return;
    ev.preventDefault();
  });

  el("menu-account").addEventListener("click", () => {
    setMenu(false);
    editingSetup = true;
    rerender();
  });
  el("menu-pac").addEventListener("click", async () => {
    if (!latestState) return;
    await copyText(latestState.ecosystem.pac_url, el("menu-pac"));
    // Leave "copied" readable before the menu goes.
    setTimeout(() => setMenu(false), 800);
  });
  el("menu-theme").addEventListener("click", () => {
    setMenu(false);
    theme = isDark() ? "light" : "dark";
    writePref("nju_theme", theme);
    applyTheme();
  });
  el("menu-lang").addEventListener("click", () => {
    setMenu(false);
    lang = lang === "zh" ? "en" : "zh";
    writePref("nju_lang", lang);
    syncStaticLabels();
    rerender();
  });
  systemDark.addEventListener("change", applyTheme);

  // ---- Actions --------------------------------------------------------------

  el("btn-copy-socks").addEventListener("click", () => {
    copyText((latestState && latestState.socks_listen) || DEFAULT_SOCKS, el("btn-copy-socks"));
  });
  document.querySelectorAll("[data-copy]").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (latestState) copyText(latestState.ecosystem[btn.dataset.copy], btn);
    });
  });

  el("btn-alert-primary").addEventListener("click", () => {
    if (el("btn-alert-primary").dataset.action === "edit") {
      editingSetup = true;
      rerender();
    } else {
      act("/api/retry");
    }
  });
  el("btn-alert-forget").addEventListener("click", () => act("/api/forget-session"));

  el("mfa-form").addEventListener("submit", (ev) => {
    ev.preventDefault();
    const code = el("mfa-input").value.trim();
    el("mfa-input").value = "";
    if (code) act("/api/verify-code", { code: code });
  });

  el("btn-oauth-open").addEventListener("click", async () => {
    try {
      await apiPost("/api/open-oauth");
    } catch (_) {
      const url = latestState && latestState.oauth_login_url;
      if (url) window.open(url, "_blank", "noopener,noreferrer");
    }
  });
  el("oauth-form").addEventListener("submit", (ev) => {
    ev.preventDefault();
    const callbackURL = el("oauth-input").value.trim();
    el("oauth-input").value = "";
    if (callbackURL) act("/api/oauth-callback", { callback_url: callbackURL });
  });

  function showSetupError(err) {
    editingSetup = true;
    rerender();
    setText(el("setup-error"), shortReason(err.message));
    show(el("setup-error"), true);
  }

  el("setup-authtype").addEventListener("change", syncAuthType);
  el("btn-setup-cancel").addEventListener("click", () => {
    editingSetup = false;
    rerender();
  });
  el("btn-setup-forget").addEventListener("click", async () => {
    try {
      await apiPost("/api/forget-session");
    } catch (err) {
      showSetupError(err);
    }
  });
  el("setup-form").addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const backend = (latestState && latestState.backend) || "atrust";
    const payload = {
      backend: backend,
      server: el("setup-server").value.trim() || "vpn.nju.edu.cn",
      username: el("setup-username").value.trim(),
      auth_type: backend === "atrust" ? el("setup-authtype").value : "",
      password: el("setup-password").value
    };
    el("setup-password").value = "";
    show(el("setup-error"), false);
    editingSetup = false;
    try {
      await apiPost("/api/setup", payload);
    } catch (err) {
      showSetupError(err);
    }
  });

  el("btn-toggle-speed").addEventListener("click", () => {
    speedExpanded = !speedExpanded;
    syncFolds();
  });
  el("btn-speed-probe").addEventListener("click", () => act("/api/speedtest/probe"));
  el("btn-speed-action").addEventListener("click", () => {
    act("/api/speedtest/" + (el("btn-speed-action").dataset.action || "start"));
  });
  document.querySelectorAll(".demo-chip").forEach((chip) => {
    chip.addEventListener("click", () => act("/api/demo/scenario", { scenario: chip.dataset.demo }));
  });

  // ---- Startup & window height sync ----------------------------------------

  // Keep Chromium --app windows hugged to the panel's actual content height
  // (just like macOS MenuBarExtra) so there is never an empty void below the
  // last row, and expanding speed/setup forms grows cleanly without scrolling.
  // Regular browser tabs ignore resizeTo; non-Chromium browsers are left alone.
  const panelEl = document.querySelector(".panel");
  const TARGET_INNER_WIDTH = 340;
  const MIN_INNER_HEIGHT = 176; // keeps the top-right dropdown menu unclipped
  let lastPanelHeight = 0;
  let resizeFrame = 0;

  function syncWindowSize(force) {
    if (!navigator.userAgentData || urlParams.get("oneshot") === "1" || !panelEl) return;
    const chromeW = window.outerWidth - window.innerWidth;
    const chromeH = window.outerHeight - window.innerHeight;
    if (chromeW < 0 || chromeH < 0 || chromeH > 140) return;

    const contentH = Math.ceil(panelEl.getBoundingClientRect().height);
    if (!contentH) return;
    const maxInnerH = Math.max(MIN_INNER_HEIGHT, Math.min(640, (screen.availHeight || 720) - chromeH - 48));
    const targetInnerH = Math.max(MIN_INNER_HEIGHT, Math.min(maxInnerH, contentH));

    const needsWidthShrink = window.innerWidth > 480 && !sessionStorage.getItem("nju_fitted");
    const heightChanged = contentH !== lastPanelHeight;
    if (!force && !needsWidthShrink && !heightChanged) return;

    lastPanelHeight = contentH;
    const targetInnerW = needsWidthShrink ? TARGET_INNER_WIDTH : window.innerWidth;
    if (needsWidthShrink) {
      try { sessionStorage.setItem("nju_fitted", "1"); } catch (_) {}
    }
    if (!needsWidthShrink && Math.abs(targetInnerH - window.innerHeight) <= 2) return;
    try {
      window.resizeTo(targetInnerW + chromeW, targetInnerH + chromeH);
    } catch (_) {}
  }

  function scheduleWindowSync(force) {
    if (resizeFrame) cancelAnimationFrame(resizeFrame);
    resizeFrame = requestAnimationFrame(() => {
      resizeFrame = 0;
      syncWindowSize(force);
    });
  }

  if (typeof ResizeObserver === "function" && panelEl) {
    new ResizeObserver(() => scheduleWindowSync(false)).observe(panelEl);
  }

  syncStaticLabels();
  syncFolds();
  scheduleWindowSync(true);

  fetch("/api/state", { cache: "no-store" })
    .then((r) => (r.ok ? r.json() : Promise.reject(new Error("unauthorized"))))
    .then(renderState)
    .catch(() => {});

  function connectSSE() {
    const es = new EventSource("/api/events");
    es.addEventListener("state", (ev) => {
      try { renderState(JSON.parse(ev.data)); } catch (_) {}
      if (urlParams.get("oneshot") === "1") es.close();
    });
    es.onerror = () => {
      es.close();
      setTimeout(connectSSE, 2000);
    };
  }
  connectSSE();
})();
