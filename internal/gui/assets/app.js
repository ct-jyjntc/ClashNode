import { icon, hydrateIcons } from "./icons.js";

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const navGroups = [
  {
    label: "网络",
    items: [
      ["overview", "概览", "overview"],
      ["proxies", "节点", "proxies"],
      ["profiles", "订阅", "profiles"],
    ],
  },
  {
    label: "流量",
    items: [
      ["connections", "连接", "connections"],
      ["rules", "规则", "rules"],
      ["providers", "节点源", "providers"],
    ],
  },
  {
    label: "系统",
    items: [
      ["resources", "资源", "resources"],
      ["logs", "日志", "logs"],
    ],
  },
];

const pageMeta = {
  overview: ["概览", "网络"],
  proxies: ["节点", "网络"],
  profiles: ["订阅", "网络"],
  connections: ["连接", "流量"],
  rules: ["规则", "流量"],
  providers: ["节点源", "流量"],
  resources: ["资源", "系统"],
  logs: ["日志", "系统"],
  settings: ["设置", "设置"],
};

const settingsTabs = [
  ["network", "网络"],
  ["dns", "DNS"],
  ["subscription", "订阅"],
  ["application", "应用"],
  ["advanced", "高级"],
  ["about", "关于"],
];

const statusCopy = {
  stopped: {
    title: "准备好再出发",
    description: "内核没有运行，系统和网络都保持原样。选择当前订阅后即可开始。",
    label: "未运行",
  },
  starting: {
    title: "正在建立连接",
    description: "正在校验配置并等待 mihomo 控制器就绪。",
    label: "启动中",
  },
  running: {
    title: "网络安静运行",
    description: "代理内核已经就绪，流量正按你的规则通过。",
    label: "运行中",
  },
  stopping: {
    title: "正在收起连接",
    description: "关闭内核与系统代理，稍等片刻。",
    label: "停止中",
  },
  error: {
    title: "内核需要留意",
    description: "启动或运行过程中遇到问题，可在日志页查看完整原因。",
    label: "异常",
  },
};

const proxyPrefs = (() => {
  try {
    return JSON.parse(localStorage.getItem("clashnode.proxyPrefs") || "{}");
  } catch {
    return {};
  }
})();
const sidebarHiddenPref = (() => {
  try {
    return localStorage.getItem("clashnode.sidebarHidden") === "1";
  } catch {
    return false;
  }
})();

const state = {
  snapshot: null,
  view: "overview",
  proxies: null,
  connections: null,
  closedConnections: [],
  connectionSort: "default",
  connectionTab: "active",
  connectionSamples: new Map(),
  connectionRates: new Map(),
  rules: null,
  ruleProviders: null,
  providers: null,
  geo: [],
  logs: [],
  logSeq: 0,
  logPaused: false,
  logOrder: "asc",
  logFilter: "all",
  trafficHistory: [],
  timers: [],
  queries: {
    proxies: "",
    connections: "",
    rules: "",
    providers: "",
    logs: "",
  },
  settingsSection: "network",
  addProfileOpen: false,
  draggedProfileID: null,
  openProxyGroups: new Set(),
  proxyGroupsReady: false,
  proxySort: ["default", "delay", "name"].includes(proxyPrefs.sort) ? proxyPrefs.sort : "default",
  showProxyDetails: proxyPrefs.details !== false,
  proxyDelays: {},
  proxyTesting: new Set(),
  proxyBatch: null,
  runtimeConfigText: "",
  pendingConfirm: null,
  firstState: true,
  profilesSignature: "",
  sidebarHidden: sidebarHiddenPref,
};

const viewEl = $("#view");
const navEl = $("#nav");
const modalLayer = $("#modalLayer");
const toastStack = $("#toastStack");
const settingsSub = $("#settingsSub");

document.addEventListener("DOMContentLoaded", boot);

async function boot() {
  detectPlatform();
  applySidebarState();
  renderNavigation();
  hydrateIcons();
  bindEvents();

  try {
    await refreshState();
    state.firstState = false;
    updateChrome();
    const initial = viewFromHash();
    openView(initial, true);
    window.setInterval(refreshState, 1500);
  } catch (error) {
    renderFatal(error);
  }
  requestAnimationFrame(() => document.body.classList.add("ui-ready"));
}

function detectPlatform() {
  const platform = navigator.userAgentData?.platform || navigator.platform || "";
  document.body.classList.toggle("mac", /mac/i.test(platform));
}

function applySidebarState() {
  const hidden = state.sidebarHidden;
  document.body.classList.toggle("sidebar-hidden", hidden);
  const sidebar = $(".sidebar");
  if (sidebar) sidebar.toggleAttribute("inert", hidden);
  const label = hidden ? "展开侧边栏" : "收起侧边栏";
  $$('[data-action="toggle-sidebar"]').forEach((toggle) => {
    toggle.title = label;
    toggle.setAttribute("aria-label", label);
    toggle.setAttribute("aria-pressed", String(!hidden));
  });
}

function toggleSidebar() {
  state.sidebarHidden = !state.sidebarHidden;
  try {
    localStorage.setItem("clashnode.sidebarHidden", state.sidebarHidden ? "1" : "0");
  } catch {
    // The layout still works without persistence.
  }
  applySidebarState();
  const target = state.sidebarHidden ? $(".topbar .sidebar-toggle") : $(".sidebar .sidebar-toggle");
  target?.focus();
}

function renderNavigation() {
  navEl.innerHTML = navGroups.map((group) => `
    <section class="nav-group">
      <span class="nav-group-label">${group.label}</span>
      ${group.items.map(([id, label, iconName]) => `
        <button class="nav-item" type="button" data-view="${id}">
          <span class="nav-icon">${icon(iconName)}</span>
          <span class="nav-label">${label}</span>
        </button>
      `).join("")}
    </section>
  `).join("");
  navEl.insertAdjacentHTML("afterbegin", `<span class="nav-highlight" id="navHighlight" aria-hidden="true"></span>`);
}

function bindEvents() {
  document.addEventListener("click", handleClick);
  document.addEventListener("input", handleInput);
  document.addEventListener("change", handleChange);
  document.addEventListener("submit", handleSubmit);
  document.addEventListener("keydown", handleKeydown);
  viewEl.addEventListener("dragstart", handleProfileDragStart);
  viewEl.addEventListener("dragover", handleProfileDragOver);
  viewEl.addEventListener("drop", handleProfileDrop);
  viewEl.addEventListener("dragend", clearProfileDropMarkers);
  window.addEventListener("hashchange", () => openView(viewFromHash(), true));
  window.addEventListener("resize", updateSideHighlight);
}

function handleClick(event) {
  const nav = event.target.closest("[data-view]");
  if (nav) {
    event.preventDefault();
    location.hash = `/${nav.dataset.view}`;
    return;
  }

  const section = event.target.closest("[data-settings-section]");
  if (section) {
    state.settingsSection = section.dataset.settingsSection;
    if (state.view === "settings") {
      renderSettings();
    } else {
      updateSettingsSections();
    }
    return;
  }

  const choice = event.target.closest("[data-setting-choice]");
  if (choice) {
    const group = choice.closest(".setting-choice");
    const path = group.dataset.path;
    const value = choice.dataset.value;
    $$("button", group).forEach((button) => button.classList.toggle("on", button === choice));
    const input = $(`input[data-path="${cssEscape(path)}"]`, document);
    if (input) input.value = value;
    return;
  }

  const toggle = event.target.closest("[data-setting-toggle]");
  if (toggle) {
    const next = !toggle.classList.contains("on");
    toggle.classList.toggle("on", next);
    toggle.setAttribute("aria-pressed", String(next));
    const input = $(`input[data-path="${cssEscape(toggle.dataset.path)}"]`, document);
    if (input) input.value = String(next);
    return;
  }

  if (event.target.closest("[data-close-modal]")) {
    closeModal();
    return;
  }

  const actionElement = event.target.closest("[data-action]");
  if (!actionElement) return;
  event.preventDefault();
  void runAction(actionElement, event);
}

function handleInput(event) {
  const input = event.target;
  if (input.dataset.filter === "proxies") {
    state.queries.proxies = input.value;
    filterProxyGroups();
  } else if (input.dataset.filter === "connections") {
    state.queries.connections = input.value;
    filterConnections();
  } else if (input.dataset.filter === "rules") {
    state.queries.rules = input.value;
    filterRules();
  } else if (input.dataset.filter === "providers") {
    state.queries.providers = input.value;
    filterProviders();
  } else if (input.dataset.filter === "logs") {
    state.queries.logs = input.value;
    updateLogList();
  }
}

function handleChange(event) {
  const select = event.target.closest("[data-setting-select]");
  if (select) {
    const hidden = $(`input[data-path="${cssEscape(select.dataset.path)}"]`);
    if (hidden) hidden.value = select.value;
  }
}

function handleKeydown(event) {
  if (event.key === "Escape" && !modalLayer.hidden) {
    closeModal();
  } else if ((event.key === "Enter" || event.key === " ") && event.target.closest("[data-connection-row]")) {
    event.preventDefault();
    openConnectionDetail(event.target.closest("[data-connection-row]").dataset.id);
  }
}

async function handleSubmit(event) {
  if (event.target.id === "addProfileForm") {
    event.preventDefault();
    await submitAddProfile(event.target);
  } else if (event.target.id === "editProfileForm") {
    event.preventDefault();
    await submitEditProfile(event.target);
  } else if (event.target.id === "settingsForm") {
    event.preventDefault();
    await saveSettings(event.target);
  } else if (event.target.id === "profileContentForm") {
    event.preventDefault();
    await saveProfileContent(event.target);
  } else if (event.target.id === "profileOverridesForm") {
    event.preventDefault();
    await saveProfileOverrides(event.target);
  }
}

async function runAction(element, event) {
  const action = element.dataset.action;
  try {
    switch (action) {
      case "toggle-sidebar":
        toggleSidebar();
        break;
      case "toggle-core":
        await toggleCore(element);
        break;
      case "toggle-proxy":
        await toggleSystemProxy(element);
        break;
      case "toggle-tun":
        await toggleTun(element);
        break;
      case "set-mode":
        await setMode(element.dataset.mode);
        break;
      case "reload-config":
        await withBusy(element, async () => {
          await api("/api/core/reload", { method: "POST", body: {} });
          toast("配置已重新载入", "success");
          await refreshState();
        });
        break;
      case "add-profile":
        openAddProfileSheet();
        break;
      case "import-clipboard":
        await importClipboardProfile(element);
        break;
      case "close-add-profile":
        state.addProfileOpen = false;
        renderProfiles();
        break;
      case "toggle-proxy-group":
        if (state.openProxyGroups.has(element.dataset.name)) {
          state.openProxyGroups.delete(element.dataset.name);
        } else {
          state.openProxyGroups.add(element.dataset.name);
        }
        renderProxies();
        break;
      case "pick-profile":
        await pickProfileFile(element);
        break;
      case "activate-profile":
        await activateProfile(element.dataset.id);
        break;
      case "update-profile":
        await updateProfile(element.dataset.id, element);
        break;
      case "edit-profile":
        openEditProfileModal(element.dataset.id);
        break;
      case "edit-profile-content":
        await openProfileContentModal(element.dataset.id);
        break;
      case "edit-profile-overrides":
        await openProfileOverridesModal(element.dataset.id);
        break;
      case "duplicate-profile":
        await duplicateProfile(element.dataset.id);
        break;
      case "update-all-profiles":
        await updateAllProfiles(element);
        break;
      case "delete-profile":
        openDeleteProfileConfirm(element.dataset.id);
        break;
      case "select-proxy":
        await selectProxy(element.dataset.group, element.dataset.name);
        break;
      case "test-delay":
        event.stopPropagation();
        await testDelay(element.dataset.name, element);
        break;
      case "test-all-proxies":
        await testAllProxies(element);
        break;
      case "test-proxy-group":
        await testProxyGroup(element.dataset.name, element);
        break;
      case "set-proxy-sort":
        setProxySort(element.dataset.sort);
        break;
      case "toggle-proxy-details":
        toggleProxyDetails();
        break;
      case "locate-proxy-group":
        locateProxyGroup(element.dataset.name);
        break;
      case "refresh-proxies":
        await loadProxies();
        break;
      case "refresh-connections":
        await loadConnections();
        break;
      case "set-connection-tab":
        state.connectionTab = element.dataset.tab === "closed" ? "closed" : "active";
        renderConnectionsShell();
        break;
      case "set-connection-sort":
        state.connectionSort = ["default", "upload", "download"].includes(element.dataset.sort)
          ? element.dataset.sort
          : "default";
        renderConnectionsShell();
        break;
      case "show-connection":
        openConnectionDetail(element.dataset.id);
        break;
      case "clear-closed-connections":
        state.closedConnections = [];
        updateConnectionList();
        break;
      case "refresh-rules":
        await loadRules();
        break;
      case "open-rule-providers":
        await openRuleProvidersModal();
        break;
      case "update-rule-provider":
        await updateRuleProvider(element.dataset.name, element);
        break;
      case "update-all-rule-providers":
        await updateAllRuleProviders(element);
        break;
      case "refresh-providers":
        await loadProviders();
        break;
      case "refresh-geo":
        await loadGeo();
        break;
      case "close-connection":
        await closeConnection(element.dataset.id);
        break;
      case "close-all-connections":
        openCloseAllConfirm();
        break;
      case "update-provider":
        await providerAction("update", element.dataset.name, element);
        break;
      case "update-all-providers":
        await updateAllProviders(element);
        break;
      case "healthcheck-provider":
        await providerAction("healthcheck", element.dataset.name, element);
        break;
      case "toggle-log-pause":
        state.logPaused = !state.logPaused;
        element.classList.toggle("active", state.logPaused);
        element.setAttribute("aria-pressed", String(state.logPaused));
        element.innerHTML = state.logPaused ? `${icon("play", 12)}<span>继续</span>` : `${icon("pause", 12)}<span>暂停</span>`;
        break;
      case "toggle-log-order":
        state.logOrder = state.logOrder === "asc" ? "desc" : "asc";
        updateLogOrderButton();
        updateLogList();
        break;
      case "copy-logs":
        await copyVisibleLogs();
        break;
      case "clear-logs":
        state.logs = [];
        updateLogList();
        break;
      case "set-log-filter":
        state.logFilter = element.dataset.level;
        $$(".filter-chip", viewEl).forEach((chip) => chip.classList.toggle("active", chip.dataset.level === state.logFilter));
        updateLogList();
        break;
      case "download-geo":
        await downloadGeo(element.dataset.name, element);
        break;
      case "download-all-geo":
        await downloadAllGeo(element);
        break;
      case "upgrade-geo":
        await withBusy(element, async () => {
          await api("/api/geo/upgrade", { method: "POST", body: {} });
          toast("已请求 mihomo 更新 Geo 数据", "success");
        });
        break;
      case "flush-dns":
        await withBusy(element, async () => {
          await api("/api/cache/flush?kind=dns", { method: "POST", body: {} });
          toast("DNS 缓存已清空", "success");
        });
        break;
      case "flush-fakeip":
        await withBusy(element, async () => {
          await api("/api/cache/flush?kind=fakeip", { method: "POST", body: {} });
          toast("Fake-IP 缓存已清空", "success");
        });
        break;
      case "open-data":
        await api("/api/open-data", { method: "POST", body: {} });
        break;
      case "runtime-config":
        await openRuntimeConfigModal();
        break;
      case "copy-runtime-config":
        await copyRuntimeConfig();
        break;
      case "check-update":
        await checkForUpdates(element);
        break;
      case "open-url":
        await api("/api/open-url", { method: "POST", body: { url: element.dataset.url } });
        break;
      case "copy-env":
        await copyProxyEnvironment();
        break;
      case "backup-export":
        await exportBackup(element);
        break;
      case "backup-import":
        await importBackup(element);
        break;
      case "authorize-tun":
        await withBusy(element, async () => {
          await api("/api/tun/authorize", { method: "POST", body: {} });
          toast("TUN 已获得管理员授权", "success");
          await refreshState();
        });
        break;
      case "quit-app":
        await api("/api/quit", { method: "POST", body: {} });
        break;
      case "modal-confirm":
        await confirmModal();
        break;
      case "retry-app":
        location.reload();
        break;
      case "navigate":
        location.hash = `/${element.dataset.target}`;
        break;
      default:
        break;
    }
  } catch (error) {
    toast(error.message || String(error), "error");
  }
}

