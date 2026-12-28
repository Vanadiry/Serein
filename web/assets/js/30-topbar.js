var workspaceSwitcherSeq = 0;
var workspaceState = { list: [], current: "" };
var workspaceSwitcherHandle = null;

async function refreshWorkspaceSwitcher() {
  if (!document.getElementById("workspace-switcher")) return;
  var seq = ++workspaceSwitcherSeq;
  var data;
  try {
    data = await api("/api/workspaces");
  } catch (e) {
    return;
  }
  if (seq !== workspaceSwitcherSeq) return;
  workspaceState.list = (data && data.workspaces) || [];
  workspaceState.current = (data && data.current) || "";
  renderWorkspaceSwitcher();
}

function renderWorkspaceSwitcher() {
  var host = document.getElementById("workspace-switcher");
  if (!host) return;
  if (workspaceSwitcherHandle) {
    try {
      workspaceSwitcherHandle.destroy();
    } catch (e) {}
    workspaceSwitcherHandle = null;
  }
  var list = workspaceState.list || [];
  if (list.length <= 1) {
    host.style.display = "none";
    host.innerHTML = "";
    return;
  }
  var current = workspaceState.current;
  var curWs = null;
  for (var i = 0; i < list.length; i++) {
    if (list[i].id === current) {
      curWs = list[i];
      break;
    }
  }
  if (!curWs) curWs = list[0];

  host.innerHTML = "";
  var btn = document.createElement("button");
  btn.type = "button";
  btn.id = "workspace-switcher-btn";
  btn.className = "wb-btn wb-btn-ghost";
  btn.style.cssText = "display:inline-flex;align-items:center;gap:6px;";
  btn.setAttribute("aria-label", t("topbar.workspace"));
  btn.title = t("topbar.workspace");

  var label = document.createElement("span");
  label.className = "workspace-switcher-label";
  label.textContent = curWs.name || curWs.id;
  btn.appendChild(label);

  var chevron = document.createElement("img");
  chevron.src =
    window.wb && window.wb.iconSrc
      ? window.wb.iconSrc("chevron-down", "svg/chevron-down.svg")
      : "/assets/svg/chevron-down.svg";
  chevron.alt = "";
  chevron.draggable = false;
  chevron.className = "nav-chevron";
  btn.appendChild(chevron);

  if (curWs.has_updates) {
    var dot = document.createElement("span");
    dot.className = "ui-dot workspace-switcher-dot";
    btn.appendChild(dot);
  }
  host.appendChild(btn);
  workspaceSwitcherHandle = window.wb.bindFloatingCard(btn, {
    content: workspaceMenuHtml,
    placement: "bottom",
    align: "start",
    ariaLabel: t("topbar.workspace")
  });
  host.style.display = "inline-flex";
}

function workspaceMenuHtml() {
  var list = workspaceState.list || [];
  var current = workspaceState.current;
  return (
    '<div class="check-menu-list workspace-menu-list">' +
    list
      .map(function (w) {
        var dot = w.has_updates ? '<span class="ui-dot"></span>' : "";
        var cls =
          "check-menu-item workspace-menu-item" +
          (w.id === current ? " is-active" : "");
        return (
          '<button type="button" class="' +
          cls +
          '" data-workspace-id="' +
          escapeAttr(w.id) +
          '">' +
          dot +
          '<span class="workspace-menu-name">' +
          escapeHtml(w.name || w.id) +
          "</span></button>"
        );
      })
      .join("") +
    "</div>"
  );
}

async function selectWorkspace(id) {
  if (!id || id === workspaceState.current) return;
  var prev = workspaceState.current;
  var res;
  try {
    res = await apiPost("/api/workspaces/select", { id: id });
  } catch (e) {
    if (typeof showRequestError === "function") showRequestError();
    return;
  }
  if (!res || res.error) return;
  workspaceState.current = res.current || id;
  workspaceState.list = res.workspaces || workspaceState.list;
  renderWorkspaceSwitcher();
  document.dispatchEvent(
    new CustomEvent("serein:workspace-changed", {
      detail: { current: workspaceState.current, previous: prev },
      bubbles: true
    })
  );
}

document.addEventListener("click", function (e) {
  if (!e.target || !e.target.closest) return;
  var item = e.target.closest(
    ".wb-floating-card .workspace-menu-item[data-workspace-id]"
  );
  if (!item) return;
  var id = item.getAttribute("data-workspace-id");
  if (workspaceSwitcherHandle) workspaceSwitcherHandle.close();
  selectWorkspace(id);
});

window.refreshWorkspaceSwitcher = refreshWorkspaceSwitcher;

