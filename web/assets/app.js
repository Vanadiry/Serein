// Serein shared JS — API 封装、顶栏、公共函数
var SEREIN_DOWNLOADER = "__DL__";
var SEREIN_DOWNLOADER_TYPE = "__DL_TYPE__";
var DOWNLOAD_EXTS = /(?!)/;
const API = window.location.origin;

// 平台展示顺序+比较器
var PLATFORM_ORDER = ["macos", "windows", "linux", "ios", "android"];
function cmpPlatform(a, b) {
    return PLATFORM_ORDER.indexOf(a) - PLATFORM_ORDER.indexOf(b);
}

// 由动态配置的 known_extensions 构建下载链接白名单正则
function setDownloadExts(exts) {
    if (!exts || !exts.length) return;
    var escaped = exts.map(function (e) {
        return e.replace(/[.*+?^${}()|[\]\\]/g, function (m) {
            return "\\" + m;
        });
    });
    DOWNLOAD_EXTS = new RegExp("\\.(" + escaped.join("|") + ")$", "i");
}

// HTML 文本转义：把动态文本安全地拼进 innerHTML
function escapeHtml(s) {
    if (s == null) return "";
    return String(s)
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;");
}
// 属性值转义：只转义 & 与 "，保留 < > 以便 data-tip 这类承载 HTML 的属性
function escapeAttr(s) {
    if (s == null) return "";
    return String(s).replace(/&/g, "&amp;").replace(/"/g, "&quot;");
}
window.escapeHtml = escapeHtml;
window.escapeAttr = escapeAttr;

// 桌面壳（Tauri）由初始化脚本注入；浏览器访问则无
function isDesktop() {
    return (
        typeof window.__SEREIN_DESKTOP__ !== "undefined" &&
        !!window.__SEREIN_DESKTOP__
    );
}
// 是否从本机访问（回环地址）
function isLocalAccess() {
    var h = location.hostname;
    return (
        h === "127.0.0.1" || h === "localhost" || h === "::1" || h === "[::1]"
    );
}
// 是否配置了外部下载器（ndm / 自定义命令）
function hasDownloader() {
    return (
        SEREIN_DOWNLOADER_TYPE === "ndm" || SEREIN_DOWNLOADER_TYPE === "custom"
    );
}
// 补全相对路径为绝对 URL（proxy_url 是本地相对路径，端点只认绝对地址）
// 协议相对地址（//host/x）原样返回：Serein 不解析它，交给用户的浏览器 /
// 下载器处理。只有相对路径需要相对本地 origin 补全——本地是 http，不能套 https。
function absoluteUrl(u) {
    if (typeof u === "string" && u.trim().indexOf("//") === 0) {
        return u.trim();
    }
    try {
        return new URL(u, location.origin).href;
    } catch (e) {
        return u;
    }
}

// 唯一允许打开的协议。new URL() 对 "javascript:..." 不抛错，会原样保留该协议，
// 于是 window.open 就能执行规则文件里带来的脚本。桌面分支由服务端
// parseHTTPURL 兜底（core/server/open.go），浏览器分支原本毫无校验——
// 而规则里的 official_website、以及检查结果里的 url / proxy_url 都是远程可控数据。
var ALLOWED_URL_SCHEMES = ["http:", "https:"];
function isAllowedUrl(u) {
    try {
        return (
            ALLOWED_URL_SCHEMES.indexOf(new URL(u, location.origin).protocol) >=
            0
        );
    } catch (e) {
        return false;
    }
}
// 打开链接：桌面壳经服务端拉起系统浏览器；浏览器里直接开新标签
function openUrl(url) {
    if (!url) return;
    var abs = absoluteUrl(url);
    if (!isAllowedUrl(abs)) {
        _makeToast(
            "无法打开",
            "已阻止非 http/https 协议的链接：" +
                escapeHtml(String(url).slice(0, 120)),
            "bg-warn",
            "bg-warn/80",
            5
        );
        return;
    }
    if (isDesktop()) {
        apiPost("/api/call/browser", { url: abs }).catch(showRequestError);
    } else {
        window.open(abs, "_blank");
    }
}

// 统一空态：align = ""（默认，交给容器）| "top" | "center"
function emptyState(title, descHtml, align) {
    var a =
        align === "center"
            ? "text-center py-16"
            : align === "top"
              ? "pt-[20vh] pl-2"
              : "";
    return (
        '<div class="text-sub text-sm ' +
        a +
        '">' +
        '<h2 class="text-lg font-semibold text-text mb-3">' +
        escapeHtml(title) +
        "</h2>" +
        (descHtml ? '<p class="mb-2">' + descHtml + "</p>" : "") +
        "</div>"
    );
}

// 主题：localStorage > 系统偏好
(function () {
    var saved = localStorage.getItem("theme");
    function applyBySystem() {
        return window.matchMedia("(prefers-color-scheme: light)").matches;
    }
    function setTheme(theme) {
        var isLight =
            theme === "light" || (theme !== "dark" && applyBySystem());
        document.documentElement.classList.toggle("light", isLight);
    }
    setTheme(saved || "auto");
    window
        .matchMedia("(prefers-color-scheme: light)")
        .addEventListener("change", function () {
            var current = localStorage.getItem("theme") || "auto";
            if (current === "auto") setTheme("auto");
        });
    window.setThemePreference = function (theme) {
        localStorage.setItem("theme", theme);
        setTheme(theme);
    };
    window.getThemePreference = function () {
        return localStorage.getItem("theme") || "auto";
    };
})();

fetch(API + "/api/config")
    .then(function (r) {
        return r.json();
    })
    .then(function (d) {
        if (d.profile) setDownloadExts(d.profile.known_extensions);
    })
    .catch(function () {});

function compareVersions(a, b) {
    if (!a && !b) return 0;
    if (!a) return -1;
    if (!b) return 1;
    var pa = a.split(".");
    var pb = b.split(".");
    var len = Math.max(pa.length, pb.length);
    for (var i = 0; i < len; i++) {
        var na = parseInt(pa[i]) || 0;
        var nb = parseInt(pb[i]) || 0;
        if (na !== nb) return na > nb ? 1 : -1;
    }
    return 0;
}
window.compareVersions = compareVersions;
window.tipAttr = tipAttr;
window.linkWithTooltip = linkWithTooltip;
window.closeModal = closeModal;
window.confirmDialog = confirmDialog;

// API
async function api(path) {
    const r = await fetch(API + path);
    return _handleResponse(r);
}
async function apiPost(path, body, signal) {
    const r = await fetch(API + path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: body ? JSON.stringify(body) : undefined,
        signal: signal
    });
    return _handleResponse(r);
}
// fetch 本身失败（后端未启动、连接中断）不会走到 _handleResponse，单独提示一次
function showRequestError(e) {
    var msg = (e && e.message) || "网络错误";
    _makeToast(
        "错误",
        "请求失败：" + escapeHtml(String(msg)),
        "bg-err",
        "bg-err/80",
        0
    );
}

