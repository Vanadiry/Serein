// 顶栏
function renderTopbar(current) {
    const tb = document.getElementById("topbar");
    if (!tb) return;
    const path = location.pathname;
    tb.style.cssText = "position:sticky;top:0;z-index:50";

    function navCls(href) {
        if (href === "/" && path === "/") return "bg-active text-text";
        if (href !== "/" && path.startsWith(href)) return "bg-active text-text";
        return "text-sub hover:bg-active hover:text-text";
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
    <div class="bg-bg border-b border-bord-light">
      <div class="max-w-[1200px] mx-auto px-5 flex items-center gap-3 h-12 relative">
        <h1 class="text-lg font-bold cursor-pointer shrink-0" onclick="location.href='/'">Serein</h1>
        <nav class="flex gap-1 ml-2 items-center">
          <a href="/" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/")}">${t("nav.apps")}</a>
          <a href="/rules" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/rules")}">${t("nav.rules")}</a>
          <a href="/search" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/search")}">${t("nav.search")}</a>
          <a href="/settings" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/settings")}">${t("nav.settings")}</a>
        </nav>
        <div class="flex-1"></div>
        <nav class="flex gap-1 items-center">
          ${
              isIndex
                  ? `
          <div id="index-check-actions" class="flex items-center gap-1"></div>
          `
                  : isRules
                    ? `
          <button id="btn-rule-check-dev" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">${t("topbar.ruleCheckDev")}</button>
          <button id="btn-rule-check" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">${t("topbar.ruleCheck")}</button>
          <button id="btn-sync-profile" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">${t("topbar.syncProfile")}</button>
          <button id="btn-sync" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">${t("topbar.syncRules")}</button>
          `
                    : ""
          }
        </nav>
      </div>
    </div>`;
    var syncTopbarHeight = function () {
        document.documentElement.style.setProperty(
            "--topbar-h",
            tb.getBoundingClientRect().height + "px"
        );
    };
    syncTopbarHeight();
    if (typeof ResizeObserver !== "undefined") {
        new ResizeObserver(syncTopbarHeight).observe(tb);
    }
    if (isRules) {
        document
            .getElementById("btn-sync")
            .addEventListener("click", function () {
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
                    (i.level === "error" ? "err" : "warn") +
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
        _makeToast(t("topbar.syncProfile"), msg, "bg-ok", "bg-ok/80", 5);
    } catch (e) {
        pm.close();
        if (e && e.name === "AbortError") {
            _makeToast(
                t("topbar.cancelled"),
                t("topbar.profileNotUpdated"),
                "bg-warn",
                "bg-warn/80",
                5
            );
            return;
        }
        showRequestError(e);
    }
}
