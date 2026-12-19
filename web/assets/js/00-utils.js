// Serein shared JS — API 封装、顶栏、公共函数
var SEREIN_DOWNLOADER = "__DL__";
var SEREIN_DOWNLOADER_TYPE = "__DL_TYPE__";
var DOWNLOAD_EXTS = /(?!)/;
const API = window.location.origin;

// 平台展示顺序+比较器
var PLATFORM_ORDER = ["windows", "macos", "linux", "ios", "android", "font"];
function platformRank(os) {
    var i = PLATFORM_ORDER.indexOf(os);
    return i < 0 ? PLATFORM_ORDER.length : i;
}
function cmpPlatform(a, b) {
    var d = platformRank(a) - platformRank(b);
    if (d !== 0) return d;
    return a < b ? -1 : a > b ? 1 : 0;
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

// 通用 switch 开关：返回隐藏 checkbox 与轨道，配合 .switch / .switch-input 样式使用
function switchHtml(id, checked) {
    return (
        '<input id="' +
        escapeAttr(id) +
        '" type="checkbox" class="switch-input sr-only"' +
        (checked ? " checked" : "") +
        '><span class="switch' +
        (checked ? " is-on" : "") +
        '" aria-hidden="true"></span>'
    );
}
window.switchHtml = switchHtml;

// 文本转义后，将箭头包装为系统字体以统一字形
function formatArrowHtml(s) {
    return escapeHtml(s).replace(/→/g, '<span class="font-ui">→</span>');
}
window.formatArrowHtml = formatArrowHtml;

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
// 是否配置了外部下载器
function hasDownloader() {
    return SEREIN_DOWNLOADER_TYPE === "downloader";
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
            t("errors.openBlockedTitle"),
            t("errors.openBlockedScheme", {
                url: escapeHtml(String(url).slice(0, 120))
            }),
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

function highlightUpdatesEnabled() {
    return (
        !window.SEREIN_PREFS ||
        window.SEREIN_PREFS.highlight_updates !== "false"
    );
}

fetch(API + "/api/config")
    .then(function (r) {
        return r.json();
    })
    .then(function (d) {
        if (d.profile) setDownloadExts(d.profile.known_extensions);
    })
    .catch(function () {});

window.linkWithTooltip = linkWithTooltip;
window.closeModal = closeModal;
window.confirmDialog = confirmDialog;