// 统一处理响应：非 2xx 弹一次错误提示
async function _handleResponse(r) {
    var data = null;
    try {
        data = await r.json();
    } catch (e) {
        data = null;
    }
    if (!r.ok) {
        var msg = (data && data.error) || "请求失败 (" + r.status + ")";
        _makeToast("错误", escapeHtml(msg), "bg-err", "bg-err/80", 0);
    }
    return data;
}

// 规则状态：{ message, level } → 渲染信息
// level: ""（无等级）| warn | error | removed
function statusInfo(status) {
    if (!status || !status.message) return null;
    var level = status.level || "";
    var dot = "bg-warn";
    var nameClass = "";
    if (level === "error") {
        dot = "bg-err";
    } else if (level === "removed") {
        dot = "bg-err";
        nameClass = "line-through";
    }
    return {
        message: status.message,
        level: level,
        nameClass: nameClass,
        dotHTML:
            '<span class="inline-block w-2 h-2 rounded-pill ' +
            dot +
            ' align-middle"></span>'
    };
}

// 检查完成后，为"带等级"的规则状态弹 toast（无等级不弹）
function showStatusToasts(detail) {
    (detail || []).forEach(function (d) {
        var st = statusInfo(d.status);
        if (!st || !st.level) return;
        var bg = st.level === "warn" ? "bg-warn" : "bg-err";
        _makeToast(
            d.name || d.app_id,
            escapeHtml(st.message),
            bg,
            bg + "/80",
            st.level === "warn" ? 5 : 0
        );
    });
}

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
          <button id="btn-check-all" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">检查全部</button>
          <button id="btn-tracker-check" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">检查当前 Tracker</button>
          `
                  : isRules
                    ? `
          <button id="btn-rule-check-dev" style="display:none" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">校验规则 [Dev]</button>
          <button id="btn-rule-check" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">校验规则</button>
          <button id="btn-sync-profile" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">拉取动态配置</button>
          <button id="btn-sync" class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent">拉取规则</button>
          `
                    : ""
          }
        </nav>
      </div>
    </div>`;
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
    var ld = showLoading(dev ? "校验规则 [Dev]" : "校验规则", "正在校验...");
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
        ld.done(html, "err", 0, errs + " 个错误 / " + warns + " 个警告");
    } catch (e) {
        ld.done(e.message || "请求失败", "err");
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
        _makeToast(
            "错误",
            escapeHtml((e && e.message) || "请求失败"),
            "bg-err",
            "bg-err/80",
            0
        );
    }
}

// 图标
function platformLabel(os) {
    const labels = {
        macos: "macOS",
        windows: "Windows",
        linux: "Linux",
        android: "Android",
        ios: "iOS"
    };
    return labels[os] || os;
}

function platformIcon(os, cls) {
    const map = {
        macos: "apple",
        windows: "windows",
        linux: "linux",
        ios: "ios",
        android: "android"
    };
    const name = map[os];
    const label = platformLabel(os);
    const sz = cls || "w-5 h-5";
    if (name)
        return `<span class="icon-bg inline-flex">${iconImgRaw(name, label, sz)}</span>`;
    // os 来自规则文件的 platforms / [config.<os>]，没有字符集约束，
    // 必须转义后再拼进 HTML（文本上下文）
    return `<span class="icon-bg inline-flex"><span class="${sz} text-xs text-sub font-semibold inline-flex items-center justify-center">${escapeHtml(
        os.slice(0, 2).toUpperCase()
    )}</span></span>`;
}

function iconImg(file, alt, cls) {
    return `<span class="icon-bg-pink cursor-pointer hover:opacity-80 transition-opacity">${iconImgRaw(file, alt, cls || "w-5 h-5")}</span>`;
}

function iconYes(alt, cls) {
    return `<span class="icon-bg-green cursor-pointer hover:opacity-80 transition-opacity">${iconImgRaw("yes", alt, cls || "w-5 h-5")}</span>`;
}

// iconImgRaw alt 走属性上下文：alt 可能是未转义的规则数据（如 platformLabel
// 对未知平台直接返回 os 本身），一个双引号就能 breakout 属性
function iconImgRaw(file, alt, sz) {
    return `<img src="/assets/${file}.svg" class="${sz} inline-block" alt="${escapeAttr(
        alt
    )}" draggable="false">`;
}

// 通知组件
var _toastStack = [];

// 各 level 的配色与默认标题
var TOAST_STYLE = {
    ok: { head: "bg-ok", body: "bg-ok/80", title: "成功" },
    warn: { head: "bg-warn", body: "bg-warn/80", title: "警告" },
    err: { head: "bg-err", body: "bg-err/80", title: "错误" }
};
// 各 level 的默认消失时间（秒）。0 = 常驻。
// 需要非默认行为时在调用点显式传第三个参数，不在此处按 context 分支。
var TOAST_TTL = { ok: 5, warn: 8, err: 0 };

function _repositionToasts() {
    _toastStack = _toastStack.filter(function (t) {
        return !t.closed();
    });
    var bottom = 16;
    for (var i = _toastStack.length - 1; i >= 0; i--) {
        _toastStack[i].el.style.bottom = bottom + "px";
        bottom += _toastStack[i].el.getBoundingClientRect().height + 12;
    }
}

