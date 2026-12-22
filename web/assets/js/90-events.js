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
      var LEVELS = {
        ok: {
          head: "bg-toast-success",
          body: "bg-toast-success/80",
          titleKey: "common.success",
          ttl: 5
        },
        success: {
          head: "bg-toast-success",
          body: "bg-toast-success/80",
          titleKey: "common.success",
          ttl: 5
        },
        warn: {
          head: "bg-toast-warning",
          body: "bg-toast-warning/80",
          titleKey: "common.warning",
          ttl: 8
        },
        warning: {
          head: "bg-toast-warning",
          body: "bg-toast-warning/80",
          titleKey: "common.warning",
          ttl: 8
        },
        err: {
          head: "bg-toast-error",
          body: "bg-toast-error/80",
          titleKey: "common.error",
          ttl: 0
        },
        error: {
          head: "bg-toast-error",
          body: "bg-toast-error/80",
          titleKey: "common.error",
          ttl: 0
        },
        info: {
          head: "bg-toast-progress",
          body: "bg-toast-progress/80",
          titleKey: "common.info",
          ttl: 5
        }
      };
      var style = LEVELS[d.level];
      if (style) {
        window.createToast({
          title: escapeHtml(
            t(style.titleKey) + ": " + (d.context || t("events.contextBackend"))
          ),
          body: body,
          titleClass: style.head,
          bodyClass: style.body,
          duration: d.sticky ? 0 : style.ttl,
          replace: false,
          merge: true
        });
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
  if (
    document.querySelector(
      '[data-wb-layer="progress"], .progress-overlay, #progress-overlay'
    )
  )
    return;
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
