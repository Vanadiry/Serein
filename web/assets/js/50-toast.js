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