// updateToastEl 更新已存在 toast 的配色与内容（保留右上角关闭按钮）
function updateToastEl(el, title, body, titleBg, bodyBg) {
    var head = el.querySelector("div:first-child");
    var bodyEl = el.querySelector("div:last-child");
    head.className =
        titleBg +
        " text-white font-semibold px-4 py-2 rounded-t-control flex items-center justify-between";
    head.querySelector("span:first-child").textContent = title;
    bodyEl.className =
        bodyBg +
        " text-white px-4 py-2 rounded-b-control max-h-[60vh] overflow-y-auto" +
        (titleBg === "bg-ok" ? "" : " select-text");
    bodyEl.innerHTML = body || "";
}

function _makeToast(title, body, titleBg, bodyBg, autoCloseSec) {
    var el = document.createElement("div");
    el.className =
        "fixed left-4 right-4 z-[200] rounded-control shadow-overlay text-sm transition-all duration-300";
    el.style.bottom = "16px";
    el.style.opacity = "0";
    el.style.transform = "translateY(8px)";
    el.style.width = "fit-content";
    el.style.marginLeft = "auto";
    el.innerHTML =
        '<div><span></span><span class="cursor-pointer text-white opacity-60 hover:opacity-100 text-base leading-none ml-3">✕</span></div>' +
        "<div></div>";
    updateToastEl(el, title, body, titleBg, bodyBg);
    document.body.appendChild(el);
    requestAnimationFrame(function () {
        el.style.opacity = "1";
        el.style.transform = "translateY(0)";
    });

    var timer = null;
    var closed = false;
    function close() {
        if (closed) return;
        closed = true;
        if (timer) clearTimeout(timer);
        el.style.opacity = "0";
        el.style.transform = "translateY(8px)";
        _repositionToasts();
        setTimeout(function () {
            el.remove();
            _repositionToasts();
        }, 300);
    }

    el.querySelector("span[class*='cursor-pointer']").onclick = close;
    // 成功 toast 可整块点击关闭
    if (titleBg === "bg-ok") {
        el.style.cursor = "pointer";
        el.onclick = close;
    }

    if (autoCloseSec > 0) {
        timer = setTimeout(close, autoCloseSec * 1000);
    }

    _toastStack.push({
        el: el,
        closed: function () {
            return closed;
        }
    });
    _repositionToasts();

    return {
        el: el,
        close: close,
        // done(body, level, ttl, title)
        //   level: "ok" | "warn" | "err"  决定配色与默认标题
        //   ttl:   秒；0 = 常驻不自动消失；省略则取 TOAST_TTL[level]
        // 传 true/false 作为 level 视为旧的 isError，兼容旧调用。
        done: function (body, level, ttl, title) {
            if (level === true || level === false) {
                ttl = title;
                title = ttl;
                level = level ? "err" : "ok";
                ttl = undefined;
            }
            level = level || "ok";
            var style = TOAST_STYLE[level] || TOAST_STYLE.ok;
            var secs =
                ttl === undefined || ttl === null ? TOAST_TTL[level] : ttl;
            var tt = title || style.title;
            if (closed) {
                _makeToast(tt, body, style.head, style.body, secs);
                return;
            }
            updateToastEl(el, tt, body, style.head, style.body);
            if (timer) clearTimeout(timer);
            if (secs > 0) {
                timer = setTimeout(close, secs * 1000);
                if (level !== "err") {
                    el.style.cursor = "pointer";
                    el.onclick = close;
                }
            }
            // secs <= 0：常驻，可复制
        }
    };
}

function showLoading(title, body) {
    return _makeToast(
        title || "加载中",
        body || "",
        "bg-warn",
        "bg-warn/80",
        0
    );
}

// 通用悬停提示（全局单例）
var _tooltipEl = null;
function _ensureTooltip() {
    if (!_tooltipEl) {
        _tooltipEl = document.createElement("div");
        _tooltipEl.className =
            "fixed bg-surface-raised border border-bord-strong text-xs text-sub rounded-control px-3 py-2 shadow-overlay pointer-events-none z-[200] transition-opacity duration-150";
        _tooltipEl.style.display = "none";
        _tooltipEl.style.opacity = "0";
        _tooltipEl.style.lineHeight = "1.4";
        document.body.appendChild(_tooltipEl);
    }
    return _tooltipEl;
}

function _positionTooltip(e) {
    var tip = _ensureTooltip();
    var maxW = window.innerWidth - 32;
    var rect = e.target.getBoundingClientRect();

    // 先隐藏，测量自然宽度后再决定是否换行
    tip.style.opacity = "0";
    tip.style.display = "block";
    tip.style.visibility = "hidden";
    tip.style.whiteSpace = "nowrap";
    tip.style.maxWidth = "";
    tip.style.wordBreak = "";
    tip.style.overflowWrap = "";
    tip.style.left = "0px";
    tip.style.top = "0px";
    tip.style.transform = "";
    tip.style.right = "";

    // 测量自然单行宽度
    var naturalW = tip.getBoundingClientRect().width;
    if (naturalW > maxW) {
        tip.style.maxWidth = maxW + "px";
        tip.style.whiteSpace = "normal";
        tip.style.overflowWrap = "break-word";
    }

    // 定位
    var left = rect.left + rect.width / 2;
    var above = true;
    tip.style.left = left + "px";
    tip.style.top = rect.top - 8 + "px";
    tip.style.transform = "translate(-50%, -100%)";
    tip.style.visibility = "";

    var tipRect = tip.getBoundingClientRect();
    // 顶部溢出：翻转到元素下方
    if (tipRect.top < 16) {
        tip.style.top = rect.bottom + 8 + "px";
        tip.style.transform = "translate(-50%, 0)";
        above = false;
        tipRect = tip.getBoundingClientRect();
    }
    if (tipRect.right > window.innerWidth - 16) {
        tip.style.left = "auto";
        tip.style.right = "16px";
        tip.style.transform = above ? "translate(0, -100%)" : "translate(0, 0)";
    }
    if (tipRect.left < 16) {
        tip.style.left = "16px";
        tip.style.transform = above ? "translate(0, -100%)" : "translate(0, 0)";
    }

    tip.style.opacity = "1";
}