async function refreshState() {
  const previous = state.snapshot;
  const next = await api("/api/state");
  state.snapshot = next;
  applyTheme(next.settings.themeMode);
  state.trafficHistory.push(next.traffic || { up: 0, down: 0 });
  if (state.trafficHistory.length > 60) state.trafficHistory.shift();

  const previousStatus = previous?.core?.status;
  if (previousStatus && previousStatus !== next.core.status && next.core.status !== "running") {
    state.trafficHistory = [];
  }
  updateChrome();
  updateProfileBadge();
  const profilesSignature = `${next.profiles.currentId}|${next.profiles.items.map((item) => `${item.id}:${item.lastUpdated}:${item.error || ""}`).join("|")}`;
  const profilesChanged = state.profilesSignature !== "" && state.profilesSignature !== profilesSignature;
  state.profilesSignature = profilesSignature;
  if (previous && previous.profiles.currentId !== next.profiles.currentId) {
    state.proxyGroupsReady = false;
    state.openProxyGroups.clear();
    state.queries.proxies = "";
  }

  if (!state.firstState && previousStatus && previousStatus !== next.core.status) {
    if (next.core.status === "running") toast("mihomo 已就绪", "success");
    if (next.core.status === "error") toast(next.core.error || "内核运行异常", "error");
  }

  const statusChanged = !previous || previous.core.status !== next.core.status || previous.core.error !== next.core.error;
  if (statusChanged && previous && ["proxies", "connections", "rules", "providers", "resources"].includes(state.view)) {
    openView(state.view, true);
    return;
  }
  if (state.view === "overview") {
    if (statusChanged && previous) {
      renderOverview();
    } else {
      updateOverviewLive();
    }
  } else if (state.view === "profiles" && profilesChanged && !state.addProfileOpen) {
    renderProfiles();
  }
}

function updateChrome() {
  if (!state.snapshot) return;
  const core = state.snapshot.core;
  const status = core.status;
  const info = statusCopy[status] || statusCopy.stopped;

  setDot($("#topDot"), status, core.error);
  $("#topStatusText").textContent = info.label;
  $("#topStatus").title = core.error || "";

  const coreButton = $("#coreButton");
  const busy = status === "starting" || status === "stopping";
  coreButton.disabled = busy;
  coreButton.classList.toggle("is-busy", busy);
  if (busy) coreButton.setAttribute("aria-busy", "true");
  else coreButton.removeAttribute("aria-busy");
  coreButton.innerHTML = busy
    ? `<span class="button-spinner"></span><span>${status === "starting" ? "启动中" : "停止中"}</span>`
    : status === "running"
      ? `${icon("stop", 14)}<span>停止内核</span>`
      : `${icon("play", 14)}<span>启动内核</span>`;

}

function applyTheme(mode) {
  if (mode === "light" || mode === "dark") {
    document.documentElement.dataset.theme = mode;
  } else {
    delete document.documentElement.dataset.theme;
  }
}

function setDot(element, status, error) {
  if (!element) return;
  element.className = `status-dot ${status === "error" ? "error" : status}`;
  element.title = error || "";
}

function updateProfileBadge() {
  const count = state.snapshot?.profiles?.items?.length || 0;
  const nav = $('[data-view="profiles"]', navEl);
  if (!nav) return;
  let badge = $(".nav-badge", nav);
  if (!badge) {
    badge = document.createElement("span");
    badge.className = "nav-badge";
    nav.append(badge);
  }
  badge.textContent = count || "";
  badge.hidden = count === 0;
}

function renderSettingsSub(view) {
  if (view !== "settings") {
    settingsSub.hidden = true;
    settingsSub.classList.remove("show");
    settingsSub.innerHTML = "";
    return;
  }
  settingsSub.hidden = false;
  settingsSub.classList.add("show");
  settingsSub.innerHTML = settingsTabs.map(([id, label]) => `
    <button type="button" data-settings-section="${id}" class="${state.settingsSection === id ? "active" : ""}">${label}</button>
  `).join("");
}

function updateSettingsSub() {
  if (state.view !== "settings") return;
  $$("button", settingsSub).forEach((button) => {
    button.classList.toggle("active", button.dataset.settingsSection === state.settingsSection);
  });
}

function updateBreadcrumb() {
  if (state.view === "settings") {
    const tab = settingsTabs.find(([id]) => id === state.settingsSection);
    $("#pageGroup").textContent = "设置";
    $("#pageTitle").textContent = tab ? tab[1] : "设置";
    return;
  }
  $("#pageGroup").textContent = pageMeta[state.view][1];
  $("#pageTitle").textContent = pageMeta[state.view][0];
}

function updateSideHighlight() {
  const highlight = $("#navHighlight");
  if (!highlight) return;
  const active = $(".nav-item.active", navEl);
  const settingsActive = state.view === "settings";
  if (!active || settingsActive) {
    highlight.style.opacity = "0";
    return;
  }
  const navRect = navEl.getBoundingClientRect();
  const activeRect = active.getBoundingClientRect();
  const top = activeRect.top - navRect.top + navEl.scrollTop;
  highlight.style.height = `${active.offsetHeight}px`;
  highlight.style.transform = `translateY(${top}px)`;
  highlight.style.opacity = "1";
}

