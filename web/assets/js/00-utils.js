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
// 仅本机访问时允许调用外部下载器；远程访问一律交给远端浏览器
function canUseDownloader() {
  return isLocalAccess() && hasDownloader();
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

// 常见网络与服务端错误归类，供检查与规则同步的失败弹窗复用
var ERROR_CHALLENGE_PATTERNS = [
  "challenges.cloudflare.com",
  "_cf_chl_opt",
  "cf_chl",
  "turnstile",
  "captcha",
  "recaptcha",
  "hcaptcha",
  "/cdn-cgi/challenge-platform",
  "akamai",
  "challenge-platform",
  "distil",
  "perimeterx",
  "datadome",
  "imperva",
  "incapsula",
  "sucuri",
  "Just a moment",
  "Checking your browser"
];
function isChallengeError(msg) {
  if (!/\bHTTP 403\b/.test(msg)) return false;
  for (var i = 0; i < ERROR_CHALLENGE_PATTERNS.length; i++) {
    if (msg.indexOf(ERROR_CHALLENGE_PATTERNS[i]) !== -1) return true;
  }
  return false;
}
function errorHintKeys(messages) {
  var flags = {
    rateLimit: false,
    abuse: false,
    challenge: false,
    privateBlocked: false,
    network: false,
    server: false
  };
  (messages || []).forEach(function (message) {
    var msg = String(message || "");
    var lower = msg.toLowerCase();
    if (msg.indexOf("API rate limit exceeded") !== -1) flags.rateLimit = true;
    if (msg.indexOf("abuse detection") !== -1) flags.abuse = true;
    if (isChallengeError(msg)) flags.challenge = true;
    if (
      (msg.indexOf("私网地址") !== -1 && msg.indexOf("已拦截") !== -1) ||
      (lower.indexOf("private address") !== -1 &&
        lower.indexOf("blocked") !== -1)
    ) {
      flags.privateBlocked = true;
    }
    if (
      lower.indexOf("reset by peer") !== -1 ||
      lower.indexOf("connection reset") !== -1 ||
      lower.indexOf("broken pipe") !== -1 ||
      lower.indexOf("unexpected eof") !== -1 ||
      lower.indexOf("i/o timeout") !== -1 ||
      lower.indexOf("tls handshake timeout") !== -1 ||
      lower.indexOf("client.timeout") !== -1 ||
      lower.indexOf("no such host") !== -1
    ) {
      flags.network = true;
    }
    if (
      /HTTP (?:429|5\d\d)/i.test(msg) ||
      lower.indexOf("backend.max_conn") !== -1
    ) {
      flags.server = true;
    }
  });
  var keys = [];
  if (flags.rateLimit) keys.push("check.tipRateLimit");
  if (flags.abuse) keys.push("check.tipAbuse");
  if (flags.challenge) keys.push("check.tipChallenge");
  if (flags.privateBlocked) keys.push("check.tipPrivate");
  if (flags.network) keys.push("check.tipNetwork");
  if (flags.server) keys.push("check.tipServer");
  return keys;
}
window.isChallengeError = isChallengeError;
window.errorHintKeys = errorHintKeys;

window.linkWithTooltip = linkWithTooltip;