function showTooltip(e, html) {
    // 若 html 未传，从 data-tip 读取
    if (!html && e && e.target) {
        var el = e.target.closest("[data-tip]");
        if (el) html = el.getAttribute("data-tip");
    }
    if (!html) return;
    _ensureTooltip().innerHTML = html;
    _positionTooltip(e);
}

function hideTooltip() {
    if (_tooltipEl) {
        _tooltipEl.style.opacity = "0";
    }
}

// 下载链接白名单
function isDirectDownload(href) {
    return DOWNLOAD_EXTS.test(href);
}

async function downloadFile(url) {
    url = absoluteUrl(url);
    var ld = showLoading("下载", "正在发送到下载器...");
    try {
        var res = await apiPost("/api/call/downloader", { url: url });
        var failed = !res || !!res.error || res.status === "error";
        ld.done(
            res && res.message ? res.message : "",
            failed ? "err" : "ok",
            undefined,
            failed ? "下载失败" : "下载"
        );
    } catch (e) {
        ld.done(e.message || "请求失败", "err");
    }
}

function linkWithTooltip(href, innerHTML, os, opts) {
    opts = opts || {};
    if (opts.command) {
        var command = String(href);
        var space = command.search(/\s/);
        var first = space < 0 ? command : command.slice(0, space);
        var rest = space < 0 ? "" : command.slice(space);
        var commandTip =
            '<span class="text-ok font-semibold">' +
            escapeHtml(first) +
            "</span>" +
            escapeHtml(rest);
        return (
            "<span" +
            ' data-dl="' +
            escapeAttr(command) +
            '" class="cursor-pointer" data-tip="' +
            escapeAttr(commandTip) +
            '" onmouseenter="showTooltip(event)" onmouseleave="hideTooltip()"' +
            ' onclick="event.stopPropagation();copyCommandText(this.dataset.dl)">' +
            innerHTML +
            "</span>"
        );
    }
    var parts = href.split("/");
    var filename = parts[parts.length - 1];
    var tipHTML =
        escapeHtml(parts.slice(0, -1).join("/")) +
        "/" +
        '<span class="text-ok font-semibold">' +
        escapeHtml(filename) +
        "</span>";
    var hrefAttr = escapeAttr(href);
    var dl = opts.proxy || href;
    var attrs =
        ' href="' +
        hrefAttr +
        '" data-url="' +
        hrefAttr +
        '" data-dl="' +
        escapeAttr(dl) +
        '" class="no-underline" data-tip="' +
        escapeAttr(tipHTML) +
        '" onmouseenter="showTooltip(event)" onmouseleave="hideTooltip()"';
    var method = opts.method || "";
    var canDownload = isLocalAccess() && hasDownloader();
    var action;
    if (method === "browser") {
        action = "openUrl(this.dataset.dl)";
    } else if (method === "downloader") {
        action = canDownload
            ? "downloadFile(this.dataset.dl)"
            : "openUrl(this.dataset.dl)";
    } else if (os === "msvsix" || os === "openvsx" || isDirectDownload(href)) {
        action = canDownload
            ? "downloadFile(this.dataset.dl)"
            : "openUrl(this.dataset.dl)";
    } else {
        action = "openDownloadPage(this.dataset.dl)";
    }
    return (
        "<a" +
        attrs +
        ' onclick="event.stopPropagation();event.preventDefault();' +
        action +
        '">' +
        innerHTML +
        "</a>"
    );
}

// 链接弹窗：官网 + 各平台下载链接（含代理链接）
function openLinksModal(appId, site) {
    var r =
        typeof checkResults !== "undefined" && checkResults
            ? checkResults[appId]
            : null;
    if (!site && r) site = r.official_website;

    var items = [];
    var notes = [];
    if (site) {
        items.push({ label: "官网", url: site });
    } else {
        notes.push("无官网");
    }

    if (!r || !r.platforms || Object.keys(r.platforms).length === 0) {
        notes.push("尚未检查更新，暂无下载地址");
    } else {
        var oses = Object.keys(r.platforms).sort(cmpPlatform);
        var noLink = [];
        var any = false;
        oses.forEach(function (os) {
            var p = r.platforms[os];
            var urls = typeof p.url === "string" ? [p.url] : p.url || [];
            var proxies =
                typeof p.proxy_url === "string"
                    ? [p.proxy_url]
                    : p.proxy_url || [];
            if (urls.length === 0) {
                noLink.push(os);
                return;
            }
            urls.forEach(function (u, i) {
                any = true;
                items.push({
                    label: p.is_command ? os + " · 命令" : os,
                    url: u,
                    command: !!p.is_command
                });
                if (!p.is_command && proxies[i])
                    items.push({ label: os + " · 代理", url: proxies[i] });
            });
        });
        if (!any) notes.push("无下载地址");
        else if (noLink.length > 0)
            notes.push("无下载地址：" + noLink.join("、"));
    }

    var body = items
        .map(function (it, i) {
            return linkItem(it, i === 0);
        })
        .join("");
    body += notes
        .map(function (n) {
            return (
                '<div class="text-xs text-sub px-1 py-1.5">' +
                escapeHtml(n) +
                "</div>"
            );
        })
        .join("");

    showModal(
        '<div class="flex items-center justify-between mb-3">' +
            '<div class="text-base font-bold">官网/下载地址</div>' +
            '<button onclick="closeModal(this.closest(\'.fixed\'))" class="w-7 h-7 flex items-center justify-center rounded-control border border-bord bg-transparent text-sub cursor-pointer hover:bg-active hover:text-text">&times;</button>' +
            "</div>" +
            '<div class="max-h-[70vh] overflow-y-auto -mr-2 pr-2">' +
            body +
            "</div>",
        true
    );
}

