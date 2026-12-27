var workspaceSwitcherSeq = 0;

async function refreshWorkspaceSwitcher() {
  var host = document.getElementById("workspace-switcher");
  if (!host) return;
  var seq = ++workspaceSwitcherSeq;
  var data;
  try {
    data = await api("/api/workspaces");
  } catch (e) {
    return;
  }
  if (seq !== workspaceSwitcherSeq || !document.contains(host)) return;
  var list = (data && data.workspaces) || [];
  var current = (data && data.current) || "";
  if (list.length <= 1) {
    host.style.display = "none";
    host.innerHTML = "";
    return;
  }
  var sel = document.getElementById("workspace-select");
  if (!sel) {
    sel = document.createElement("select");
    sel.id = "workspace-select";
    sel.className = "wb-input";
    sel.style.cssText =
      "height:2rem;padding:0 .5rem;font-size:.8125rem;line-height:1.5;";
    sel.setAttribute("aria-label", t("topbar.workspace"));
    sel.title = t("topbar.workspace");
    sel.addEventListener("change", onWorkspaceSelectChange);
    host.appendChild(sel);
  }
  sel.innerHTML = "";
  list.forEach(function (w) {
    var opt = document.createElement("option");
    opt.value = w.id;
    opt.textContent = w.name || w.id;
    if (w.id === current) opt.selected = true;
    sel.appendChild(opt);
  });
  sel.value = current;
  sel.dataset.current = current;
  sel.disabled = false;
  host.style.display = "inline-flex";
}

async function onWorkspaceSelectChange(e) {
  var sel = e.currentTarget;
  var prev = sel.dataset.current || "";
  var id = sel.value;
  if (!id || id === prev) return;
  sel.disabled = true;
  var res;
  try {
    res = await apiPost("/api/workspaces/select", { id: id });
  } catch (err) {
    sel.value = prev;
    sel.disabled = false;
    if (typeof showRequestError === "function") showRequestError();
    return;
  }
  if (!res || res.error) {
    sel.value = prev;
    sel.disabled = false;
    return;
  }
  sel.dataset.current = res.current || id;
  sel.disabled = false;
  window.dispatchEvent(
    new CustomEvent("serein:workspace-changed", {
      detail: { current: sel.dataset.current, previous: prev }
    })
  );
}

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
          <div id="workspace-switcher" class="items-center" style="display:none"></div>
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
