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
                    t(style.titleKey) +
                        ": " +
                        (d.context || t("events.contextBackend")),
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