function linkItem(it, autofocus) {
    var raw = escapeAttr(it.command ? it.url : absoluteUrl(it.url));
    var cls =
        'class="px-2.5 py-1 rounded-chip border border-bord bg-transparent text-sub text-xs cursor-pointer hover:bg-active hover:text-text"';
    var copyBtn =
        '<button data-url="' +
        raw +
        (autofocus ? " data-autofocus" : "") +
        ' onclick="copyLink(this)" ' +
        cls +
        ">复制</button>";
    var openBtn = it.command
        ? ""
        : '<button data-url="' +
          raw +
          '" onclick="openUrl(this.dataset.url)" ' +
          cls +
          ">打开</button>";
    return (
        '<div class="mb-5">' +
        '<div class="flex items-center justify-between mb-1.5">' +
        '<div class="text-sm text-text font-medium">' +
        escapeHtml(it.label) +
        "</div>" +
        '<div class="flex gap-2">' +
        copyBtn +
        openBtn +
        "</div>" +
        "</div>" +
        '<input value="' +
        raw +
        '" spellcheck="false" class="input w-full">' +
        "</div>"
    );
}

// 复制文本；失败时返回 rejected promise，由调用方提示，避免假装成功
function copyToClipboard(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
        return navigator.clipboard.writeText(text);
    }
    // 非安全上下文（例如通过局域网 IP 访问）没有 Clipboard API，退回 execCommand
    return new Promise(function (resolve, reject) {
        var ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        var ok = false;
        try {
            ok = document.execCommand("copy");
        } catch (e) {
            ok = false;
        }
        ta.remove();
        if (ok) resolve();
        else reject(new Error("复制失败"));
    });
}

// 复制按钮的通用反馈：成功「已复制」，失败「复制失败」，1.5 秒后还原
function copyButton(btn, text) {
    var original = btn.textContent;
    var apply = function (label) {
        btn.textContent = label;
        setTimeout(function () {
            btn.textContent = original;
        }, 1500);
    };
    copyToClipboard(text === undefined ? btn.dataset.url : text).then(
        function () {
            apply("已复制");
        },
        function () {
            apply("复制失败");
        }
    );
}

function copyLink(btn) {
    copyButton(btn);
}

function copyCommandText(text) {
    copyToClipboard(text).then(
        function () {
            _makeToast("已复制命令", escapeHtml(text), "bg-ok", "bg-ok/80", 3);
        },
        function () {
            _makeToast("复制失败", "未能写入剪贴板", "bg-err", "bg-err/80", 5);
        }
    );
}

// 纯文本提示
function tipAttr(html) {
    return (
        ' data-tip="' +
        escapeAttr(html) +
        '" onmouseenter="showTooltip(event)" onmouseleave="hideTooltip()"'
    );
}

// 外部地址弹窗（桌面壳内无法拉起浏览器时展示）
function externalUrlModal(url, opts) {
    opts = opts || {};
    var urlAttr = escapeAttr(url);
    var cancelBtn =
        '<button onclick="closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">取消</button>';
    var copyBtn =
        '<button data-url="' +
        urlAttr +
        '" onclick="copyButton(this)" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">复制链接</button>';
    var openBtn =
        '<button data-url="' +
        urlAttr +
        '" onclick="openUrl(this.dataset.url);closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-2 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer hover:opacity-90">打开</button>';
    var extra = opts.showDownloader
        ? '<button data-url="' +
          urlAttr +
          '" onclick="downloadFile(this.dataset.url);closeModal(this.closest(\'.fixed\'))" class="w-full px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">仍然发送到下载器</button>'
        : "";
    showModal(
        '<div class="text-base font-bold mb-3">外部地址</div>' +
            '<p class="text-text text-sm mb-3 leading-relaxed">' +
            opts.text +
            "</p>" +
            '<p class="select-text text-text text-xs break-all bg-bg rounded-control px-3 py-2 border border-bord-mid mb-4 leading-relaxed">' +
            escapeHtml(url) +
            "</p>" +
            '<div class="flex gap-2">' +
            cancelBtn +
            copyBtn +
            openBtn +
            "</div>" +
            extra
    );
}

// 非白名单下载链接弹窗
function openDownloadPage(url) {
    externalUrlModal(url, {
        text: "此链接看起来不是一个常见的文件，或许是一个网页而非安装包。<br />是否要在外部浏览器打开？",
        showDownloader: isLocalAccess() && hasDownloader()
    });
}

function openExternalUrl(url) {
    externalUrlModal(url, {
        text: "将会在浏览器中打开此链接。",
        showDownloader: false
    });
}

// 确认弹窗
// opts: { title, okText, danger }
function confirmDialog(msg, cb, opts) {
    opts = opts || {};
    var title = opts.title
        ? '<div class="text-base font-bold mb-2">' +
          escapeHtml(opts.title) +
          "</div>"
        : "";
    var okText = opts.okText || "确认";
    var okClass = opts.danger
        ? "bg-err hover:opacity-90"
        : "bg-accent hover:opacity-90";
    var el = showModal(
        title +
            '<p class="text-sm mb-4 leading-relaxed">' +
            escapeHtml(msg) +
            "</p>" +
            '<div class="flex gap-2">' +
            '<button onclick="closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">取消</button>' +
            '<button id="btn-confirm-exec" class="flex-1 px-4 py-2 rounded-control text-white text-sm font-semibold cursor-pointer ' +
            okClass +
            '">' +
            escapeHtml(okText) +
            "</button>" +
            "</div>"
    );
    var confirmBtn = el.querySelector("#btn-confirm-exec");
    confirmBtn.onclick = function () {
        // 弹窗有 200ms 淡出，淡出期间按钮仍可点击，避免双击重复执行
        if (confirmBtn.disabled) return;
        confirmBtn.disabled = true;
        closeModal(confirmBtn.closest(".fixed"));
        cb();
    };
}

// 弹窗内可聚焦元素，用于 Tab 循环
function modalFocusables(root) {
    return Array.prototype.filter.call(
        root.querySelectorAll(
            'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
        ),
        function (n) {
            return !n.disabled && n.getClientRects().length > 0;
        }
    );
}