// 顶栏
function renderTopbar(current) {
  const tb = document.getElementById("topbar");
  if (!tb) return;
  const path = location.pathname;
  tb.style.cssText = "position:sticky;top:0;z-index:50";

  function navCls(href) {
    var active =
      (href === "/" && path === "/") || (href !== "/" && path.startsWith(href));
    return "wb-btn wb-btn-ghost" + (active ? " is-active" : "");
  }

  const isIndex = path === "/" || path === "/index.html" || path === "";
  const isSettings = path === "/settings" || path === "/settings.html";
  const isRules = path.startsWith("/rules");
  const isSearch = path === "/search" || path === "/search.html";
  const pageName = isRules
    ? t("nav.rules")
    : isSearch
      ? t("nav.search")
      : isSettings
        ? t("nav.settings")
        : "";
  document.title = pageName ? pageName + " | Serein" : "Serein";

  tb.innerHTML = `
    <div class="bg-surface-raised border-b border-bord">
      <div class="wb-topbar-inner relative">
        <div class="wb-topbar-group">
          <h1 class="text-lg font-bold shrink-0"><a href="/" class="no-underline">Serein</a></h1>
        </div>
        <nav class="wb-topbar-group">
          <a href="/" class="${navCls("/")}">${t("nav.apps")}</a>
          <a href="/rules" class="${navCls("/rules")}">${t("nav.rules")}</a>
          <a href="/search" class="${navCls("/search")}">${t("nav.search")}</a>
          <a href="/settings" class="${navCls("/settings")}">${t("nav.settings")}</a>
        </nav>
        <div class="wb-topbar-spacer"></div>
        <nav class="wb-topbar-group">
          ${
            isIndex
              ? `
          <div id="index-check-actions" class="wb-topbar-group"></div>
          `
              : isRules
                ? `
          <button id="btn-rule-check-dev" style="display:none" class="wb-btn wb-btn-ghost">${t("topbar.ruleCheckDev")}</button>
          <button id="btn-rule-check" class="wb-btn wb-btn-ghost">${t("topbar.ruleCheck")}</button>
          <button id="btn-sync-profile" class="wb-btn wb-btn-ghost">${t("topbar.syncProfile")}</button>
          <button id="btn-sync" class="wb-btn wb-btn-ghost">${t("topbar.syncRules")}</button>
          `
                : ""
          }
          ${
            isSearch || isSettings
              ? ""
              : '<div id="workspace-switcher" class="items-center" style="display:none"></div>'
          }
        </nav>
      </div>
    </div>`;
  refreshWorkspaceSwitcher();
  if (isRules) {
    document.getElementById("btn-sync").addEventListener("click", function () {
      confirmDialog(t("topbar.confirmSyncRules"), syncRules, {
        title: t("topbar.syncRules"),
        okText: t("topbar.startFetch")
      });
    });
    document
      .getElementById("btn-sync-profile")
      .addEventListener("click", function () {
        confirmDialog(t("topbar.confirmSyncProfile"), syncProfile, {
          title: t("topbar.syncProfile"),
          okText: t("topbar.startFetch")
        });
      });
    document
      .getElementById("btn-rule-check")
      .addEventListener("click", function () {
        checkRuleErrors(false);
      });
    document
      .getElementById("btn-rule-check-dev")
      .addEventListener("click", function () {
        checkRuleErrors(true);
      });
  }
}

// 拉取规则（可从管理弹窗或别处调用）
async function syncRules() {
  console.log("[sync]");
  var res;
  try {
    res = await apiPost("/api/sync", { type: "rules" });
  } catch (e) {
    showRequestError(e);
    return;
  }
  if (!res || !res.task_id) {
    return;
  }
  startSyncProgress(res.task_id);
}

// 手动校验规则（结果直接展示，不经事件总线）；dev 为真时校验本地开发规则源
async function checkRuleErrors(dev) {
  var ld = showLoading(
    dev ? t("topbar.ruleCheckDev") : t("topbar.ruleCheck"),
    t("topbar.ruleChecking")
  );
  try {
    var res = await apiPost("/api/rules/check", { dev: !!dev });
    if (res && res.error) {
      // 错误已由 _handleResponse 提示，这里只把加载提示收掉
      ld.done("", "err", 0, t("topbar.ruleCheckFailed"));
      return;
    }
    var issues = (res && res.issues) || [];
    if (!issues.length) {
      ld.done(t("topbar.ruleCheckNoErrors"), "ok");
      return;
    }
    var errs = issues.filter(function (i) {
      return i.level === "error";
    }).length;
    var warns = issues.length - errs;
    var html = issues
      .map(function (i) {
        return (
          '<span class="text-' +
          (i.level === "error" ? "danger" : "warning") +
          '">' +
          escapeHtml(i.level) +
          "</span>: " +
          escapeHtml(i.message)
        );
      })
      .join("<br>");
    ld.done(
      html,
      errs > 0 ? "err" : "warn",
      0,
      t("topbar.ruleCheckSummary", { errors: errs, warnings: warns })
    );
  } catch (e) {
    ld.done(
      t("topbar.requestFailedNoBackend"),
      "err",
      0,
      dev ? t("topbar.ruleCheckDev") : t("topbar.ruleCheck")
    );
  }
}

// 拉取动态配置
async function syncProfile() {
  var controller = new AbortController();
  var pm = showProgressModal(t("topbar.syncProfile"), function () {
    controller.abort();
  });
  pm.setStatus(t("topbar.profileFetching"));
  try {
    var res = await apiPost(
      "/api/sync",
      { type: "profile" },
      controller.signal
    );
    pm.close();
    if (!res || res.error) return;
    setDownloadExts(res.known_extensions);
    var msg = res.updated
      ? t("topbar.profileUpdated")
      : t("topbar.profileLatest");
    window.createToast({
      title: t("topbar.syncProfile"),
      body: escapeHtml(msg),
      titleClass: "bg-toast-success",
      bodyClass: "bg-toast-success/80",
      duration: 5,
      replace: false
    });
  } catch (e) {
    pm.close();
    if (e && e.name === "AbortError") {
      window.createToast({
        title: t("topbar.cancelled"),
        body: t("topbar.profileNotUpdated"),
        titleClass: "bg-toast-warning",
        bodyClass: "bg-toast-warning/80",
        duration: 5,
        replace: false
      });
      return;
    }
    showRequestError(e);
  }
}
