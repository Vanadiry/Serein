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

    tb.innerHTML = `
    <div class="bg-bg border-b border-bord-light">
      <div class="max-w-[1200px] mx-auto px-5 flex items-center gap-3 h-12 relative">
        <h1 class="text-lg font-bold cursor-pointer shrink-0" onclick="location.href='/'">Serein</h1>
        <nav class="flex gap-1 ml-2 items-center">
          <a href="/" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/")}">应用</a>
          <a href="/rules" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/rules")}">规则</a>
          <a href="/search" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/search")}">搜索</a>
          <a href="/settings" class="no-underline px-3 py-1.5 rounded-control text-sm ${navCls("/settings")}">设置</a>
        </nav>
        <div class="flex-1"></div>
        <nav class="flex gap-1 items-center">
          ${
              isIndex
                  ? `
          <button id="btn-check-failed" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">重新检查失败项</button>
          <button id="btn-check-missing" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">检查无结果项</button>
          <button id="btn-check-all" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">检查全部</button>
          <button id="btn-tracker-check" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">检查当前 Tracker</button>
          `
                  : isRules
                    ? `
          <button id="btn-rule-check-dev" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">校验开发源 [Dev]</button>
          <button id="btn-rule-check" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">校验规则</button>
          <button id="btn-sync-profile" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">拉取动态配置</button>
          <button id="btn-sync" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">拉取规则</button>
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
                confirmDialog("将从所有规则源同步最新的规则文件", syncRules, {
                    title: "拉取规则",
                    okText: "开始拉取"
                });
            });
        document
            .getElementById("btn-sync-profile")
            .addEventListener("click", function () {
                confirmDialog("将从远端拉取最新的动态配置", syncProfile, {
                    title: "动态配置",
                    okText: "开始拉取"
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
    var ld = showLoading(dev ? "校验开发源 [Dev]" : "校验规则", "正在校验...");
    try {
        var res = await apiPost("/api/rules/check", { dev: !!dev });
        if (res && res.error) {
            // 错误已由 _handleResponse 提示，这里只把加载提示收掉
            ld.done("", "err", 0, "校验失败");
            return;
        }
        var issues = (res && res.issues) || [];
        if (!issues.length) {
            ld.done("未发现规则错误", "ok");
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
            errs + " 个错误 / " + warns + " 个警告"
        );
    } catch (e) {
        ld.done(
            "请求失败：无法连接后端",
            "err",
            0,
            dev ? "校验开发源 [Dev]" : "校验规则"
        );
    }
}

// 拉取动态配置
async function syncProfile() {
    var controller = new AbortController();
    var pm = showProgressModal("动态配置", function () {
        controller.abort();
    });
    pm.setStatus("正在拉取...");
    try {
        var res = await apiPost(
            "/api/sync",
            { type: "profile" },
            controller.signal
        );
        pm.close();
        if (!res || res.error) return;
        setDownloadExts(res.known_extensions);
        var msg = res.updated ? "动态配置已更新" : "动态配置已是最新";
        _makeToast("动态配置", msg, "bg-ok", "bg-ok/80", 5);
    } catch (e) {
        pm.close();
        if (e && e.name === "AbortError") {
            _makeToast("已终止", "动态配置未更新", "bg-warn", "bg-warn/80", 5);
            return;
        }
        showRequestError(e);
    }
}