function viewFromHash() {
  const view = location.hash.replace(/^#\/?/, "");
  return pageMeta[view] ? view : "overview";
}

function openView(view, force = false) {
  if (!pageMeta[view]) view = "overview";
  clearTimers();
  state.view = view;
  if (view !== "profiles") state.addProfileOpen = false;
  viewEl.dataset.ready = "0";
  $$(".nav-item", navEl).forEach((item) => item.classList.toggle("active", item.dataset.view === view));
  $$(".sidebar-foot .nav-item").forEach((item) => item.classList.toggle("active", item.dataset.view === view));
  renderSettingsSub(view);
  updateBreadcrumb();
  requestAnimationFrame(updateSideHighlight);

  if (!state.snapshot) return;
  switch (view) {
    case "overview":
      renderOverview();
      break;
    case "proxies":
      void loadProxies();
      break;
    case "profiles":
      renderProfiles();
      break;
    case "connections":
      void loadConnections(true);
      break;
    case "rules":
      void loadRules();
      break;
    case "providers":
      void loadProviders();
      break;
    case "resources":
      void loadGeo();
      break;
    case "logs":
      void startLogs();
      break;
    case "settings":
      renderSettings();
      break;
  }
  viewEl.dataset.ready = "1";
  viewEl.focus({ preventScroll: true });
}

function renderLoading(text = "正在读取…") {
  viewEl.innerHTML = `<section class="page"><div class="loading-state"><span class="spinner"></span><span>${esc(text)}</span></div></section>`;
}

function renderFatal(error) {
  viewEl.innerHTML = `
    <section class="page">
      <div class="card">
        <div class="empty-state">
          <span class="empty-icon">${icon("info", 22)}</span>
          <b>无法载入 ClashNode</b>
          <p>${esc(error.message || String(error))}</p>
          <button class="secondary-button" data-action="retry-app" type="button">重新载入</button>
        </div>
      </div>
    </section>`;
}

/* Overview */
function renderOverview() {
  const { core, settings, profiles } = state.snapshot;
  const info = statusCopy[core.status] || statusCopy.stopped;
  const current = profiles.items.find((item) => item.id === profiles.currentId);
  const traffic = state.snapshot.traffic || { up: 0, down: 0, upTotal: 0, downTotal: 0 };
  const busy = coreBusy();
  const headline = core.status === "error" && core.error ? core.error : current?.name || "mihomo";
  const proxyActive = core.status === "running" && core.proxyActive;
  const proxyState = !settings.systemProxy
    ? "系统代理已关闭"
    : proxyActive
      ? "系统代理已开启"
      : core.status === "running" ? "系统代理未生效" : "系统代理待启动";
  const proxyValue = !settings.systemProxy
    ? "已关闭"
    : proxyActive
      ? "已开启"
      : core.status === "running" ? "未生效" : "待启动";
  const proxyNote = !settings.systemProxy
    ? "系统网络保持直连"
    : proxyActive
      ? "流量进入本地内核"
      : core.status === "running" ? "请检查系统代理权限或日志" : "启动内核后自动配置";
  const subtitle = core.status === "error"
    ? "查看日志以定位配置或内核问题"
    : `${core.version ? `mihomo ${core.version}` : "mihomo"} · ${modeLabel(settings.mode)}模式 · 混合端口 ${settings.mixedPort}`;
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head overview-head">
        <span class="hint">${core.status === "running" ? `PID ${core.pid || "—"} · ` : ""}${proxyState}</span>
        <span class="spacer"></span>
        ${core.status === "error" ? `<button class="text-button" type="button" data-action="navigate" data-target="logs">查看日志</button>` : ""}
        ${core.status === "running" ? `<button class="text action" type="button" data-action="reload-config">重新载入</button>` : ""}
      </div>
      <div class="list">
        <div class="row overview-main">
          <span class="overview-node ${core.status}">${icon("proxies", 18)}</span>
          <div class="who">
            <div class="name">${esc(headline)}</div>
            <div class="sub">${esc(subtitle)}</div>
          </div>
          <span class="tag ${core.status === "running" ? "green" : core.status === "error" ? "red" : ""}">${info.label}</span>
        </div>
        <div class="traffic-block">
          <div class="traffic-head">
            <span class="traffic-title">实时流量</span>
            <span class="traffic-total" data-dash-total>本次 ↓ ${fmtBytes(traffic.downTotal || 0)} · ↑ ${fmtBytes(traffic.upTotal || 0)}</span>
          </div>
          <div class="traffic-rates">
            <span class="traffic-rate down">
              <span class="traffic-arrow">↓</span><span data-dash-rate="down">${fmtRate(traffic.down)}</span><small>/s</small>
            </span>
            <span class="traffic-rate up">
              <span class="traffic-arrow">↑</span><span data-dash-rate="up">${fmtRate(traffic.up)}</span><small>/s</small>
            </span>
          </div>
          <div class="traffic-chart-wrap" data-traffic-chart>${trafficChart()}</div>
        </div>
      </div>

      <div class="row-head">
        <span class="label">状态</span>
        <span class="note">${info.description}</span>
      </div>
      <div class="list stats-list">
        <div class="stat-cell">
          <div class="stat-label">当前配置</div>
          <div class="stat-value">${current ? esc(current.name) : "未选择"}</div>
          <div class="stat-note">${profiles.items.length} 份配置 · ${current ? relativeTime(current.lastUpdated) : "添加订阅后开始"}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">系统代理</div>
          <div class="stat-value">${proxyValue}</div>
          <div class="stat-note">${proxyNote}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">混合端口</div>
          <div class="stat-value">${settings.mixedPort}</div>
          <div class="stat-note">HTTP · SOCKS · ${settings.allowLan ? "局域网可访问" : "仅本机"}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">内核版本</div>
          <div class="stat-value">${core.version || "—"}</div>
          <div class="stat-note">${core.status === "running" ? `PID ${core.pid || "—"}` : "启动后显示运行信息"}</div>
        </div>
      </div>

      <div class="row-head">
        <span class="label">配置</span>
        <span class="spacer"></span>
        <button class="text-button" type="button" data-action="navigate" data-target="profiles">管理</button>
      </div>
      <div class="list">
        ${current ? `
          <div class="row overview-profile">
            <span class="row-leading">${icon("profiles", 14)}</span>
            <div class="who">
              <div class="name">${esc(current.name)}</div>
              <div class="sub">
                <span>${current.type === "url" ? safeHost(current.url) : "本地配置"}</span>
                <span class="sep"></span>
                <span>${relativeTime(current.lastUpdated)}</span>
                ${current.subscriptionInfo?.total ? `<span class="sep"></span><span>${subscriptionUsage(current)}</span>` : ""}
              </div>
            </div>
            <button class="text action" type="button" data-action="navigate" data-target="profiles">切换</button>
          </div>
        ` : `
          <div class="row overview-profile">
            <span class="row-leading">${icon("profiles", 14)}</span>
            <div class="who">
              <div class="name">还没有订阅</div>
              <div class="sub">添加 Clash / mihomo YAML 文件或订阅地址</div>
            </div>
            <button class="text action primary" type="button" data-action="add-profile">${icon("plus", 12)}添加</button>
          </div>
        `}
      </div>

      <div class="row-head">
        <span class="label">快捷控制</span>
      </div>
      <div class="list quick-list">
        <div class="row">
          <div class="who">
            <div class="name">系统代理</div>
            <div class="sub">将系统网络服务的 HTTP / HTTPS / SOCKS 指向本地内核</div>
          </div>
          <button class="switch ${settings.systemProxy ? "on green" : ""}" type="button" data-action="toggle-proxy" aria-label="切换系统代理" aria-pressed="${settings.systemProxy}" ${busy ? "disabled" : ""}></button>
        </div>
        <div class="row">
          <div class="who">
            <div class="name">TUN 模式</div>
            <div class="sub">接管全部 TCP / UDP 流量，首次使用需要管理员授权</div>
          </div>
          <button class="switch ${settings.tun ? "on green" : ""}" type="button" data-action="toggle-tun" aria-label="切换 TUN" aria-pressed="${settings.tun}" ${busy ? "disabled" : ""}></button>
        </div>
        <div class="row">
          <div class="who">
            <div class="name">路由模式</div>
            <div class="sub">规则分流、全量代理或完全直连</div>
          </div>
          <div class="seg-choice">
            ${["rule", "global", "direct"].map((mode) => `
              <button type="button" class="${settings.mode === mode ? "on" : ""}" data-action="set-mode" data-mode="${mode}" ${busy ? "disabled" : ""}>${modeLabel(mode)}</button>
            `).join("")}
          </div>
        </div>
      </div>
    </section>`;
}

function updateOverviewLive() {
  if (!state.snapshot || state.view !== "overview") return;
  const traffic = state.snapshot.traffic || {};
  const down = $('[data-dash-rate="down"]');
  const up = $('[data-dash-rate="up"]');
  if (down) down.textContent = fmtRate(traffic.down || 0);
  if (up) up.textContent = fmtRate(traffic.up || 0);
  const total = $("[data-dash-total]");
  if (total) total.textContent = `本次 ↓ ${fmtBytes(traffic.downTotal || 0)} · ↑ ${fmtBytes(traffic.upTotal || 0)}`;
  const chart = $("[data-traffic-chart]");
  if (chart) chart.innerHTML = trafficChart();
}

function trafficChart() {
  const history = state.trafficHistory.length
    ? state.trafficHistory
    : [{ down: 0, up: 0 }];
  if (!history.some((item) => (item.down || 0) > 0 || (item.up || 0) > 0)) {
    return `<div class="traffic-idle"><span>暂无流量活动</span></div>`;
  }
  const width = 600;
  const height = 58;
  const top = 5;
  const bottom = height - 1;
  const smoothed = history.map((item, index) => {
    const sample = (offset) => history[Math.max(0, Math.min(history.length - 1, index + offset))] || {};
    return {
      down: ((Number(sample(-1).down) || 0) + (Number(item.down) || 0) * 2 + (Number(sample(1).down) || 0)) / 4,
      up: ((Number(sample(-1).up) || 0) + (Number(item.up) || 0) * 2 + (Number(sample(1).up) || 0)) / 4,
    };
  });
  const max = Math.max(1, ...smoothed.map((item) => Math.max(item.down, item.up)));
  const pointsFor = (key) => smoothed.map((item, index) => ({
    x: smoothed.length === 1 ? width : (index / (smoothed.length - 1)) * width,
    y: bottom - (Math.max(0, item[key]) / max) * (bottom - top),
  }));
  const smoothPath = (points) => {
    if (!points.length) return "";
    if (points.length === 1) return `M${points[0].x.toFixed(2)},${points[0].y.toFixed(2)}`;
    let path = `M${points[0].x.toFixed(2)},${points[0].y.toFixed(2)}`;
    for (let index = 0; index < points.length - 1; index += 1) {
      const before = points[index - 1] || points[index];
      const current = points[index];
      const next = points[index + 1];
      const after = points[index + 2] || next;
      const dx = (next.x - before.x) / 6;
      const dy = (next.y - before.y) / 6;
      path += ` C${(current.x + dx).toFixed(2)},${(current.y + dy).toFixed(2)} ${(next.x - (after.x - current.x) / 6).toFixed(2)},${(next.y - (after.y - current.y) / 6).toFixed(2)} ${next.x.toFixed(2)},${next.y.toFixed(2)}`;
    }
    return path;
  };
  const downPoints = pointsFor("down");
  const upPoints = pointsFor("up");
  const downPath = smoothPath(downPoints);
  const upPath = smoothPath(upPoints);
  const areaPath = downPoints.length ? `${downPath} L${width},${bottom} L0,${bottom} Z` : "";
  const endPoint = (points, className) => {
    const point = points[points.length - 1];
    if (!point) return "";
    return `<circle class="traffic-endpoint ${className}" cx="${point.x.toFixed(2)}" cy="${point.y.toFixed(2)}" r="2.2"/>`;
  };
  return `
    <svg class="traffic-chart" viewBox="0 0 ${width} ${height}" preserveAspectRatio="none" role="img" aria-label="最近流量图">
      <defs>
        <linearGradient id="trafficDownFill" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" class="traffic-fill-start"/>
          <stop offset="100%" class="traffic-fill-end"/>
        </linearGradient>
      </defs>
      <path class="traffic-baseline" d="M0 ${bottom}H${width}"/>
      <path class="traffic-area" d="${areaPath}"/>
      <path class="traffic-line up" d="${upPath}"/>
      <path class="traffic-line down" d="${downPath}"/>
      ${endPoint(upPoints, "up")}
      ${endPoint(downPoints, "down")}
    </svg>`;
}

/* Profiles */
function renderProfiles() {
  const profiles = state.snapshot.profiles;
  const remoteCount = profiles.items.filter((item) => item.type === "url").length;
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head page-list-head">
        <span class="note">${profiles.items.length} 份 · ${profiles.currentId ? "已选择当前配置" : "尚未选择"}</span>
        <span class="spacer"></span>
        ${remoteCount > 1 ? `<button class="text-button" type="button" data-action="update-all-profiles">更新全部</button>` : ""}
        <button class="text-button" type="button" data-action="import-clipboard" title="从剪贴板导入订阅链接或 YAML">从剪贴板导入</button>
        <button class="text-button" type="button" data-action="pick-profile">从文件导入</button>
        <button class="text-button" type="button" data-action="add-profile">＋ 添加订阅</button>
      </div>
      <div class="list">
        ${profiles.items.length ? profiles.items.map(profileRow).join("") : `
          <div class="empty-state">
            <span class="empty-icon">${icon("profiles", 20)}</span>
            <b>还没有配置</b>
            <p>添加远程 Clash / mihomo 订阅或本地 YAML 文件，之后可以在这里切换。</p>
          </div>
        `}
      </div>
      ${state.addProfileOpen ? addProfileSheet() : ""}
    </section>`;
}

function profileRow(profile) {
  const selected = profile.id === state.snapshot.profiles.currentId;
  const usage = subscriptionPercent(profile);
  return `
    <div class="row profile-row ${selected ? "selected" : ""} ${profile.error ? "error" : ""}" data-profile-id="${escAttr(profile.id)}">
      <span class="profile-drag" draggable="true" title="拖动排序">${icon("more", 12)}</span>
      <button class="profile-pick" type="button" data-action="activate-profile" data-id="${profile.id}">
        <span class="row-leading">${selected ? icon("check", 13) : icon("profiles", 13)}</span>
        <div class="who">
          <div class="name">
            ${esc(profile.name)}
            <span class="tag ${profile.type === "url" ? "accent" : ""}">${profile.type === "url" ? "远程" : "本地"}</span>
            ${selected ? `<span class="tag green">当前</span>` : ""}
          </div>
          <div class="sub">
            <span>${profile.type === "url" ? safeHost(profile.url) : esc(profile.filePath || "本地配置")}</span>
            <span class="sep"></span>
            <span>${relativeTime(profile.lastUpdated)}</span>
            ${profile.subscriptionInfo?.expire ? `<span class="sep"></span><span>${formatExpiry(profile.subscriptionInfo.expire)}</span>` : ""}
            ${profile.error ? `<span class="sep"></span><span class="red">${esc(profile.error)}</span>` : ""}
          </div>
        </div>
      </button>
      <div class="profile-usage-mini">
        <div class="usage-label">
          <span>${profile.subscriptionInfo?.total ? "已用" : "流量"}</span>
          <b>${profile.subscriptionInfo?.total ? subscriptionUsage(profile) : fmtBytes((profile.subscriptionInfo?.download || 0) + (profile.subscriptionInfo?.upload || 0))}</b>
        </div>
        ${profile.subscriptionInfo?.total ? `<div class="usage-track"><div class="usage-fill" style="width:${usage}%"></div></div>` : ""}
      </div>
      <div class="row-actions">
        ${profile.type === "url" ? `<button class="icon-button small" type="button" data-action="update-profile" data-id="${profile.id}" title="更新订阅">${icon("refresh", 12)}</button>` : ""}
        <button class="icon-button small" type="button" data-action="edit-profile-content" data-id="${profile.id}" title="编辑 YAML">${icon("file", 12)}</button>
        <button class="icon-button small" type="button" data-action="edit-profile-overrides" data-id="${profile.id}" title="扩展配置">${icon("sliders", 12)}</button>
        <button class="icon-button small" type="button" data-action="duplicate-profile" data-id="${profile.id}" title="复制配置">${icon("copy", 12)}</button>
        <button class="icon-button small" type="button" data-action="edit-profile" data-id="${profile.id}" title="编辑">${icon("edit", 12)}</button>
        <button class="icon-button small" type="button" data-action="delete-profile" data-id="${profile.id}" title="删除">${icon("trash", 12)}</button>
      </div>
    </div>`;
}

function addProfileSheet() {
  return `
    <section class="add-sheet">
      <div class="row-head" style="margin:0;padding:8px 12px 0;min-height:30px">
        <span class="label">添加订阅</span>
        <span class="note" style="margin-left:6px">使用 Clash.meta User-Agent 下载并自动设为当前配置</span>
        <span class="spacer"></span>
        <button class="icon-button small" type="button" data-action="close-add-profile" title="关闭">${icon("close", 11)}</button>
      </div>
      <form id="addProfileForm" class="sheet-body">
        <div class="sheet-form-grid">
          <label class="field">
            <span>订阅地址</span>
            <input class="input" name="url" type="url" required spellcheck="false" autocomplete="off" placeholder="https://example.com/subscribe?token=…">
          </label>
          <label class="field">
            <span>显示名称</span>
            <input class="input" name="name" type="text" spellcheck="false" autocomplete="off" placeholder="可选">
          </label>
        </div>
        <div class="sheet-form-actions">
          <button class="text action" type="button" data-action="pick-profile">${icon("file", 12)}本地 YAML</button>
          <span class="spacer"></span>
          <button class="text" type="button" data-action="close-add-profile">取消</button>
          <button class="text action primary" type="submit">${icon("plus", 12)}添加订阅</button>
        </div>
      </form>
    </section>`;
}

function subscriptionPercent(profile) {
  const info = profile.subscriptionInfo;
  if (!info?.total) return 0;
  const used = (info.upload || 0) + (info.download || 0);
  return Math.min(100, Math.round((used / info.total) * 100));
}

function subscriptionUsage(profile) {
  const info = profile.subscriptionInfo;
  if (!info?.total) return "—";
  return `${fmtBytes((info.upload || 0) + (info.download || 0))} / ${fmtBytes(info.total)}`;
}

function formatExpiry(seconds) {
  const date = new Date(seconds * 1000);
  if (Number.isNaN(date.getTime())) return "有效期未知";
  return `到期 ${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function openAddProfileSheet() {
  state.addProfileOpen = true;
  if (state.view !== "profiles") {
    location.hash = "/profiles";
    return;
  }
  renderProfiles();
  setTimeout(() => $('input[name="url"]', viewEl)?.focus(), 40);
}

async function submitAddProfile(form) {
  const submit = $('button[type="submit"]', form);
  const body = {
    url: form.elements.url.value.trim(),
    name: form.elements.name.value.trim(),
  };
  try {
    await withBusy(submit, async () => {
      await api("/api/profiles/url", { method: "POST", body });
      state.addProfileOpen = false;
      await refreshState();
      openView("profiles", true);
      toast("订阅已添加", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function pickProfileFile(button) {
  try {
    await withBusy(button, async () => {
      const picked = await api("/api/profiles/pick", { method: "POST", body: {} });
      if (!picked.path) return;
      await api("/api/profiles/file", {
        method: "POST",
        body: { path: picked.path, name: basename(picked.path) },
      });
      state.addProfileOpen = false;
      await refreshState();
      location.hash = "/profiles";
      openView("profiles", true);
      toast("本地配置已导入", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function activateProfile(id) {
  try {
    await api(`/api/profiles/${encodeURIComponent(id)}/current`, { method: "POST", body: {} });
    await refreshState();
    openView("profiles", true);
    toast("当前订阅已切换", "success");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function updateProfile(id, button) {
  try {
    await withBusy(button, async () => {
      await api("/api/profiles/update", { method: "POST", body: { id } });
      await refreshState();
      if (state.view === "profiles") openView("profiles", true);
      toast("订阅已更新", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function importClipboardProfile(button) {
  try {
    await withBusy(button, async () => {
      const data = await api("/api/clipboard");
      const text = String(data.text || "").trim();
      if (!text) throw new Error("剪贴板没有可导入的配置");
      let profile;
      if (/^https?:\/\/\S+$/i.test(text)) {
        profile = await api("/api/profiles/url", { method: "POST", body: { url: text, name: "" } });
      } else {
        profile = await api("/api/profiles/clipboard", {
          method: "POST",
          body: { content: text, name: "剪贴板配置" },
        });
      }
      await refreshState();
      openView("profiles", true);
      toast(`已导入 ${profile.name || "剪贴板配置"}`, "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function openProfileContentModal(id) {
  const profile = state.snapshot.profiles.items.find((item) => item.id === id);
  if (!profile) return;
  try {
    const data = await api(`/api/profiles/${encodeURIComponent(id)}/content`);
    openModal(`
      <div class="modal-header">
        <div class="modal-header-main">
          <h3>${esc(profile.name)}</h3>
          <p>直接编辑当前订阅的 mihomo YAML。保存后会写回本地配置，运行中的内核会自动重载。</p>
        </div>
        <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
      </div>
      <form id="profileContentForm" data-id="${escAttr(profile.id)}">
        <div class="modal-body">
          <textarea class="textarea profile-yaml-editor" name="content" spellcheck="false">${esc(data.content || "")}</textarea>
        </div>
        <div class="modal-footer">
          <button class="ghost-button" type="button" data-close-modal>取消</button>
          <button class="primary-button" type="submit">保存配置</button>
        </div>
      </form>
    `, "wide");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function saveProfileContent(form) {
  const button = $('button[type="submit"]', form);
  try {
    await withBusy(button, async () => {
      await api(`/api/profiles/${encodeURIComponent(form.dataset.id)}/content`, {
        method: "PUT",
        body: { content: form.elements.content.value },
      });
      closeModal();
      await refreshState();
      openView("profiles", true);
      toast("配置已保存", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function openProfileOverridesModal(id) {
  const profile = state.snapshot.profiles.items.find((item) => item.id === id);
  if (!profile) return;
  try {
    const data = await api(`/api/profiles/${encodeURIComponent(id)}/overrides`);
    openModal(`
      <div class="modal-header">
        <div class="modal-header-main">
          <h3>${esc(profile.name)} · 扩展配置</h3>
          <p>这里的规则、节点和策略组会覆盖或补充当前订阅，并在订阅更新后继续保留。</p>
        </div>
        <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
      </div>
      <form id="profileOverridesForm" data-id="${escAttr(profile.id)}">
        <div class="modal-body">
          <textarea class="textarea profile-yaml-editor" name="content" spellcheck="false">${esc(data.content || "")}</textarea>
          <p class="modal-note">可用字段：prepend-rules、append-rules、proxies、proxy-groups、proxy-providers。留空即清除扩展配置。</p>
        </div>
        <div class="modal-footer">
          <button class="ghost-button" type="button" data-close-modal>取消</button>
          <button class="primary-button" type="submit">保存并应用</button>
        </div>
      </form>
    `, "wide");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function saveProfileOverrides(form) {
  const button = $('button[type="submit"]', form);
  try {
    await withBusy(button, async () => {
      await api(`/api/profiles/${encodeURIComponent(form.dataset.id)}/overrides`, {
        method: "PUT",
        body: { content: form.elements.content.value },
      });
      closeModal();
      await refreshState();
      openView("profiles", true);
      toast("扩展配置已保存", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function duplicateProfile(id) {
  try {
    const profile = await api("/api/profiles/duplicate", { method: "POST", body: { id } });
    await refreshState();
    openView("profiles", true);
    toast(`已创建 ${profile.name}`, "success");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function updateAllProfiles(button) {
  const ids = state.snapshot.profiles.items
    .filter((item) => item.type === "url")
    .map((item) => item.id);
  if (!ids.length) return;
  try {
    await withBusy(button, async () => {
      let cursor = 0;
      const worker = async () => {
        while (cursor < ids.length) {
          const id = ids[cursor++];
          await api("/api/profiles/update", { method: "POST", body: { id } });
        }
      };
      await Promise.all(Array.from({ length: Math.min(3, ids.length) }, () => worker()));
      await refreshState();
      openView("profiles", true);
      toast(`${ids.length} 个远程订阅已更新`, "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

function handleProfileDragStart(event) {
  const handle = event.target.closest(".profile-drag");
  if (!handle) return;
  const row = handle.closest("[data-profile-id]");
  if (!row) return;
  state.draggedProfileID = row.dataset.profileId;
  row.classList.add("dragging");
  event.dataTransfer.effectAllowed = "move";
  event.dataTransfer.setData("text/plain", row.dataset.profileId);
}

function handleProfileDragOver(event) {
  if (!state.draggedProfileID) return;
  const row = event.target.closest("[data-profile-id]");
  if (!row || row.dataset.profileId === state.draggedProfileID) return;
  event.preventDefault();
  event.dataTransfer.dropEffect = "move";
  removeProfileDropClasses();
  const rect = row.getBoundingClientRect();
  row.classList.add(event.clientY < rect.top + rect.height / 2 ? "drop-before" : "drop-after");
}

async function handleProfileDrop(event) {
  if (!state.draggedProfileID) return;
  const target = event.target.closest("[data-profile-id]");
  if (!target) return;
  event.preventDefault();
  const sourceID = state.draggedProfileID;
  const targetID = target.dataset.profileId;
  if (sourceID === targetID) {
    clearProfileDropMarkers();
    return;
  }
  const items = [...state.snapshot.profiles.items];
  const source = items.find((item) => item.id === sourceID);
  if (!source) {
    clearProfileDropMarkers();
    return;
  }
  const ids = items.map((item) => item.id).filter((id) => id !== sourceID);
  const insertAfter = target.classList.contains("drop-after");
  let index = ids.indexOf(targetID);
  if (index < 0) index = ids.length;
  if (insertAfter) index += 1;
  ids.splice(index, 0, sourceID);
  clearProfileDropMarkers();
  try {
    state.snapshot.profiles = await api("/api/profiles/reorder", { method: "POST", body: { ids } });
    openView("profiles", true);
  } catch (error) {
    toast(error.message, "error");
  }
}

function clearProfileDropMarkers() {
  state.draggedProfileID = null;
  removeProfileDropClasses();
}

function removeProfileDropClasses() {
  $$(".profile-row", viewEl).forEach((row) => {
    row.classList.remove("dragging", "drop-before", "drop-after");
  });
}

function openEditProfileModal(id) {
  const profile = state.snapshot.profiles.items.find((item) => item.id === id);
  if (!profile) return;
  openModal(`
    <div class="modal-header">
      <div class="modal-header-main">
        <h3>编辑订阅</h3>
          <p>${profile.type === "file" ? "修改名称，或将本地文件替换为远程订阅。" : "修改显示名称、订阅地址或自动更新设置。"}</p>
      </div>
      <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
    </div>
    <form id="editProfileForm" data-id="${profile.id}">
      <div class="modal-body">
        <div class="form-stack">
          <label class="field">
            <span>显示名称</span>
            <input class="input" name="name" type="text" value="${escAttr(profile.name)}" spellcheck="false">
          </label>
          <label class="field">
            <span>订阅地址</span>
            <input class="input" name="url" type="url" value="${escAttr(profile.url || "")}" spellcheck="false" placeholder="${profile.type === "file" ? "本地文件无需地址" : ""}">
          </label>
          ${profile.type === "url" ? `<div class="setting-row" style="border:0;padding:2px 0">
            <div class="setting-copy">
              <b>自动更新</b>
              <span>按设置中的更新周期刷新远程订阅。</span>
            </div>
            <button class="switch ${profile.autoUpdate ? "on green" : ""}" type="button" data-edit-toggle="autoUpdate" aria-pressed="${profile.autoUpdate}"></button>
            <input type="hidden" name="autoUpdate" value="${profile.autoUpdate}">
          </div>` : ""}
        </div>
      </div>
      <div class="modal-footer">
        <button class="ghost-button" type="button" data-close-modal>取消</button>
        <button class="primary-button" type="submit">保存修改</button>
      </div>
    </form>
  `);
  const toggle = $('[data-edit-toggle="autoUpdate"]', modalLayer);
  toggle?.addEventListener("click", () => {
    const next = !toggle.classList.contains("on");
    toggle.classList.toggle("on", next);
    const hidden = $('input[name="autoUpdate"]', modalLayer);
    if (hidden) hidden.value = String(next);
  });
}

async function submitEditProfile(form) {
  const submit = $('button[type="submit"]', form);
  const body = {
    name: form.elements.name.value.trim(),
    url: form.elements.url.value.trim(),
  };
  if (form.elements.autoUpdate) {
    body.autoUpdate = form.elements.autoUpdate.value === "true";
  }
  try {
    await withBusy(submit, async () => {
      await api(`/api/profiles/${encodeURIComponent(form.dataset.id)}`, { method: "PATCH", body });
      closeModal();
      await refreshState();
      openView("profiles", true);
      toast("订阅信息已保存", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

function openDeleteProfileConfirm(id) {
  const profile = state.snapshot.profiles.items.find((item) => item.id === id);
  if (!profile) return;
  openConfirm({
    title: "删除订阅？",
    message: `“${profile.name}”及其本地 YAML 会被删除，此操作无法撤销。`,
    confirmLabel: "删除",
    danger: true,
    onConfirm: async () => {
      await api(`/api/profiles/${encodeURIComponent(id)}`, { method: "DELETE" });
      await refreshState();
      openView("profiles", true);
      toast("订阅已删除", "success");
    },
  });
}

/* Proxies */
async function loadProxies() {
  if (state.snapshot.core.status !== "running") {
    renderCoreNeeded("启动内核后，这里会显示当前配置里的策略组和节点。");
    return;
  }
  renderLoading("正在读取节点…");
  try {
    state.proxies = await api("/api/proxies");
    const groups = visibleProxyGroups(state.proxies);
    if (!state.proxyGroupsReady && groups.length) {
      state.openProxyGroups.add(groups[0][0]);
      state.proxyGroupsReady = true;
    }
    renderProxies();
  } catch (error) {
    renderUnavailable("无法读取节点", error.message, "refresh-proxies");
  }
}

function visibleProxyGroups(proxies) {
  const all = Object.entries(proxies?.proxies || {}).filter(([, node]) => Array.isArray(node.all));
  const named = all.filter(([name]) => name !== "GLOBAL");
  return named.length ? named : all;
}

function renderProxies() {
  const proxies = state.proxies?.proxies || {};
  const groups = visibleProxyGroups(state.proxies);
  if (!groups.length) {
    renderUnavailable("还没有可用节点", "启动内核并选择一份有效订阅后，策略组会出现在这里。", "refresh-proxies");
    return;
  }
  const sortOptions = [["default", "默认"], ["delay", "延迟"], ["name", "名称"]];
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head page-list-head proxy-page-head">
        <span class="note">${groups.length} 个策略组 · 选择结果会保存到当前配置</span>
        <span class="spacer"></span>
        <div class="setting-choice proxy-sort-choice" role="group" aria-label="节点排序">
          ${sortOptions.map(([value, label]) => `
            <button class="${state.proxySort === value ? "on" : ""}" type="button" data-action="set-proxy-sort" data-sort="${value}" title="按${label}排序">${label}</button>
          `).join("")}
        </div>
        <label class="search-box proxy-search">
          ${icon("search", 13)}
          <input class="input" data-filter="proxies" type="search" value="${escAttr(state.queries.proxies)}" placeholder="名称 / delay&lt;200 / type=ss">
        </label>
        <button class="text action ${state.showProxyDetails ? "active" : ""}" type="button" data-action="toggle-proxy-details" title="显示或隐藏节点类型与协议细节">${icon("info", 12)}<span>详情</span></button>
        <button class="text action" type="button" data-action="test-all-proxies" id="testAllProxiesButton">${icon("zap", 12)}<span>全部测速</span></button>
      </div>
      ${groups.map(([name, group]) => proxyGroup(name, group, proxies)).join("")}
      <div class="proxy-filter-empty" id="proxyFilterEmpty" hidden>
        ${icon("search", 18)}
        <b>没有匹配的节点</b>
        <span>可以尝试名称、type=ss，或 delay&lt;200。</span>
      </div>
    </section>`;
  updateProxyTestControls();
  filterProxyGroups();
}

function proxyGroup(name, group, proxies) {
  const type = groupTypeLabel(group.type);
  const members = group.all || [];
  const open = state.openProxyGroups.has(name) || state.queries.proxies.trim() !== "";
  const meta = type === name ? `${members.length} 个节点` : `${type} · ${members.length}`;
  const sorted = sortProxyMembers(members, proxies);
  return `
    <div data-proxy-group data-proxy-group-name="${escAttr(name)}">
      <div class="row-head proxy-group-head">
        <button class="fold" type="button" data-action="toggle-proxy-group" data-name="${escAttr(name)}">
          <span class="chev ${open ? "open" : ""}">${icon("chevron", 11)}</span>
          <span class="label">${esc(name)}</span>
          <span class="note">${esc(meta)}</span>
        </button>
        <span class="spacer"></span>
        ${group.now ? `<span class="note">当前 ${esc(group.now)}</span>` : ""}
        <button class="icon-button small" type="button" data-action="locate-proxy-group" data-name="${escAttr(name)}" title="定位当前节点">${icon("locate", 12)}</button>
        <button class="icon-button small proxy-group-test" type="button" data-action="test-proxy-group" data-name="${escAttr(name)}" title="测试该组全部节点">${icon("zap", 12)}</button>
      </div>
      <div class="list fold-panel" data-proxy-panel ${open ? "" : "hidden"}>
        ${sorted.map((member) => proxyRow(name, group.now, member, proxies[member])).join("")}
      </div>
    </div>`;
}

function proxyRow(groupName, groupNow, name, node = {}) {
  const selected = groupNow === name;
  const testable = testableProxy(name);
  const details = state.showProxyDetails ? proxyDetailTags(node) : "";
  return `
    <div class="row proxy-row ${selected ? "selected" : ""}" data-proxy-row data-name="${escAttr(name)}" data-proxy-type="${escAttr(String(node.type || "").toLowerCase())}">
      <span class="node-check">${selected ? icon("check", 12) : ""}</span>
      <button class="proxy-pick" type="button" data-action="select-proxy" data-group="${escAttr(groupName)}" data-name="${escAttr(name)}">
        <span class="name">${esc(name)}</span>
        ${details}
      </button>
      ${delayCellHTML(name, node)}
      ${testable ? `<button class="icon-button small proxy-test" type="button" title="测试延迟"
        data-action="test-delay" data-name="${escAttr(name)}">${icon("zap", 11)}</button>` : ""}
    </div>`;
}

const proxyBuiltins = new Set(["DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE"]);

function testableProxy(name) {
  return !!name && !proxyBuiltins.has(name);
}

function proxyDelayInfo(name, node = {}) {
  if (Object.prototype.hasOwnProperty.call(state.proxyDelays, name)) {
    const known = state.proxyDelays[name];
    return state.proxyTesting.has(name) ? { ...known, testing: true } : known;
  }
  const history = Array.isArray(node.history) ? node.history : [];
  const last = history.length ? history[history.length - 1] : null;
  return {
    delay: last && Number.isFinite(Number(last.delay)) ? Number(last.delay) : null,
    testing: state.proxyTesting.has(name),
  };
}

function delayCellHTML(name, node = {}) {
  const info = proxyDelayInfo(name, node);
  if (info.testing) {
    return `<span class="delay testing" data-delay-for="${escAttr(name)}"><span class="mini-spinner"></span></span>`;
  }
  const label = info.error ? "错误" : delayText(info.delay);
  const className = `delay ${info.error ? "failed" : delayClass(info.delay)}`;
  if (!testableProxy(name)) {
    return `<span class="${className}" data-delay-for="${escAttr(name)}">—</span>`;
  }
  return `<button class="${className} proxy-delay" type="button" data-action="test-delay" data-name="${escAttr(name)}" data-delay-for="${escAttr(name)}" title="点击测试延迟">${label}</button>`;
}

function proxyDetailTags(node) {
  const tags = [];
  if (node.type) tags.push(node.type);
  if (node.udp) tags.push("UDP");
  if (node.xudp) tags.push("XUDP");
  if (node.tfo) tags.push("TFO");
  if (node.mptcp) tags.push("MPTCP");
  if (node.smux) tags.push("SMUX");
  if (!tags.length) return "";
  return `<span class="proxy-tags">${tags.map((tag) => `<span class="tag tiny">${esc(tag)}</span>`).join("")}</span>`;
}

function saveProxyPrefs() {
  try {
    localStorage.setItem("clashnode.proxyPrefs", JSON.stringify({
      sort: state.proxySort,
      details: state.showProxyDetails,
    }));
  } catch {
    // Preferences are optional.
  }
}

function setProxySort(sort) {
  if (!["default", "delay", "name"].includes(sort) || state.proxySort === sort) return;
  state.proxySort = sort;
  saveProxyPrefs();
  preserveContentScroll(renderProxies);
}

function toggleProxyDetails() {
  state.showProxyDetails = !state.showProxyDetails;
  saveProxyPrefs();
  preserveContentScroll(renderProxies);
}

function locateProxyGroup(groupName) {
  state.openProxyGroups.add(groupName);
  state.queries.proxies = "";
  preserveContentScroll(renderProxies);
  const group = [...$$("[data-proxy-group]", viewEl)].find((item) => item.dataset.proxyGroupName === groupName);
  const row = group?.querySelector(".proxy-row.selected");
  if (!row) {
    toast("该策略组还没有当前节点", "error");
    return;
  }
  row.scrollIntoView({ block: "center", behavior: "smooth" });
  row.classList.add("located");
  setTimeout(() => row.classList.remove("located"), 1200);
}

function preserveContentScroll(action) {
  const scrollTop = viewEl.scrollTop;
  action();
  viewEl.scrollTop = scrollTop;
}

function proxyDelayRank(info) {
  if (info.testing) return 3;
  if (info.error) return 2;
  if (info.delay == null) return 4;
  const delay = Number(info.delay);
  if (!Number.isFinite(delay)) return 4;
  if (delay <= 0 || delay >= 3000) return 1;
  return 0;
}

function compareProxyDelay(leftName, rightName, proxies) {
  const left = proxyDelayInfo(leftName, proxies[leftName]);
  const right = proxyDelayInfo(rightName, proxies[rightName]);
  const rank = proxyDelayRank(left) - proxyDelayRank(right);
  if (rank !== 0) return rank;
  if (proxyDelayRank(left) === 0) return Number(left.delay) - Number(right.delay);
  return 0;
}

function sortProxyMembers(members, proxies) {
  const list = [...members];
  if (state.proxySort === "name") {
    return list.sort((left, right) => left.localeCompare(right, "zh-Hans-CN", { numeric: true }));
  }
  if (state.proxySort === "delay") {
    return list.sort((left, right) => compareProxyDelay(left, right, proxies));
  }
  return list;
}

function filterProxyGroups() {
  const query = state.queries.proxies.trim();
  const spec = parseProxyFilter(query);
  const filtering = query !== "";
  let visibleTotal = 0;
  $$("[data-proxy-group]", viewEl).forEach((group) => {
    const nodes = $$("[data-proxy-row]", group);
    const groupName = group.dataset.proxyGroupName || "";
    const panel = $("[data-proxy-panel]", group);
    const chevron = $(".chev", group);
    const groupMatches = !!spec.text && !spec.delay && !spec.type && groupName.toLowerCase().includes(spec.text);
    let visible = 0;
    nodes.forEach((node) => {
      const name = node.dataset.name || "";
      const info = proxyDelayInfo(name, state.proxies?.proxies?.[name]);
      const matches = !filtering || groupMatches || proxyPassesFilter(name, node.dataset.proxyType || "", info, spec);
      node.hidden = !matches;
      if (matches) visible++;
    });
    if (panel) panel.hidden = filtering ? false : !state.openProxyGroups.has(groupName);
    if (chevron) chevron.classList.toggle("open", filtering || state.openProxyGroups.has(groupName));
    group.hidden = filtering && visible === 0 && !groupMatches;
    visibleTotal += visible;
  });
  const empty = $("#proxyFilterEmpty");
  if (empty) empty.hidden = !filtering || visibleTotal > 0;
}

function parseProxyFilter(query) {
  const text = query.trim();
  let match = text.match(/^delay\s*([=<>])\s*(timeout|error|\d+)$/i);
  if (match) return { delay: { op: match[1], value: match[2].toLowerCase() } };
  match = text.match(/^type\s*=\s*(.+)$/i);
  if (match) return { type: match[1].trim().toLowerCase() };
  return { text: text.toLowerCase() };
}

function proxyPassesFilter(name, type, info, spec) {
  if (spec.type) return String(type).toLowerCase().includes(spec.type);
  if (spec.delay) {
    const { op, value } = spec.delay;
    if (value === "error") return !!info.error;
    if (info.testing || info.delay == null) return false;
    const timeout = !info.error && (Number(info.delay) <= 0 || Number(info.delay) >= 3000);
    if (value === "timeout") return timeout;
    const delay = Number(info.delay);
    const target = Number(value);
    if (!Number.isFinite(delay) || !Number.isFinite(target)) return false;
    if (op === "=") return delay === target;
    if (op === "<") return delay <= target;
    return delay >= target;
  }
  return name.toLowerCase().includes(spec.text || "");
}

async function selectProxy(group, name) {
  try {
    await api("/api/proxies/select", { method: "POST", body: { group, name } });
    state.proxies = await api("/api/proxies");
    renderProxies();
    toast(`已切换 ${group} → ${name}`, "success");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function testDelay(name) {
  if (!testableProxy(name)) return;
  if (state.proxyBatch) {
    toast("批量测速正在进行", "error");
    return;
  }
  if (state.proxyTesting.has(name)) return;
  state.proxyTesting.add(name);
  updateProxyDelayViews(name);
  updateProxyTestControls();
  try {
    await measureProxy(name);
  } catch {
    toast(`${name} 延迟测试失败`, "error");
  } finally {
    state.proxyTesting.delete(name);
    updateProxyDelayViews(name);
    updateProxyTestControls();
    if (state.proxySort === "delay" && state.view === "proxies") {
      preserveContentScroll(renderProxies);
    }
  }
}

async function measureProxy(name) {
  try {
    const result = await api("/api/proxies/delay", { method: "POST", body: { name } });
    state.proxyDelays[name] = {
      delay: Number.isFinite(Number(result.delay)) ? Number(result.delay) : 0,
      updatedAt: Date.now(),
    };
  } catch {
    state.proxyDelays[name] = { delay: null, error: true, updatedAt: Date.now() };
  }
  updateProxyDelayViews(name);
}

function updateProxyDelayViews(name) {
  $$("[data-proxy-row]", viewEl).forEach((row) => {
    if (row.dataset.name !== name) return;
    const current = $("[data-delay-for]", row);
    if (current) current.outerHTML = delayCellHTML(name, state.proxies?.proxies?.[name]);
  });
}

function updateProxyTestControls() {
  const button = $("#testAllProxiesButton");
  if (button) {
    if (state.proxyBatch) {
      const progress = Math.round((state.proxyBatch.done / Math.max(1, state.proxyBatch.total)) * 100);
      button.disabled = true;
      button.classList.add("is-busy", "has-progress");
      button.setAttribute("aria-busy", "true");
      button.style.setProperty("--progress", `${progress}%`);
      button.innerHTML = `<span>测速 <b>${state.proxyBatch.done}</b><span class="progress-total">/${state.proxyBatch.total}</span></span>`;
    } else {
      button.disabled = false;
      button.classList.remove("is-busy", "has-progress");
      button.removeAttribute("aria-busy");
      button.style.removeProperty("--progress");
      button.innerHTML = `${icon("zap", 12)}<span>全部测速</span>`;
    }
  }
  $$('[data-action="test-proxy-group"]', viewEl).forEach((item) => {
    item.disabled = !!state.proxyBatch;
    item.classList.toggle("is-busy", !!state.proxyBatch);
    if (state.proxyBatch) item.setAttribute("aria-busy", "true");
    else item.removeAttribute("aria-busy");
    item.innerHTML = state.proxyBatch ? `<span class="mini-spinner"></span>` : icon("zap", 12);
  });
  $$('[data-action="test-delay"]', viewEl).forEach((item) => {
    item.disabled = !!state.proxyBatch;
  });
}

function collectGroupLeafNames(groupName, proxies, names = new Set(), visited = new Set()) {
  if (!groupName || visited.has(groupName)) return names;
  visited.add(groupName);
  const node = proxies[groupName];
  if (!node) return names;
  if (Array.isArray(node.all)) {
    node.all.forEach((member) => collectGroupLeafNames(member, proxies, names, visited));
  } else if (testableProxy(groupName)) {
    names.add(groupName);
  }
  return names;
}

async function testProxyGroup(groupName, button) {
  if (state.proxyBatch) {
    toast("批量测速正在进行", "error");
    return;
  }
  const proxies = state.proxies?.proxies || {};
  const names = [...collectGroupLeafNames(groupName, proxies)];
  if (!names.length) {
    toast("该策略组没有可测试节点", "error");
    return;
  }
  await runProxyTests(names, groupName, button);
}

async function testAllProxies() {
  if (state.proxyBatch) {
    toast("批量测速正在进行", "error");
    return;
  }
  const proxies = state.proxies?.proxies || {};
  const groups = visibleProxyGroups(state.proxies);
  const names = new Set();
  const visited = new Set();
  groups.forEach(([name]) => collectGroupLeafNames(name, proxies, names, visited));
  if (!names.size) {
    toast("没有可测试节点", "error");
    return;
  }
  await runProxyTests([...names], "全部节点");
}

async function runProxyTests(names, label, button) {
  const targets = [...new Set(names)].filter(testableProxy);
  if (!targets.length) {
    toast("没有可测试节点", "error");
    return;
  }
  if (state.proxyBatch) {
    toast("批量测速正在进行", "error");
    return;
  }
  state.proxyBatch = { done: 0, total: targets.length, label };
  state.proxyTesting = new Set(targets);
  updateProxyTestControls();
  updateProxyDelayViewsForAll(targets);
  let cursor = 0;
  const worker = async () => {
    while (cursor < targets.length) {
      if (state.snapshot?.core?.status !== "running") return;
      const name = targets[cursor++];
      await measureProxy(name);
      state.proxyTesting.delete(name);
      updateProxyDelayViews(name);
      if (state.proxyBatch) state.proxyBatch.done += 1;
      updateProxyTestControls();
    }
  };
  const workerCount = Math.min(6, targets.length);
  await Promise.all(Array.from({ length: workerCount }, () => worker()));
  const completed = state.proxyBatch?.done || 0;
  state.proxyTesting.clear();
  state.proxyBatch = null;
  updateProxyTestControls();
  if (state.view === "proxies") {
    preserveContentScroll(renderProxies);
  }
  toast(`${label} 测速完成 · ${completed}/${targets.length}`, "success");
}

function updateProxyDelayViewsForAll(names) {
  names.forEach((name) => updateProxyDelayViews(name));
}

/* Connections */
async function loadConnections(initial = false) {
  if (state.snapshot.core.status !== "running") {
    renderCoreNeeded("启动内核后，这里会显示当前活动连接和实时流量。");
    return;
  }
  if (initial) renderLoading("正在读取连接…");
  try {
    state.connections = await api("/api/connections");
    if (initial) {
      renderConnectionsShell();
      state.timers.push(setInterval(loadConnections, 2000));
    }
    updateConnectionList();
  } catch (error) {
    if (initial) renderUnavailable("无法读取连接", error.message, "refresh-connections");
  }
}

function renderConnectionsShell() {
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head page-list-head connection-page-head">
        <div class="setting-choice connection-tabs" role="group" aria-label="连接类型">
          <button class="${state.connectionTab === "active" ? "on" : ""}" type="button" data-action="set-connection-tab" data-tab="active">活跃</button>
          <button class="${state.connectionTab === "closed" ? "on" : ""}" type="button" data-action="set-connection-tab" data-tab="closed">已关闭</button>
        </div>
        <span class="summary-inline" id="connectionSummary"></span>
        <span class="spacer"></span>
        <div class="setting-choice connection-sort" role="group" aria-label="连接排序">
          <button class="${state.connectionSort === "default" ? "on" : ""}" type="button" data-action="set-connection-sort" data-sort="default">默认</button>
          <button class="${state.connectionSort === "upload" ? "on" : ""}" type="button" data-action="set-connection-sort" data-sort="upload">上传</button>
          <button class="${state.connectionSort === "download" ? "on" : ""}" type="button" data-action="set-connection-sort" data-sort="download">下载</button>
        </div>
        <label class="search-box">
          ${icon("search", 13)}
          <input class="input" data-filter="connections" type="search" value="${escAttr(state.queries.connections)}" placeholder="搜索域名、进程或规则">
        </label>
        ${state.connectionTab === "active"
          ? `<button class="text-button danger" type="button" data-action="close-all-connections">关闭全部</button>`
          : `<button class="text-button" type="button" data-action="clear-closed-connections">清空记录</button>`}
      </div>
      <div class="list" data-connection-list></div>
    </section>`;
  updateConnectionList();
}

function updateConnectionList() {
  const list = $("[data-connection-list]", viewEl);
  if (!list) return;
  const data = state.connections || {};
  const active = Array.isArray(data.connections) ? data.connections : [];
  updateConnectionRates(active);
  const connections = state.connectionTab === "closed" ? state.closedConnections : active;
  const sorted = sortConnections(connections);
  const summary = $("#connectionSummary", viewEl);
  if (summary) {
    if (state.connectionTab === "active") {
      summary.innerHTML = `
        <span><b>${active.length}</b> 个活动连接</span>
        <span>下行 <b>${fmtBytes(data.downloadTotal || 0)}</b></span>
        <span>上行 <b>${fmtBytes(data.uploadTotal || 0)}</b></span>`;
    } else {
      summary.innerHTML = `<span><b>${state.closedConnections.length}</b> 个已关闭连接</span><span>仅保留本次运行记录</span>`;
    }
  }
  if (!connections.length) {
    list.innerHTML = state.connectionTab === "active"
      ? `<div class="empty-state"><span class="empty-icon">${icon("connections", 22)}</span><b>当前没有连接</b><p>网络活动会自动出现在这里，并每两秒刷新一次。</p></div>`
      : `<div class="empty-state"><span class="empty-icon">${icon("connections", 22)}</span><b>没有已关闭的连接</b><p>从活跃列表关闭的连接会临时保留在这里。</p></div>`;
    return;
  }
  list.innerHTML = sorted.map(connectionRow).join("");
  filterConnections();
}

function connectionRow(item) {
  const metadata = item.metadata || {};
  const host = metadata.host || metadata.destinationIP || "未知目标";
  const process = metadata.process || metadata.processPath || "系统进程";
  const chain = Array.isArray(item.chains) && item.chains.length ? item.chains.join(" → ") : "—";
  const rule = item.rulePayload ? `${item.rule || "Rule"} · ${item.rulePayload}` : (item.rule || "—");
  const rate = state.connectionRates.get(item.id) || item._rate || { up: 0, down: 0 };
  const closed = state.connectionTab === "closed";
  const searchText = `${host} ${metadata.destinationIP || ""} ${process} ${chain} ${rule} ${metadata.network || ""}`.toLowerCase();
  return `
    <div class="connection-row ${closed ? "closed" : ""}" data-connection-row data-action="show-connection" data-id="${escAttr(item.id)}" data-search="${escAttr(searchText)}" role="button" tabindex="0" title="查看连接详情">
      <div class="connection-host">
        <b title="${escAttr(host)}">${esc(host)}</b>
        <span title="${escAttr(process)}">${esc(process)} · ${esc(metadata.network || "tcp")}</span>
      </div>
      <div class="connection-chain" title="${escAttr(chain)}">${esc(chain)}</div>
      <div><span class="tag">${esc(rule)}</span></div>
      <div class="connection-bytes">
        <span>↓ ${fmtRate(rate.down)}/s</span>
        <small>↑ ${fmtRate(rate.up)}/s · 总计 ${fmtBytes((item.download || 0) + (item.upload || 0))}</small>
      </div>
      ${closed ? `<span class="connection-closed">${icon("check", 11)} 已关闭</span>` : `<button class="icon-button small" type="button" data-action="close-connection" data-id="${escAttr(item.id)}" title="关闭连接">${icon("close", 11)}</button>`}
    </div>`;
}

function updateConnectionRates(connections) {
  const now = Date.now();
  const nextSamples = new Map();
  const nextRates = new Map();
  connections.forEach((item) => {
    const upload = Number(item.upload) || 0;
    const download = Number(item.download) || 0;
    const previous = state.connectionSamples.get(item.id);
    const elapsed = previous ? (now - previous.at) / 1000 : 0;
    nextRates.set(item.id, {
      up: previous && elapsed > 0 ? Math.max(0, (upload - previous.upload) / elapsed) : 0,
      down: previous && elapsed > 0 ? Math.max(0, (download - previous.download) / elapsed) : 0,
    });
    nextSamples.set(item.id, { upload, download, at: now });
  });
  state.connectionSamples = nextSamples;
  state.connectionRates = nextRates;
}

function connectionRate(item) {
  return state.connectionRates.get(item.id) || item._rate || { up: 0, down: 0 };
}

function sortConnections(connections) {
  const list = [...connections];
  if (state.connectionSort === "upload") {
    return list.sort((left, right) => connectionRate(right).up - connectionRate(left).up);
  }
  if (state.connectionSort === "download") {
    return list.sort((left, right) => connectionRate(right).down - connectionRate(left).down);
  }
  return list.sort((left, right) => {
    if (state.connectionTab === "closed") {
      return Number(right.closedAt || 0) - Number(left.closedAt || 0);
    }
    return connectionStartTime(right) - connectionStartTime(left);
  });
}

function connectionStartTime(item) {
  const parsed = Date.parse(item.start || "");
  return Number.isNaN(parsed) ? 0 : parsed;
}

function filterConnections() {
  const query = state.queries.connections.trim().toLowerCase();
  $$("[data-connection-row]", viewEl).forEach((row) => {
    row.hidden = query !== "" && !row.dataset.search.includes(query);
  });
}

async function closeConnection(id) {
  try {
    const active = Array.isArray(state.connections?.connections) ? state.connections.connections : [];
    await api(`/api/connections?id=${encodeURIComponent(id)}`, { method: "DELETE" });
    rememberClosedConnections(active.filter((item) => item.id === id));
    closeModal();
    await loadConnections();
  } catch (error) {
    toast(error.message, "error");
  }
}

function rememberClosedConnections(items) {
  if (!items.length) return;
  const closedAt = Date.now();
  const remembered = items.map((item) => ({
    ...item,
    closedAt,
    _rate: connectionRate(item),
  }));
  state.closedConnections = [...remembered, ...state.closedConnections]
    .filter((item, index, list) => list.findIndex((entry) => entry.id === item.id) === index)
    .slice(0, 200);
}

function openConnectionDetail(id) {
  const source = state.connectionTab === "closed"
    ? state.closedConnections
    : (Array.isArray(state.connections?.connections) ? state.connections.connections : []);
  const item = source.find((entry) => entry.id === id);
  if (!item) return;
  const metadata = item.metadata || {};
  const rate = connectionRate(item);
  const rows = [
    ["主机", metadata.host || "—"],
    ["目标地址", `${metadata.destinationIP || "—"}:${metadata.destinationPort || "—"}`],
    ["源地址", `${metadata.sourceIP || "—"}:${metadata.sourcePort || "—"}`],
    ["进程", metadata.process || "—"],
    ["进程路径", metadata.processPath || "—"],
    ["网络 / 类型", `${metadata.network || "—"} / ${metadata.type || "—"}`],
    ["规则", item.rule || "—"],
    ["规则内容", item.rulePayload || "—"],
    ["链路", Array.isArray(item.chains) && item.chains.length ? item.chains.join(" → ") : "—"],
    ["连接时间", item.start ? new Date(item.start).toLocaleString("zh-CN") : "—"],
    ["当前速度", `↓ ${fmtRate(rate.down)}/s · ↑ ${fmtRate(rate.up)}/s`],
    ["累计流量", `↓ ${fmtBytes(item.download || 0)} · ↑ ${fmtBytes(item.upload || 0)}`],
    ["连接 ID", item.id],
  ];
  openModal(`
    <div class="modal-header">
      <div class="modal-header-main">
        <h3>${esc(metadata.host || metadata.destinationIP || "连接详情")}</h3>
        <p>${state.connectionTab === "closed" ? "该连接已关闭，仅保留本次运行记录。" : "查看连接元数据与当前代理链路。"}</p>
      </div>
      <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
    </div>
    <div class="modal-body">
      <div class="connection-detail-list">
        ${rows.map(([label, value]) => `<div class="connection-detail-row"><span>${esc(label)}</span><b title="${escAttr(value)}">${esc(value)}</b></div>`).join("")}
      </div>
    </div>
    <div class="modal-footer">
      <button class="ghost-button" type="button" data-close-modal>关闭</button>
      ${state.connectionTab === "active" ? `<button class="primary-button danger" type="button" data-action="close-connection" data-id="${escAttr(item.id)}">断开此连接</button>` : ""}
    </div>
  `);
}

function openCloseAllConfirm() {
  openConfirm({
    title: "关闭全部连接？",
    message: "所有当前活动连接会立即断开，内核会按需重新建立连接。",
    confirmLabel: "全部关闭",
    danger: true,
    onConfirm: async () => {
      const active = Array.isArray(state.connections?.connections) ? state.connections.connections : [];
      await api("/api/connections", { method: "DELETE" });
      rememberClosedConnections(active);
      await loadConnections();
      toast("活动连接已关闭", "success");
    },
  });
}

/* Rules */
async function loadRules() {
  if (state.snapshot.core.status !== "running") {
    renderCoreNeeded("启动内核后会读取当前配置的规则列表。");
    return;
  }
  renderLoading("正在读取规则…");
  try {
    state.rules = await api("/api/rules");
    renderRules();
  } catch (error) {
    renderUnavailable("无法读取规则", error.message, "refresh-rules");
  }
}

function renderRules() {
  const rules = Array.isArray(state.rules?.rules) ? state.rules.rules : [];
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head page-list-head">
        <span class="note">${rules.length} 条</span>
        <span class="spacer"></span>
        <button class="text-button" type="button" data-action="open-rule-providers">规则集</button>
        <label class="search-box">
          ${icon("search", 13)}
          <input class="input" data-filter="rules" type="search" value="${escAttr(state.queries.rules)}" placeholder="搜索规则类型、内容或策略">
        </label>
      </div>
      <div class="list">
        ${rules.length ? rules.map((rule, index) => `
          <div class="row" data-rule-row data-search="${escAttr(`${rule.type} ${rule.payload} ${rule.proxy}`.toLowerCase())}">
            <span class="row-leading mono">${String(index + 1).padStart(2, "0")}</span>
            <div class="who">
              <div class="name"><span class="tag accent">${esc(rule.type || "RULE")}</span> <span class="mono">${esc(rule.payload || "—")}</span></div>
              <div class="sub">→ ${esc(rule.proxy || "—")}</div>
            </div>
          </div>
        `).join("") : `<div class="empty-state"><span class="empty-icon">${icon("rules", 22)}</span><b>暂无规则</b><p>启动内核后会从当前配置读取规则列表。</p></div>`}
      </div>
    </section>`;
  filterRules();
}

function filterRules() {
  const query = state.queries.rules.trim().toLowerCase();
  $$("[data-rule-row]", viewEl).forEach((row) => {
    row.hidden = query !== "" && !row.dataset.search.includes(query);
  });
}

async function loadRuleProviders() {
  state.ruleProviders = await api("/api/rule-providers");
  return state.ruleProviders;
}

async function openRuleProvidersModal() {
  openModal(`
    <div class="modal-header">
      <div class="modal-header-main">
        <h3>规则集</h3>
        <p>查看当前配置引用的 rule-providers，并更新远程规则数据。</p>
      </div>
      <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
    </div>
    <div class="modal-body"><div class="loading-state"><span class="spinner"></span><span>正在读取规则集…</span></div></div>
  `, "wide");
  try {
    await loadRuleProviders();
    renderRuleProvidersModal();
  } catch (error) {
    closeModal();
    toast(error.message, "error");
  }
}

function renderRuleProvidersModal() {
  const providers = Object.entries(state.ruleProviders?.providers || {});
  openModal(`
    <div class="modal-header">
      <div class="modal-header-main">
        <h3>规则集</h3>
        <p>${providers.length} 个远程规则集。只更新数据，不修改当前订阅。</p>
      </div>
      <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
    </div>
    <div class="modal-body">
      <div class="list provider-modal-list">
        ${providers.length ? providers.map(([name, provider]) => {
          const count = provider.ruleCount ?? (Array.isArray(provider.rules) ? provider.rules.length : null);
          const updated = provider.updatedAt ? relativeTime(provider.updatedAt) : "尚未更新";
          return `
            <div class="row provider-modal-row">
              <span class="row-leading">${icon("rules", 14)}</span>
              <div class="who">
                <div class="name">${esc(name)} <span class="tag">${esc(provider.behavior || provider.vehicleType || "rule")}</span></div>
                <div class="sub"><span>${count == null ? "数量未知" : `${count} 条`}</span><span class="sep"></span><span>${esc(updated)}</span></div>
              </div>
              <button class="icon-button small" type="button" data-action="update-rule-provider" data-name="${escAttr(name)}" title="更新规则集">${icon("refresh", 12)}</button>
            </div>`;
        }).join("") : `<div class="empty-state"><span class="empty-icon">${icon("rules", 22)}</span><b>没有规则集</b><p>当前配置没有引用外部 rule-providers。</p></div>`}
      </div>
    </div>
    <div class="modal-footer">
      <button class="ghost-button" type="button" data-close-modal>关闭</button>
      ${providers.length ? `<button class="primary-button" type="button" data-action="update-all-rule-providers">更新全部</button>` : ""}
    </div>
  `, "wide");
}

async function updateRuleProvider(name, button) {
  try {
    await withBusy(button, async () => {
      await api("/api/rule-providers/update", { method: "POST", body: { name } });
      await loadRuleProviders();
      renderRuleProvidersModal();
      toast(`${name} 已更新`, "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function updateAllRuleProviders(button) {
  const names = Object.keys(state.ruleProviders?.providers || {});
  if (!names.length) return;
  try {
    await withBusy(button, async () => {
      let cursor = 0;
      const worker = async () => {
        while (cursor < names.length) {
          const name = names[cursor++];
          await api("/api/rule-providers/update", { method: "POST", body: { name } });
        }
      };
      await Promise.all(Array.from({ length: Math.min(3, names.length) }, () => worker()));
      await loadRuleProviders();
      renderRuleProvidersModal();
      toast(`${names.length} 个规则集已更新`, "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

/* Providers */
async function loadProviders() {
  if (state.snapshot.core.status !== "running") {
    renderCoreNeeded("启动内核后会显示 proxy-providers 及其健康状态。");
    return;
  }
  renderLoading("正在读取节点源…");
  try {
    state.providers = await api("/api/providers");
    renderProviders();
  } catch (error) {
    renderUnavailable("无法读取节点源", error.message, "refresh-providers");
  }
}

function renderProviders() {
  const providers = Object.entries(state.providers?.providers || {});
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head page-list-head">
        <span class="note">${providers.length} 个</span>
        <span class="spacer"></span>
        ${providers.length ? `<button class="text-button" type="button" data-action="update-all-providers">全部更新</button>` : ""}
        <label class="search-box">
          ${icon("search", 13)}
          <input class="input" data-filter="providers" type="search" value="${escAttr(state.queries.providers)}" placeholder="查找节点提供者">
        </label>
      </div>
      <div class="list">
        ${providers.length ? providers.map(([name, provider]) => providerRow(name, provider)).join("") : `
          <div class="empty-state"><span class="empty-icon">${icon("providers", 22)}</span><b>没有远程节点源</b><p>配置里没有 proxy-providers，或内核尚未启动。</p></div>
        `}
      </div>
    </section>`;
}

function providerRow(name, provider) {
  const count = provider.proxies ? Object.keys(provider.proxies).length : 0;
  const updated = provider.updatedAt ? relativeTime(provider.updatedAt) : "未知更新时间";
  const type = provider.vehicleType || provider.type || "provider";
  return `
    <div class="row" data-provider-row data-search="${escAttr(`${name} ${type}`.toLowerCase())}">
      <span class="row-leading">${icon("server", 14)}</span>
      <div class="who">
        <div class="name">${esc(name)} <span class="tag">${esc(type)}</span></div>
        <div class="sub"><span>${count} 个节点</span><span class="sep"></span><span>${updated}</span></div>
      </div>
      <div class="row-actions visible">
        <button class="icon-button small" type="button" data-action="update-provider" data-name="${escAttr(name)}" title="更新 Provider">${icon("refresh", 12)}</button>
        <button class="icon-button small" type="button" data-action="healthcheck-provider" data-name="${escAttr(name)}" title="健康检查">${icon("zap", 12)}</button>
      </div>
    </div>`;
}

function filterProviders() {
  const query = state.queries.providers.trim().toLowerCase();
  $$("[data-provider-row]", viewEl).forEach((row) => {
    row.hidden = query !== "" && !row.dataset.search.includes(query);
  });
}

async function providerAction(kind, name, button) {
  try {
    await withBusy(button, async () => {
      await api(`/api/providers/${kind}`, { method: "POST", body: { name } });
      toast(kind === "update" ? `${name} 已更新` : `${name} 健康检查完成`, "success");
      await loadProviders();
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function updateAllProviders(button) {
  const names = Object.keys(state.providers?.providers || {});
  if (!names.length) return;
  try {
    await withBusy(button, async () => {
      let cursor = 0;
      const worker = async () => {
        while (cursor < names.length) {
          const name = names[cursor++];
          await api("/api/providers/update", { method: "POST", body: { name } });
        }
      };
      await Promise.all(Array.from({ length: Math.min(3, names.length) }, () => worker()));
      await loadProviders();
      toast(`${names.length} 个节点源已更新`, "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

/* Logs */
async function startLogs() {
  state.logs = [];
  state.logSeq = 0;
  state.logPaused = false;
  renderLogsShell();
  await pollLogs();
  state.timers.push(setInterval(() => {
    if (!state.logPaused) void pollLogs();
  }, 1200));
}

async function pollLogs() {
  try {
    const data = await api(`/api/logs?after=${state.logSeq}`);
    if (Array.isArray(data.items) && data.items.length) {
      state.logs.push(...data.items.map(normalizeLogItem));
      if (state.logs.length > 600) state.logs = state.logs.slice(-600);
      updateLogList();
    }
    state.logSeq = Math.max(state.logSeq, data.seq || 0);
  } catch {
    // Keep the page alive while the app is shutting down.
  }
}

function normalizeLogItem(line) {
  const raw = String(line.payload || "");
  let type = String(line.type || "info").toLowerCase();
  let message = raw;
  let displayTime = line.time;

  const timeMatch = raw.match(/\btime="([^"]+)"/);
  if (timeMatch) {
    displayTime = timeMatch[1];
  }
  const levelMatch = raw.match(/\blevel=(\w+)/i);
  if (levelMatch) {
    type = levelMatch[1].toLowerCase();
  }
  const msgMatch = raw.match(/\bmsg="((?:\\.|[^"\\])*)"/);
  if (msgMatch) {
    message = msgMatch[1].replace(/\\"/g, '"').replace(/\\n/g, "\n");
  } else {
    message = raw
      .replace(/\btime="[^"]*"\s*/g, "")
      .replace(/\blevel=\w+\s*/gi, "")
      .replace(/\bmsg=/gi, "")
      .trim();
  }

  return {
    ...line,
    type,
    message: message || raw || "—",
    displayTime,
  };
}

function renderLogsShell() {
  viewEl.innerHTML = `
    <section class="page">
      <div class="logs-layout">
        <div class="row-head page-list-head" style="margin-top:4px;margin-bottom:0">
          <span class="note">mihomo 运行记录</span>
          <span class="spacer"></span>
          <div class="filter-chips">
            ${["all", "info", "warning", "error", "debug"].map((level) => `
              <button class="filter-chip ${state.logFilter === level ? "active" : ""}" type="button" data-action="set-log-filter" data-level="${level}">${level === "all" ? "全部" : level}</button>
            `).join("")}
          </div>
          <label class="search-box" style="width:min(220px,34vw)">
            ${icon("search", 13)}
            <input class="input" data-filter="logs" type="search" value="${escAttr(state.queries.logs)}" placeholder="筛选日志">
          </label>
          <button class="text action" type="button" data-action="toggle-log-order" id="logOrderButton" title="切换日志顺序">${state.logOrder === "asc" ? icon("sort", 12) + "正序" : icon("sort", 12) + "倒序"}</button>
          <button class="text action" type="button" data-action="toggle-log-pause" id="logPauseButton">${icon("pause", 12)}暂停</button>
          <button class="text-button" type="button" data-action="copy-logs">${icon("copy", 12)}复制</button>
          <button class="text-button" type="button" data-action="clear-logs">清空</button>
        </div>
        <div class="log-viewport" data-log-list></div>
      </div>
    </section>`;
  updateLogList();
}

function updateLogList() {
  const list = $("[data-log-list]", viewEl);
  if (!list) return;
  const wasNearBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 70;
  const query = state.queries.logs.trim().toLowerCase();
  const items = state.logs.filter((line) => {
    if (state.logFilter !== "all" && String(line.type).toLowerCase() !== state.logFilter) return false;
    return !query || String(line.message || line.payload).toLowerCase().includes(query);
  });
  const ordered = state.logOrder === "desc" ? [...items].reverse() : items;
  if (!ordered.length) {
    list.innerHTML = `<div class="empty-state"><span class="empty-icon">${icon("logs", 22)}</span><b>没有匹配的日志</b><p>内核启动、配置校验和异常信息会显示在这里。</p></div>`;
    return;
  }
  list.innerHTML = ordered.map((line) => `
    <div class="log-line">
      <span class="log-time">${formatLogTime(line.displayTime || line.time)}</span>
      <span class="log-level ${escAttr(String(line.type).toLowerCase())}">${esc(String(line.type || "info"))}</span>
      <span class="log-message">${esc(line.message || line.payload || "")}</span>
    </div>
  `).join("");
  if (state.logOrder === "asc" && wasNearBottom) list.scrollTop = list.scrollHeight;
}

function updateLogOrderButton() {
  const button = $("#logOrderButton");
  if (!button) return;
  button.innerHTML = `${icon("sort", 12)}${state.logOrder === "asc" ? "正序" : "倒序"}`;
  button.title = state.logOrder === "asc" ? "当前正序，点击切换倒序" : "当前倒序，点击切换正序";
}

async function copyVisibleLogs() {
  const query = state.queries.logs.trim().toLowerCase();
  const items = state.logs.filter((line) => {
    if (state.logFilter !== "all" && String(line.type).toLowerCase() !== state.logFilter) return false;
    return !query || String(line.message || line.payload).toLowerCase().includes(query);
  });
  if (!items.length) {
    toast("没有可复制的日志", "error");
    return;
  }
  const text = items.map((line) => `[${formatLogTime(line.displayTime || line.time)}] [${line.type}] ${line.message || line.payload || ""}`).join("\n");
  try {
    await api("/api/clipboard", { method: "POST", body: { text } });
    toast(`已复制 ${items.length} 条日志`, "success");
  } catch (error) {
    toast(error.message, "error");
  }
}

/* Resources */
async function loadGeo() {
  renderLoading("正在读取资源…");
  try {
    state.geo = await api("/api/geo");
    renderResources();
  } catch (error) {
    renderUnavailable("无法读取资源", error.message, "refresh-geo");
  }
}

function renderResources() {
  const running = state.snapshot.core.status === "running";
  viewEl.innerHTML = `
    <section class="page">
      <div class="row-head page-list-head">
        <span class="label">Geo 数据</span>
        <span class="note">用于规则匹配与地理位置识别</span>
        <span class="spacer"></span>
        <button class="text-button" type="button" data-action="download-all-geo">全部下载</button>
      </div>
      <div class="list">${state.geo.map(geoRow).join("")}</div>
      <div class="row-head"><span class="label">维护</span></div>
      <div class="list quick-list">
        <div class="row">
          <div class="who"><div class="name">通过内核更新 Geo</div><div class="sub">请求 mihomo 重新下载并加载 Geo 资源。</div></div>
          <button class="text action" type="button" data-action="upgrade-geo" ${running ? "" : "disabled"}>${icon("refresh", 11)}更新</button>
        </div>
        <div class="row">
          <div class="who"><div class="name">清空 DNS 缓存</div><div class="sub">域名解析异常或切换订阅后可以尝试。</div></div>
          <button class="text action" type="button" data-action="flush-dns" ${running ? "" : "disabled"}>清空</button>
        </div>
        <div class="row">
          <div class="who"><div class="name">清空 Fake-IP 缓存</div><div class="sub">重置 Fake-IP 映射，不影响订阅配置。</div></div>
          <button class="text action" type="button" data-action="flush-fakeip" ${running ? "" : "disabled"}>清空</button>
        </div>
        <div class="row">
          <div class="who"><div class="name">打开数据目录</div><div class="sub">查看配置、订阅、内核与日志数据。</div></div>
          <button class="text action" type="button" data-action="open-data">${icon("folderOpen", 11)}打开</button>
        </div>
      </div>
    </section>`;
}

function geoRow(file) {
  return `
    <div class="row" data-geo-row data-name="${escAttr(file.name)}">
      <span class="resource-icon">${icon("resources", 15)}</span>
      <div class="who">
        <div class="name mono">${esc(file.name)}</div>
        <div class="sub">${file.exists ? `${fmtBytes(file.size)} · ${relativeTime(file.mtime)}` : "尚未下载"}</div>
      </div>
      <button class="icon-button small" type="button" data-action="download-geo" data-name="${escAttr(file.name)}" title="${file.exists ? "重新下载" : "下载"}">${icon("download", 13)}</button>
    </div>`;
}

async function downloadGeo(name, button) {
  try {
    await withBusy(button, async () => {
      await api("/api/geo/download", { method: "POST", body: { name } });
      toast(`${name} 下载完成`, "success");
      await loadGeo();
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function downloadAllGeo(button) {
  try {
    await withBusy(button, async () => {
      await api("/api/geo/download", { method: "POST", body: { all: true } });
      toast("Geo 资源已更新", "success");
      await loadGeo();
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

/* Settings */
function renderSettings() {
  const settings = state.snapshot.settings;
  const tab = settingsTabs.find(([id]) => id === state.settingsSection) || settingsTabs[0];
  const showSave = state.settingsSection !== "about";
  let content = "";
  switch (state.settingsSection) {
    case "dns":
      content = settingsDNS(settings);
      break;
    case "subscription":
      content = settingsSubscription(settings);
      break;
    case "application":
      content = settingsApplication(settings);
      break;
    case "advanced":
      content = settingsAdvanced(settings);
      break;
    case "about":
      content = settingsAbout();
      break;
    default:
      content = settingsNetwork(settings);
  }
  viewEl.innerHTML = `
    <section class="page">
      <form id="settingsForm">
        <div class="settings-mobile-tabs">
          ${settingsTabs.map(([id, label]) => `
            <button class="${state.settingsSection === id ? "active" : ""}" type="button" data-settings-section="${id}">${label}</button>
          `).join("")}
        </div>
        <div class="row-head settings-head">
          <span class="note">${settingsSectionHint(tab[0])}</span>
        </div>
        <div class="list settings-list">${content}</div>
        ${showSave ? `
          <div class="settings-save">
            <span class="toolbar-copy">部分网络设置保存后会重启内核。</span>
            <span class="spacer"></span>
            <button class="text action primary" type="submit" id="saveSettingsButton">保存设置</button>
          </div>
        ` : ""}
      </form>
    </section>`;
  updateSettingsSections();
}

function settingsNetwork(settings) {
  return `
    ${settingRow("路由模式", "规则模式按规则分流；全局模式使用单一出口；直连模式绕过代理。", choiceControl("mode", settings.mode, [
      ["rule", "规则"], ["global", "全局"], ["direct", "直连"],
    ]))}
    ${settingRow("混合端口", "HTTP、HTTPS 与 SOCKS 共用此端口。", inputControl("number", "mixedPort", settings.mixedPort))}
    ${settingRow("允许局域网", "让同一网络内的设备使用本机的 HTTP / SOCKS 代理。", toggleControl("allowLan", settings.allowLan))}
    ${settingRow("IPv6", "写入 mihomo 配置并允许 IPv6 流量。", toggleControl("ipv6", settings.ipv6))}
    ${settingRow("系统代理", "启动内核后自动配置系统网络服务。", toggleControl("systemProxy", settings.systemProxy, true))}
    ${settingRow("TUN 模式", "创建虚拟网卡接管全部流量，需要管理员授权。", toggleControl("tun", settings.tun, true))}
    ${settingRow("测试地址", "节点延迟与网络可用性检查使用的目标 URL。", inputControl("url", "testUrl", settings.testUrl, "wide"), { wide: true })}
    ${settingRow("TUN 授权", "首次开启或更新内核后，可能需要重新授权。", `
      <button class="text action" type="button" data-action="authorize-tun">${icon("shield", 12)}立即授权</button>
    `)}
  `;
}

function settingsDNS(settings) {
  return `
    ${settingRow("启用 DNS", "由 mihomo 接管域名解析。", toggleControl("dns.enable", settings.dns.enable, true))}
    ${settingRow("覆盖订阅 DNS", "忽略订阅配置中的 DNS 段，始终使用这里的设置。", toggleControl("dns.overrideProfile", settings.dns.overrideProfile))}
    ${settingRow("增强模式", "Fake-IP 速度快，Redir-Host 更接近传统解析。", choiceControl("dns.enhancedMode", settings.dns.enhancedMode, [
      ["fake-ip", "Fake-IP"], ["redir-host", "Redir-Host"], ["normal", "Normal"],
    ]))}
    ${settingRow("Fake-IP 网段", "默认 198.18.0.1/16，通常无需修改。", inputControl("text", "dns.fakeIpRange", settings.dns.fakeIpRange))}
    ${settingRow("默认 DNS", "用于解析 DNS 服务器地址，每行一个。", textareaControl("dns.defaultNameserver", settings.dns.defaultNameserver), { wide: true, multiline: true })}
    ${settingRow("主 DNS", "常规域名解析服务器，每行一个。", textareaControl("dns.nameserver", settings.dns.nameserver), { wide: true, multiline: true })}
    ${settingRow("Fallback DNS", "用于避免污染的回退 DNS，留空则不启用。", textareaControl("dns.fallback", settings.dns.fallback), { wide: true, multiline: true })}
  `;
}

function settingsSubscription(settings) {
  return `
    ${settingRow("自动更新周期", "0 表示关闭自动更新；远程订阅会按此周期刷新。", inputControl("number", "autoUpdateHours", settings.autoUpdateHours))}
    ${settingRow("全局 User-Agent", "部分服务商根据 UA 返回不同配置，建议保留 Clash.meta 标识。", inputControl("text", "globalUa", settings.globalUa, "wide"), { wide: true })}
    ${settingRow("代理绕过列表", "系统代理不会接管的域名或网段，每行一个。", textareaControl("bypassDomains", settings.bypassDomains), { wide: true, multiline: true })}
  `;
}

function settingsApplication(settings) {
  return `
    ${settingRow("外观", "跟随系统，或固定为浅色 / 深色。", choiceControl("themeMode", settings.themeMode || "system", [
      ["system", "跟随系统"], ["light", "浅色"], ["dark", "深色"],
    ]))}
    ${settingRow("菜单栏实时速率", "在 macOS 菜单栏图标旁显示当前上传和下载速度。", toggleControl("showTrayTitle", settings.showTrayTitle))}
    ${settingRow("自动启动内核", "ClashNode 启动后自动拉起 mihomo。", toggleControl("autoStartCore", settings.autoStartCore))}
    ${settingRow("登录时启动", "把 ClashNode 注册为当前用户的登录项。", toggleControl("startOnLaunch", settings.startOnLaunch))}
    ${settingRow("显示窗口快捷键", "全局快捷键，例如 CmdOrCtrl+Shift+V；留空表示关闭。", inputControl("text", "hotkeys.showWindow", settings.hotkeys.showWindow, "wide"), { wide: true })}
    ${settingRow("启停内核快捷键", "在任意应用中启动或停止 mihomo；留空表示关闭。", inputControl("text", "hotkeys.toggleCore", settings.hotkeys.toggleCore, "wide"), { wide: true })}
    ${settingRow("系统代理快捷键", "快速切换系统代理；留空表示关闭。", inputControl("text", "hotkeys.toggleSystemProxy", settings.hotkeys.toggleSystemProxy, "wide"), { wide: true })}
    ${settingRow("TUN 快捷键", "快速切换 TUN 模式；首次开启仍会请求授权。", inputControl("text", "hotkeys.toggleTun", settings.hotkeys.toggleTun, "wide"), { wide: true })}
    ${settingRow("复制代理环境变量", "把当前混合端口对应的 HTTP / SOCKS 环境变量写入剪贴板。", `
      <button class="text action" type="button" data-action="copy-env">${icon("copy", 12)}复制</button>
    `)}
    ${settingRow("打开数据目录", "配置、订阅、内核与缓存都保存在本机。", `
      <button class="text action" type="button" data-action="open-data">${icon("folderOpen", 12)}打开</button>
    `)}
    ${settingRow("导出本地备份", "把设置、订阅索引和订阅 YAML 打包成 ZIP。", `
      <button class="text action" type="button" data-action="backup-export">${icon("download", 12)}导出</button>
    `)}
    ${settingRow("导入本地备份", "恢复备份前会自动保存当前配置快照。", `
      <button class="text action" type="button" data-action="backup-import">${icon("upload", 12)}导入</button>
    `)}
    ${settingRow("退出 ClashNode", "停止内核并关闭系统代理。", `
      <button class="text action" type="button" data-action="quit-app">退出应用</button>
    `)}
  `;
}

function settingsAdvanced(settings) {
  return `
    ${settingRow("日志级别", "控制 mihomo 运行日志的详细程度。", selectControl("logLevel", settings.logLevel, [
      ["silent", "Silent"], ["error", "Error"], ["warning", "Warning"], ["info", "Info"], ["debug", "Debug"],
    ]))}
    ${settingRow("统一延迟", "按完整握手时间统计延迟，通常更接近实际体验。", toggleControl("unifiedDelay", settings.unifiedDelay))}
    ${settingRow("TCP 并发", "对同一域名并发尝试多个地址，改善部分网络环境的连接速度。", toggleControl("tcpConcurrent", settings.tcpConcurrent))}
    ${settingRow("保持连接", "mihomo TCP keep-alive 间隔，单位为秒。", inputControl("number", "keepAliveInterval", settings.keepAliveInterval))}
    ${settingRow("进程匹配", "控制规则里 PROCESS-NAME / PROCESS-PATH 的查找策略。", selectControl("findProcessMode", settings.findProcessMode, [
      ["off", "关闭"], ["strict", "严格"], ["always", "始终"],
    ]))}
    ${settingRow("Geo 数据模式", "memconservative 占用更少内存，standard 加载更快。", selectControl("geodataLoader", settings.geodataLoader, [
      ["memconservative", "省内存"], ["standard", "标准"],
    ]))}
    ${settingRow("外部控制器", "mihomo REST / WebSocket 控制地址，默认只监听回环地址。", inputControl("text", "externalController", settings.externalController, "wide"), { wide: true })}
    ${settingRow("运行时配置", "查看 mihomo 当前实际加载的配置，便于排查订阅覆盖与端口设置。", `
      <button class="text action" type="button" data-action="runtime-config">${icon("file", 12)}查看</button>
    `)}
    ${settingRow("HTTP 端口", "额外 HTTP 代理端口，0 表示不启用。", inputControl("number", "ports.port", settings.ports.port))}
    ${settingRow("SOCKS 端口", "额外 SOCKS 代理端口，0 表示不启用。", inputControl("number", "ports.socksPort", settings.ports.socksPort))}
    ${settingRow("重定向端口", "Linux REDIRECT 透明代理端口，0 表示不启用。", inputControl("number", "ports.redirPort", settings.ports.redirPort))}
    ${settingRow("TProxy 端口", "Linux TPROXY 透明代理端口，0 表示不启用。", inputControl("number", "ports.tproxyPort", settings.ports.tproxyPort))}
    ${settingRow("GeoIP 数据地址", "下载 geoip.dat 或 mihomo GeoIP 数据时使用。", inputControl("url", "geoxUrl.geoip", settings.geoxUrl.geoip, "wide"), { wide: true })}
    ${settingRow("GeoSite 数据地址", "下载 geosite.dat 时使用。", inputControl("url", "geoxUrl.geosite", settings.geoxUrl.geosite, "wide"), { wide: true })}
    ${settingRow("MMDB 数据地址", "下载 country.mmdb / GeoIP 数据库时使用。", inputControl("url", "geoxUrl.mmdb", settings.geoxUrl.mmdb, "wide"), { wide: true })}
    ${settingRow("ASN 数据地址", "下载 ASN 数据库时使用。", inputControl("url", "geoxUrl.asn", settings.geoxUrl.asn, "wide"), { wide: true })}
  `;
}

function settingsAbout() {
  const snapshot = state.snapshot;
  return `
    <div class="row">
      <span class="row-leading" style="color:var(--accent);background:var(--accent-soft);border:0">${icon("proxies", 15)}</span>
      <div class="who">
        <div class="name">ClashNode</div>
        <div class="sub">Go + Wails · 系统 WebView · mihomo ${snapshot.core.version || ""}</div>
      </div>
    </div>
    ${settingRow("应用版本", "当前 ClashNode 构建版本。", `<span class="row-trailing">v${esc(snapshot.appVersion)}</span>`)}
    ${settingRow("应用更新", "从 GitHub Releases 检查正式版本。", `
      <button class="text action" type="button" data-action="check-update">${icon("arrowUp", 12)}检查</button>
    `)}
    ${settingRow("运行平台", "构建目标与当前架构。", `<span class="row-trailing">${esc(snapshot.platform)} / ${esc(snapshot.arch)}</span>`)}
    ${settingRow("内核状态", "mihomo 当前状态与运行信息。", `<span class="row-trailing">${statusCopy[snapshot.core.status]?.label || snapshot.core.status}${snapshot.core.version ? ` · ${esc(snapshot.core.version)}` : ""}</span>`)}
    ${settingRow("配置路径", "运行配置的完整路径。", `<span class="row-trailing mono" title="${escAttr(snapshot.configPath)}">${esc(shortPath(snapshot.configPath))}</span>`)}
    ${settingRow("数据目录", "订阅、配置、缓存和内核所在的文件夹。", `
      <button class="text action" type="button" data-action="open-data">${icon("folderOpen", 12)}打开</button>
    `)}
  `;
}

function settingRow(label, description, control, options = {}) {
  const rowClass = ["setting-row", options.multiline ? "multiline" : ""].filter(Boolean).join(" ");
  const controlClass = ["setting-control", options.wide ? "wide" : ""].filter(Boolean).join(" ");
  return `
    <div class="${rowClass}">
      <div class="setting-copy"><b>${label}</b><span>${description}</span></div>
      <div class="${controlClass}">${control}</div>
    </div>`;
}

function toggleControl(path, value, green = false) {
  return `
    <div class="setting-choice" data-path="${escAttr(path)}">
      <button type="button" class="${!value ? "on" : ""}" data-setting-choice data-value="false">关闭</button>
      <button type="button" class="${value ? "on" : ""}" data-setting-choice data-value="true">开启</button>
    </div>
    <input type="hidden" data-path="${escAttr(path)}" data-kind="bool" value="${!!value}">`;
}

function choiceControl(path, value, options) {
  return `
    <div class="setting-choice" data-path="${escAttr(path)}">
      ${options.map(([option, label]) => `
        <button type="button" class="${String(value) === option ? "on" : ""}" data-setting-choice data-value="${escAttr(option)}">${label}</button>
      `).join("")}
    </div>
    <input type="hidden" data-path="${escAttr(path)}" value="${escAttr(value)}">`;
}

function selectControl(path, value, options) {
  return `
    <select class="select" data-path="${escAttr(path)}" data-kind="string">
      ${options.map(([option, label]) => `<option value="${escAttr(option)}" ${String(value) === option ? "selected" : ""}>${esc(label)}</option>`).join("")}
    </select>`;
}

function inputControl(type, path, value, size = "narrow") {
  return `<input class="input" data-path="${escAttr(path)}" data-kind="${type === "number" ? "number" : "string"}" type="${type}" value="${escAttr(value ?? "")}" style="${size === "wide" ? "max-width:100%" : ""}">`;
}

function textareaControl(path, values) {
  const rows = Math.max(3, Math.min(9, (values || []).length || 3));
  return `<textarea class="textarea" rows="${rows}" data-path="${escAttr(path)}" data-kind="lines">${esc((values || []).join("\n"))}</textarea>`;
}

function kv(label, value, mono = false) {
  return `<div class="kv"><span>${label}</span><b class="${mono ? "mono" : ""}" title="${escAttr(value)}">${esc(value)}</b></div>`;
}

function updateSettingsSections() {
  updateSettingsSub();
  updateBreadcrumb();
}

async function saveSettings(form) {
  const button = $("#saveSettingsButton", form);
  if (coreBusy()) {
    toast("内核正在启动或停止，请稍后再保存", "error");
    return;
  }
  const patch = collectSettings(form);
  try {
    await withBusy(button, async () => {
      const settings = await api("/api/settings", { method: "PATCH", body: patch });
      state.snapshot.settings = settings;
      await refreshState();
      toast("设置已保存", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function copyProxyEnvironment() {
  const port = state.snapshot?.settings?.mixedPort || 7890;
  const text = state.snapshot?.platform === "windows"
    ? `set http_proxy=http://127.0.0.1:${port}\r\nset https_proxy=http://127.0.0.1:${port}\r\nset all_proxy=socks5://127.0.0.1:${port}`
    : [
        `export https_proxy=http://127.0.0.1:${port} http_proxy=http://127.0.0.1:${port} all_proxy=socks5://127.0.0.1:${port}`,
        `export HTTPS_PROXY=http://127.0.0.1:${port} HTTP_PROXY=http://127.0.0.1:${port} ALL_PROXY=socks5://127.0.0.1:${port}`,
      ].join("\n");
  try {
    await api("/api/clipboard", { method: "POST", body: { text } });
    toast("代理环境变量已复制", "success");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function openRuntimeConfigModal() {
  if (state.snapshot.core.status !== "running") {
    toast("启动内核后才能查看运行时配置", "error");
    return;
  }
  try {
    const config = await api("/api/runtime-config");
    openModal(`
      <div class="modal-header">
        <div class="modal-header-main">
          <h3>运行时配置</h3>
          <p>这是 mihomo 当前实际加载的配置。此页面只读，修改请回到订阅 YAML 或扩展配置。</p>
        </div>
        <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
      </div>
      <div class="modal-body">
        <pre class="runtime-config">${esc(JSON.stringify(config, null, 2))}</pre>
      </div>
      <div class="modal-footer">
        <button class="ghost-button" type="button" data-close-modal>关闭</button>
        <button class="secondary-button" type="button" data-action="copy-runtime-config">${icon("copy", 12)}复制</button>
      </div>
    `, "wide");
    state.runtimeConfigText = JSON.stringify(config, null, 2);
  } catch (error) {
    toast(error.message, "error");
  }
}

async function copyRuntimeConfig() {
  if (!state.runtimeConfigText) return;
  try {
    await api("/api/clipboard", { method: "POST", body: { text: state.runtimeConfigText } });
    toast("运行时配置已复制", "success");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function checkForUpdates(button) {
  try {
    await withBusy(button, async () => {
      const result = await api("/api/update-check");
      if (!result.available) {
        toast(`已是最新版本 · v${result.current}`, "success");
        return;
      }
      openModal(`
        <div class="modal-header">
          <div class="modal-header-main">
            <h3>发现新版本 ${esc(result.latest)}</h3>
            <p>当前版本 v${esc(result.current)}，可以从 GitHub Releases 获取更新。</p>
          </div>
          <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
        </div>
        <div class="modal-body">
          <div class="connection-detail-list">
            <div class="connection-detail-row"><span>版本</span><b>v${esc(result.latest)}</b></div>
            <div class="connection-detail-row"><span>发布时间</span><b>${esc(result.publishedAt ? new Date(result.publishedAt).toLocaleString("zh-CN") : "—")}</b></div>
          </div>
        </div>
        <div class="modal-footer">
          <button class="ghost-button" type="button" data-close-modal>稍后</button>
          <button class="primary-button" type="button" data-action="open-url" data-url="${escAttr(result.url || "")}">打开发布页</button>
        </div>
      `);
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function exportBackup(button) {
  try {
    await withBusy(button, async () => {
      const result = await api("/api/backup/export", { method: "POST", body: {} });
      if (result.path) toast("备份已导出", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

async function importBackup(button) {
  try {
    await withBusy(button, async () => {
      const result = await api("/api/backup/import", { method: "POST", body: {} });
      if (!result.ok) return;
      await refreshState();
      openView("settings", true);
      toast("备份已恢复", "success");
    });
  } catch (error) {
    toast(error.message, "error");
  }
}

function collectSettings(form) {
  const patch = {};
  $$("input[data-path], textarea[data-path], select[data-path]", form).forEach((input) => {
    const path = input.dataset.path;
    let value;
    switch (input.dataset.kind) {
      case "bool":
        value = input.value === "true";
        break;
      case "number":
        value = Number(input.value) || 0;
        break;
      case "lines":
        value = input.value.split(/\n+/).map((item) => item.trim()).filter(Boolean);
        break;
      default:
        value = input.value;
    }
    setDeep(patch, path, value);
  });
  return patch;
}

/* Theme / page helpers */
async function toggleCore(button) {
  const core = state.snapshot.core;
  try {
    await withBusy(button, async () => {
      if (core.status === "running") {
        await api("/api/core/stop", { method: "POST", body: {} });
        toast("内核已停止", "success");
      } else {
        await api("/api/core/start", { method: "POST", body: {} });
        toast("内核已启动", "success");
      }
      await refreshState();
      openView(state.view, true);
    });
  } catch (error) {
    toast(error.message, "error");
    await refreshState();
  }
}

async function toggleSystemProxy(button) {
  if (coreBusy()) {
    toast("内核正在启动或停止，请稍后再试", "error");
    return;
  }
  const enabled = !state.snapshot.settings.systemProxy;
  try {
    if (button?.classList.contains("switch")) {
      button.classList.toggle("on", enabled);
      button.setAttribute("aria-pressed", String(enabled));
    }
    await withBusy(button, async () => {
      const settings = await api("/api/system-proxy", { method: "POST", body: { enabled } });
      state.snapshot.settings = settings;
      toast(
        enabled
          ? state.snapshot.core.status === "running"
            ? "系统代理已开启"
            : "系统代理已开启，将在内核启动后生效"
          : "系统代理已关闭",
        "success",
      );
      await refreshState();
      if (state.view === "overview") renderOverview();
      if (state.view === "settings") renderSettings();
    });
  } catch (error) {
    toast(error.message, "error");
    await refreshState();
  }
}

async function toggleTun(button) {
  if (coreBusy()) {
    toast("内核正在启动或停止，请稍后再试", "error");
    return;
  }
  const enabled = !state.snapshot.settings.tun;
  try {
    if (button?.classList.contains("switch")) {
      button.classList.toggle("on", enabled);
      button.setAttribute("aria-pressed", String(enabled));
    }
    await withBusy(button, async () => {
      const settings = await api("/api/settings", { method: "PATCH", body: { tun: enabled } });
      state.snapshot.settings = settings;
      toast(enabled ? "TUN 模式已开启" : "TUN 模式已关闭", "success");
      await refreshState();
      openView(state.view, true);
    });
  } catch (error) {
    toast(error.message, "error");
    await refreshState();
    openView(state.view, true);
  }
}

async function setMode(mode) {
  if (coreBusy()) {
    toast("内核正在启动或停止，请稍后再试", "error");
    return;
  }
  const previous = state.snapshot.settings.mode;
  if (previous === mode) return;
  try {
    const settings = await api("/api/settings", { method: "PATCH", body: { mode } });
    state.snapshot.settings = settings;
    toast(`已切换到${modeLabel(mode)}模式`, "success");
    await refreshState();
    renderOverview();
  } catch (error) {
    toast(error.message, "error");
  }
}

function renderUnavailable(title, message, action) {
  viewEl.innerHTML = `
    <section class="page">
      <div class="card">
        <div class="empty-state">
          <span class="empty-icon">${icon("info", 22)}</span>
          <b>${esc(title)}</b>
          <p>${esc(message)}</p>
          <button class="secondary-button" type="button" data-action="${escAttr(action)}">${icon("refresh", 12)}重试</button>
        </div>
      </div>
    </section>`;
}

function renderCoreNeeded(message) {
  viewEl.innerHTML = `
    <section class="page">
      <div class="list">
        <div class="empty-state">
          <span class="empty-icon">${icon("play", 18)}</span>
          <b>内核未运行</b>
          <p>${esc(message)}</p>
          <button class="text action primary" type="button" data-action="toggle-core">启动内核</button>
        </div>
      </div>
    </section>`;
}

/* Modal and toast */
function openModal(content, className = "") {
  modalLayer.innerHTML = `<div class="modal ${className}">${content}</div>`;
  modalLayer.hidden = false;
  hydrateIcons(modalLayer);
  modalLayer.onmousedown = (event) => {
    if (event.target === modalLayer) closeModal();
  };
}

function closeModal() {
  modalLayer.hidden = true;
  modalLayer.innerHTML = "";
  modalLayer.onmousedown = null;
  state.pendingConfirm = null;
}

function openConfirm({ title, message, confirmLabel, danger = false, onConfirm }) {
  state.pendingConfirm = onConfirm;
  openModal(`
    <div class="modal-header">
      <div class="modal-header-main"><h3>${esc(title)}</h3><p>${esc(message)}</p></div>
      <button class="icon-button small" type="button" data-close-modal>${icon("close", 12)}</button>
    </div>
    <div class="modal-footer">
      <button class="ghost-button" type="button" data-close-modal>取消</button>
      <button class="primary-button ${danger ? "danger" : ""}" type="button" data-action="modal-confirm">${esc(confirmLabel)}</button>
    </div>
  `);
}

async function confirmModal() {
  const callback = state.pendingConfirm;
  if (!callback) return;
  const button = $('[data-action="modal-confirm"]', modalLayer);
  try {
    await withBusy(button, callback);
    closeModal();
  } catch (error) {
    toast(error.message, "error");
  }
}

function toast(message, type = "default") {
  const element = document.createElement("div");
  element.className = `toast ${type}`;
  element.textContent = message;
  toastStack.append(element);
  setTimeout(() => {
    element.style.opacity = "0";
    element.style.transform = "translateY(5px)";
    element.style.transition = "opacity 160ms, transform 160ms";
    setTimeout(() => element.remove(), 180);
  }, 3400);
}

async function withBusy(button, task) {
  if (!button) return task();
  const original = button.innerHTML;
  const wasDisabled = button.disabled;
  button.disabled = true;
  button.classList.add("is-busy");
  button.setAttribute("aria-busy", "true");
  const compact = button.classList.contains("switch");
  if (!compact) {
    if (button.classList.contains("icon-button") || button.classList.contains("text-button")) {
      button.innerHTML = `<span class="button-spinner"></span>`;
    } else {
      button.innerHTML = `<span class="button-spinner"></span><span>处理中…</span>`;
    }
  }
  try {
    return await task();
  } finally {
    if (button.isConnected) {
      if (!compact) button.innerHTML = original;
      button.disabled = wasDisabled;
      button.classList.remove("is-busy");
      button.removeAttribute("aria-busy");
      hydrateIcons(button);
    }
  }
}

/* Generic utilities */
async function api(path, options = {}) {
  const init = {
    method: options.method || "GET",
    cache: "no-store",
    headers: {},
  };
  if (options.body !== undefined) {
    init.headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(options.body);
  }
  const response = await fetch(path, init);
  const contentType = response.headers.get("content-type") || "";
  const data = contentType.includes("application/json")
    ? await response.json()
    : await response.text();
  if (!response.ok) {
    throw new Error(data?.error || data || `HTTP ${response.status}`);
  }
  return data;
}

function clearTimers() {
  for (const timer of state.timers) clearInterval(timer);
  state.timers = [];
}

function coreBusy() {
  const status = state.snapshot?.core?.status;
  return status === "starting" || status === "stopping";
}

function fmtBytes(value) {
  const n = Number(value) || 0;
  if (n >= 1024 ** 4) return `${(n / 1024 ** 4).toFixed(1)} TB`;
  if (n >= 1024 ** 3) return `${(n / 1024 ** 3).toFixed(1)} GB`;
  if (n >= 1024 ** 2) return `${(n / 1024 ** 2).toFixed(1)} MB`;
  if (n >= 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${Math.round(n)} B`;
}

function fmtRate(value) {
  return fmtBytes(value).replace(" ", "");
}

function relativeTime(value) {
  if (!value) return "尚未更新";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "时间未知";
  if (date.getFullYear() < 1970) return "尚未更新";
  const diff = Date.now() - date.getTime();
  if (diff < 60_000) return "刚刚";
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
  if (diff < 604_800_000) return `${Math.floor(diff / 86_400_000)} 天前`;
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function formatLogTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "--:--:--";
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

function modeLabel(mode) {
  return mode === "global" ? "全局" : mode === "direct" ? "直连" : "规则";
}

function groupTypeLabel(type) {
  const labels = {
    Selector: "手动选择",
    URLTest: "自动测速",
    Fallback: "故障转移",
    LoadBalance: "负载均衡",
    Relay: "链式代理",
  };
  return labels[type] || type || "策略组";
}

function delayText(delay) {
  if (delay == null) return "—";
  if (delay <= 0) return "超时";
  return `${delay} ms`;
}

function delayClass(delay) {
  if (delay == null) return "";
  if (delay <= 0) return "failed";
  if (delay < 200) return "fast";
  if (delay < 500) return "medium";
  return "slow";
}

function safeHost(value) {
  if (!value) return "—";
  try {
    return new URL(value).host;
  } catch {
    return value.length > 50 ? `${value.slice(0, 50)}…` : value;
  }
}

function basename(path) {
  return String(path).split(/[\\/]/).pop().replace(/\.ya?ml$/i, "");
}

function pad(value) {
  return String(value).padStart(2, "0");
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[char]);
}

function escAttr(value) {
  return esc(value);
}

function cssEscape(value) {
  return String(value).replace(/["\\]/g, "\\$&");
}

function setDeep(target, path, value) {
  const parts = path.split(".");
  let cursor = target;
  for (let i = 0; i < parts.length - 1; i++) {
    const key = parts[i];
    if (!cursor[key] || typeof cursor[key] !== "object") cursor[key] = {};
    cursor = cursor[key];
  }
  cursor[parts.at(-1)] = value;
}

function settingsSectionHint(section) {
  const hints = {
    network: "端口、分流模式与系统级代理",
    dns: "解析策略、上游服务器与 Fake-IP",
    subscription: "自动更新策略与订阅请求标识",
    application: "窗口、菜单栏和本地数据",
    advanced: "内核参数、端口与 Geo 数据源",
    about: "构建与运行信息",
  };
  return hints[section] || "";
}

function shortPath(path) {
  const value = String(path || "");
  const home = "/Users/";
  if (!value.startsWith(home)) return value;
  const parts = value.split("/");
  return parts.length > 4 ? `…/${parts.slice(-2).join("/")}` : value;
}