// 弹窗
function showModal(html, wide) {
    const el = document.createElement("div");
    el.className =
        "fixed inset-0 z-[51] flex items-center justify-center bg-scrim-soft backdrop-blur-sm transition-opacity duration-200";
    el.style.opacity = "0";
    // 只有按下和松开都落在遮罩本身才关闭。
    // 在弹窗内选中文本或拖到弹窗外面再松手时，click 的 target 也会是遮罩，
    // 只看 target 会误关（链接弹窗里选链接时很容易触发）。
    var downOnOverlay = false;
    var upOnOverlay = false;
    el.addEventListener("mousedown", function (e) {
        downOnOverlay = e.target === el;
    });
    el.addEventListener("mouseup", function (e) {
        upOnOverlay = e.target === el;
    });
    el.onclick = function (e) {
        if (e.target === el && downOnOverlay && upOnOverlay) closeModal(el);
        downOnOverlay = false;
        upOnOverlay = false;
    };
    // 关闭后把焦点还给打开弹窗的元素
    el._prevFocus = document.activeElement;
    el.addEventListener("keydown", function (e) {
        if (e.key === "Escape") {
            e.preventDefault();
            closeModal(el);
            return;
        }
        if (e.key !== "Tab") return;
        var items = modalFocusables(el);
        if (!items.length) return;
        var first = items[0];
        var last = items[items.length - 1];
        if (e.shiftKey && document.activeElement === first) {
            e.preventDefault();
            last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
            e.preventDefault();
            first.focus();
        }
    });
    const size = wide
        ? "min-w-[560px] max-w-[780px]"
        : "min-w-[400px] max-w-[520px]";
    el.innerHTML = `<div class="bg-surface-alt border border-bord rounded-card p-6 ${size} shadow-overlay transition-all duration-200 max-h-[85vh] overflow-y-auto" style="opacity:0;transform:scale(.95)">${html}</div>`;
    document.body.appendChild(el);
    lockScroll();
    requestAnimationFrame(function () {
        el.style.opacity = "1";
        el.firstElementChild.style.opacity = "1";
        el.firstElementChild.style.transform = "scale(1)";
        var preferred = el.querySelector("[data-autofocus]");
        if (preferred) {
            preferred.focus();
        } else {
            var items = modalFocusables(el);
            if (items.length) items[0].focus();
        }
    });
    return el;
}

function closeModal(el) {
    if (!el || el._closing) return;
    el._closing = true;
    var back = el._prevFocus;
    unlockScroll();
    el.style.opacity = "0";
    if (el.firstElementChild) {
        el.firstElementChild.style.opacity = "0";
        el.firstElementChild.style.transform = "scale(.95)";
    }
    setTimeout(function () {
        el.remove();
    }, 200);
    if (back && typeof back.focus === "function") back.focus();
}

// 视图切换动画
function showView(el) {
    if (!el || !el.classList.contains("hidden")) return;
    el.classList.remove("hidden");
    el.style.animation = "none";
    el.offsetHeight; // force reflow
    el.style.animation = "";
}

function hideView(el) {
    if (!el || el.classList.contains("hidden")) return;
    el.style.opacity = "0";
    el.style.transition = "opacity .1s ease";
    setTimeout(function () {
        el.classList.add("hidden");
        el.style.opacity = "";
        el.style.transition = "";
    }, 100);
}

function swapView(hideEl, showEl) {
    if (hideEl) hideView(hideEl);
    if (showEl)
        setTimeout(
            function () {
                showView(showEl);
            },
            hideEl ? 60 : 0
        );
}

// 原地刷新：淡出 → 回调 → 淡入（总耗时尽量短）
function refreshView(el, updateFn) {
    if (!el || el.classList.contains("hidden")) {
        updateFn();
        showView(el);
        return;
    }
    el.style.transition = "opacity .1s ease";
    el.style.opacity = "0";
    setTimeout(function () {
        updateFn();
        el.style.opacity = "1";
        setTimeout(function () {
            el.style.transition = "";
        }, 100);
    }, 80);
}

// 进度遮罩期间锁定页面滚动，避免滚轮穿透；多个遮罩叠加时用计数平衡
var _scrollLocks = 0;
var _prevBodyOverflow = "";

function lockScroll() {
    if (_scrollLocks++ === 0) {
        _prevBodyOverflow = document.body.style.overflow;
        document.body.style.overflow = "hidden";
    }
}

function unlockScroll() {
    if (_scrollLocks > 0 && --_scrollLocks === 0) {
        document.body.style.overflow = _prevBodyOverflow;
    }
}

// 进度弹窗（全屏遮罩，不可关闭）

