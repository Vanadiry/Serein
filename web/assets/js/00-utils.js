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

// HTML 转义、属性转义和 Switch 结构由 web-base 提供
window.escapeHtml = window.wb.escapeHtml;
window.escapeAttr = window.wb.escapeAttr;
window.switchHtml = window.wb.switchHtml;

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
  return h === "127.0.0.1" || h === "localhost" || h === "::1" || h === "[::1]";
}
// 是否配置了外部下载器
function hasDownloader() {
  return SEREIN_DOWNLOADER_TYPE === "downloader";
}
// URL 补全和协议校验由 web-base 提供
window.absoluteUrl = window.wb.absoluteUrl;
window.isAllowedUrl = window.wb.isAllowedUrl;
// 打开链接：桌面壳经服务端拉起系统浏览器；浏览器里直接开新标签
function openUrl(url) {
  if (!url) return;
  var abs = absoluteUrl(url);
  if (!isAllowedUrl(abs)) {
    window.createToast({
      title: t("errors.openBlockedTitle"),
      body: t("errors.openBlockedScheme", {
        url: escapeHtml(String(url).slice(0, 120))
      }),
      titleClass: "bg-toast-warning",
      bodyClass: "bg-toast-warning/80",
      duration: 5,
      replace: false
    });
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
    !window.SEREIN_PREFS || window.SEREIN_PREFS.highlight_updates !== "false"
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