function showProgressModal(title, cancel) {
    var prevFocus = document.activeElement;
    var overlay = document.createElement("div");
    overlay.className =
        "fixed inset-0 z-[200] bg-scrim backdrop-blur-md flex items-center justify-center transition-opacity duration-200";
    overlay.style.opacity = "0";
    overlay.id = "progress-overlay";

    var card = document.createElement("div");
    card.className =
        "w-[440px] max-w-[90vw] flex flex-col items-center text-center transition-all duration-200";
    card.tabIndex = -1;
    card.style.outline = "none";
    card.style.opacity = "0";
    card.style.transform = "scale(.95)";
    card.innerHTML =
        '<h3 id="prog-title" class="text-lg font-bold text-text mb-1">' +
        escapeHtml(title) +
        "</h3>" +
        '<p id="prog-status" class="text-xs text-sub mb-3">准备中...</p>' +
        '<div class="w-full bg-[rgba(128,128,128,.2)] rounded-pill h-2 overflow-hidden">' +
        '<div id="prog-bar" class="bg-accent h-full rounded-pill transition-all duration-300" style="width:0%"></div>' +
        "</div>" +
        '<button id="prog-cancel" class="mt-5 h-10 px-5 rounded-control border border-[rgba(220,38,38,.45)] bg-transparent text-[#dc2626] text-sm cursor-pointer hover:bg-[rgba(220,38,38,.1)]">终止</button>';
    overlay.appendChild(card);
    document.body.appendChild(overlay);
    lockScroll();

    // 背景设为 inert：鼠标由遮罩拦截，键盘和辅助技术也进不去，
    // 关闭时逐个还原，不影响本来就带 inert 的元素。
    var inerted = [];
    Array.prototype.forEach.call(document.body.children, function (node) {
        if (node === overlay || !node.hasAttribute) return;
        if (node.hasAttribute("inert")) return;
        node.setAttribute("inert", "");
        inerted.push(node);
    });

    // Tab 只在进度弹窗内循环；没有可聚焦元素时停在卡片上
    overlay.addEventListener("keydown", function (e) {
        if (e.key !== "Tab") return;
        var items = modalFocusables(overlay);
        if (!items.length) {
            e.preventDefault();
            card.focus();
            return;
        }
        var first = items[0];
        var last = items[items.length - 1];
        if (
            e.shiftKey &&
            (document.activeElement === first ||
                document.activeElement === card)
        ) {
            e.preventDefault();
            last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
            e.preventDefault();
            first.focus();
        }
    });

    requestAnimationFrame(function () {
        overlay.style.opacity = "1";
        card.style.opacity = "1";
        card.style.transform = "scale(1)";
        card.focus({ preventScroll: true });
    });

    // 终止：cancel 为 URL 字符串（POST）或回调函数
    var cancelTimer = null;
    var cancelling = false;
    if (cancel) {
        card.querySelector("#prog-cancel").onclick = function () {
            if (typeof cancel === "function") cancel();
            else fetch(cancel, { method: "POST" });
            // 终止后服务端可能还会发一两条进度，不能再覆盖标题和状态
            cancelling = true;
            var bar = card.querySelector("#prog-bar");
            bar.style.background = "var(--c-warn)";
            card.querySelector("#prog-title").textContent =
                title + " - 正在终止...";
            card.querySelector("#prog-status").textContent = "";
            card.querySelector("#prog-cancel").remove();
            // 被移除的按钮会把焦点丢到 body，拉回卡片，Tab 循环才不会断
            card.focus({ preventScroll: true });
            // 兜底：终止请求可能失败，任务也可能卡住不发 done，
            // 超时后给出明确状态并允许收起遮罩，避免永久阻断界面。
            cancelTimer = setTimeout(function () {
                cancelTimer = null;
                var status = card.querySelector("#prog-status");
                if (status)
                    status.textContent = "终止请求无响应，任务可能仍在后台运行";
                var actions = document.createElement("div");
                actions.className = "mt-3 flex justify-center";
                var btn = document.createElement("button");
                btn.textContent = "关闭";
                btn.className =
                    "px-3 py-1 rounded-control border border-bord bg-transparent text-sub text-xs cursor-pointer hover:bg-active hover:text-text";
                btn.onclick = close;
                actions.appendChild(btn);
                card.appendChild(actions);
            }, 15000);
        };
    }

    var closed = false;
    function close() {
        if (closed) return;
        closed = true;
        if (cancelTimer) {
            clearTimeout(cancelTimer);
            cancelTimer = null;
        }
        inerted.forEach(function (node) {
            node.removeAttribute("inert");
        });
        unlockScroll();
        overlay.style.opacity = "0";
        card.style.opacity = "0";
        card.style.transform = "scale(.95)";
        setTimeout(function () {
            overlay.remove();
        }, 200);
        if (prevFocus && typeof prevFocus.focus === "function") {
            prevFocus.focus({ preventScroll: true });
        }
    }

    return {
        setProgress: function (done, total) {
            var pct = total > 0 ? Math.round((done / total) * 100) : 0;
            if (!cancelling) {
                card.querySelector("#prog-title").textContent =
                    title + "（" + done + "/" + total + "）";
            }
            card.querySelector("#prog-bar").style.width = pct + "%";
        },
        setStatus: function (text) {
            if (cancelling) return;
            card.querySelector("#prog-status").textContent = text || "";
        },
        close: close
    };
}

// SSE 进度检查（批量）
// 检查进度。done 事件带本次检查的全部错误（见 core/server/check.go 的 checkErrs），
// 一次性交给 onDone 展示——不逐条弹 toast，也不再从结果缓存里反推。
async function asyncCheck(apiPath, body, onDone) {
    var res;
    try {
        res = await apiPost(apiPath, body);
    } catch (e) {
        showRequestError(e);
        return;
    }
    if (!res || !res.task_id) {
        // 接口报错（例如已有检查任务在跑）已由 _handleResponse 提示，
        // 不能再当成“没有可检查的内容”
        if (res && res.error) return;
        if (onDone) onDone(false, [], 0, true); // 空选择：也要给一句提示
        return;
    }
    var taskId = res.task_id;
    var pm = showProgressModal(
        "检查更新",
        API + "/api/progress/cancel/" + taskId
    );
    var settled = false;
    var reconnects = 0;
    var evt = new EventSource(API + "/api/progress/" + taskId);

    function finish(d, lost) {
        if (settled) return;
        settled = true;
        evt.close();
        pm.close();
        // 终止提示统一由 showCheckDone 展示，这里不再额外弹一个
        onDone(!!d.cancelled, d.errors || [], d.overflow || 0, false, !!lost);
    }

    evt.onmessage = function (e) {
        var d;
        try {
            d = JSON.parse(e.data);
        } catch (err) {
            console.warn("[progress] 无法解析进度消息", e.data);
            finish({ cancelled: false, errors: [], overflow: 0 }, true);
            return;
        }
        if (d.step === "done") {
            finish(d);
            return;
        }
        if (d.step === "app") {
            pm.setProgress(d.done, d.total);
            pm.setStatus(d.name);
        }
    };

    // 连接断了不代表检查结束，绝不能在这里报“完成”。
    // EventSource 默认会自动重连，而服务端在任务结束后仍保留一段时间
    // （progressRetain），期间重连能从 Replay() 拿回同一条 done（含错误列表）。
    // 所以这里只做兜底：反复重连仍拿不到，就按“连接中断”收口，由调用方提示
    // 任务可能仍在后台继续，不能显示成检查完成。
    evt.onerror = function () {
        if (settled) return;
        if (++reconnects >= 8) {
            finish({ cancelled: false, errors: [], overflow: 0 }, true);
        }
    };
}

// SSE 进度拉取规则
function startSyncProgress(taskId) {
    var sourcesSkipped = 0,
        sourcesUpdated = 0,
        sourcesFailed = 0,
        filesTotal = 0,
        fileErrors = 0;
    var pm = showProgressModal(
        "拉取规则",
        API + "/api/progress/cancel/" + taskId
    );
    var settled = false;
    var reconnects = 0;
    var evt = new EventSource(API + "/api/progress/" + taskId);

    // 连接中断或消息无法解析：任务可能仍在后台，明确提示后收口
    function finishLost() {
        if (settled) return;
        settled = true;
        evt.close();
        pm.close();
        _makeToast(
            "错误",
            "进度连接中断，规则拉取可能仍在后台继续",
            "bg-err",
            "bg-err/80",
            0
        );
        if (typeof loadSources === "function") loadSources();
    }

    evt.onmessage = function (e) {
        var d;
        try {
            d = JSON.parse(e.data);
        } catch (err) {
            console.warn("[progress] 无法解析进度消息", e.data);
            finishLost();
            return;
        }
        if (d.step === "done") {
            settled = true;
            evt.close();
            pm.close();
            var parts = [];
            if (d.sources_skipped > 0)
                parts.push(d.sources_skipped + " 个源已是最新，跳过");
            if (d.sources_updated > 0)
                parts.push(
                    d.sources_updated + " 个源已更新，共 " + d.files + " 条规则"
                );
            else if (d.sources_updated == 0 && d.sources_total > 0)
                parts.push("无任何规则源需要更新");
            var failures = d.failures || [];
            var failedSources = d.sources_failed || 0;
            if (failures.length > 0) {
                var lines = [];
                for (var i = 0; i < failures.length && i < 20; i++) {
                    var f = failures[i];
                    lines.push(
                        escapeHtml(f.source) +
                            (f.file ? "/" + escapeHtml(f.file) : "") +
                            "：" +
                            escapeHtml(f.error)
                    );
                }
                if (failures.length > 20)
                    lines.push("...还有 " + (failures.length - 20) + " 条");
                parts.push(
                    failedSources + " 个源更新失败：<br>" + lines.join("<br>")
                );
            } else if (d.file_errors > 0) {
                parts.push(d.file_errors + " 条规则下载失败");
            }
            if (d.cancelled) {
                _makeToast(
                    "已终止",
                    "取消拉取，规则未被替换",
                    "bg-warn",
                    "bg-warn/80",
                    5
                );
                if (typeof loadSources === "function") loadSources();
                return;
            }
            var msg = parts.length > 0 ? parts.join("<br>") : "同步完成";
            var hasError =
                d.file_errors > 0 || failedSources > 0 || sourcesFailed > 0;
            showLoading("拉取规则", msg).done(msg, hasError ? "err" : "ok");
            if (typeof loadSources === "function") loadSources();
            return;
        }
        if (d.step === "error") {
            sourcesFailed++;
            pm.setStatus(d.name + " 获取失败");
            return;
        }
        if (d.step === "list") {
            pm.setStatus("正在拉取规则源 " + d.name);
            return;
        }
        if (d.step === "skip") {
            sourcesSkipped++;
            pm.setStatus(d.name + "，已是最新，跳过");
            return;
        }
        if (d.step === "source") {
            sourcesUpdated++;
            pm.setStatus(d.name + " 开始拉取");
            return;
        }
        if (d.step === "file") {
            if (d.done) pm.setProgress(d.done, d.total);
            if (d.name.indexOf("(失败)") >= 0) {
                fileErrors++;
            }
            pm.setStatus(d.name);
        }
        if (d.step === "write") {
            // 落盘阶段：进度条已满，只换状态文案
            pm.setStatus(d.name || "正在写入磁盘");
        }
        if (d.step === "start" && d.total) {
            pm.setProgress(0, d.total);
        }
    };
    // 与检查更新一致：EventSource 会自动重连，服务端也会保留一段时间的结果，
    // 短暂断线不直接关闭弹窗；反复重连仍拿不到才收口，并明确提示任务可能仍在后台。
    evt.onerror = function () {
        if (settled) return;
        if (++reconnects >= 8) {
            finishLost();
        }
    };
}

(function () {
    var SEEN_KEY = "serein_seen_events";
    var seen = {};
    try {
        seen = JSON.parse(sessionStorage.getItem(SEEN_KEY) || "{}") || {};
    } catch (e) {
        seen = {};
    }
    function remember(id) {
        seen[id] = 1;
        var keys = Object.keys(seen);
        for (var i = 0; i < keys.length - 200; i++) delete seen[keys[i]];
        try {
            sessionStorage.setItem(SEEN_KEY, JSON.stringify(seen));
        } catch (e) {}
    }
    function connectEvents() {
        var es = new EventSource(API + "/api/events");
        es.onmessage = function (e) {
            var d;
            try {
                d = JSON.parse(e.data);
            } catch (err) {
                console.warn("[events] 无法解析事件消息", e.data);
                return;
            }
            // 已处理过的事件（含历史回放）不再弹出；跨翻页/刷新保留
            if (d.id) {
                if (seen[d.id]) return;
                remember(d.id);
            }
            var body = escapeHtml(d.message).replace(/\n/g, "<br>");
            // 消失时间在此显式给出；需要常驻的由后端把 sticky 置 true，
            // 前端不按 context 猜
            var secs = d.sticky
                ? 0
                : TOAST_TTL[d.level] !== undefined
                  ? TOAST_TTL[d.level]
                  : 8;
            var style = TOAST_STYLE[d.level];
            if (style) {
                _makeToast(
                    style.title + ": " + (d.context || "后端"),
                    body,
                    style.head,
                    style.body,
                    secs
                );
            }
        };
        es.onerror = function () {
            es.close();
            setTimeout(connectEvents, 3000);
        };
    }
    connectEvents();
})();

// 全局 "/" 跳转到搜索页（搜索页内自行聚焦输入框）
document.addEventListener("keydown", function (e) {
    if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
    // 进度遮罩（检查更新 / 拉取）打开时，阻断跳转
    if (document.getElementById("progress-overlay")) return;
    var t = e.target;
    if (t) {
        var tag = t.tagName;
        if (
            tag === "INPUT" ||
            tag === "TEXTAREA" ||
            tag === "SELECT" ||
            t.isContentEditable
        )
            return;
    }
    var p = location.pathname;
    if (p === "/search" || p === "/search.html") return;
    e.preventDefault();
    location.href = "/search";
});
