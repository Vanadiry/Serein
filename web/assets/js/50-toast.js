// 通知组件
var _toastStack = [];
var _toastRegion = null;
var _toastStackEl = null;
var _toastVisRaf = 0;

// 各 level 的配色与默认标题
var TOAST_STYLE = {
    ok: { head: "bg-ok", body: "bg-ok/80", title: "成功" },
    warn: { head: "bg-warn", body: "bg-warn/80", title: "警告" },
    err: { head: "bg-err", body: "bg-err/80", title: "错误" }
};
// 各 level 的默认消失时间（秒）。0 = 常驻。
// 需要非默认行为时在调用点显式传第三个参数，不在此处按 context 分支。
var TOAST_TTL = { ok: 5, warn: 8, err: 0 };

function _ensureToastRegion() {
    if (_toastRegion && document.body.contains(_toastRegion))
        return _toastRegion;
    var region = document.createElement("div");
    region.id = "toast-region";
    region.className = "toast-region";
    var stack = document.createElement("div");
    stack.id = "toast-stack";
    stack.className = "toast-stack";
    region.appendChild(stack);
    region.addEventListener("scroll", _scheduleToastVisibility);
    document.body.appendChild(region);
    _toastRegion = region;
    _toastStackEl = stack;
    document.addEventListener("visibilitychange", _scheduleToastVisibility);
    window.addEventListener("resize", function () {
        _refreshToastLayout();
    });
    return region;
}

function _scheduleToastVisibility() {
    if (_toastVisRaf) return;
    _toastVisRaf = requestAnimationFrame(function () {
        _toastVisRaf = 0;
        _refreshToastVisibility();
    });
}

function _toastFullyVisible(el, region) {
    if (!_toastStackEl) return false;
    var top = _toastStackEl.offsetTop + el.offsetTop;
    var bottom = top + el.offsetHeight;
    var viewTop = region.scrollTop;
    var viewBottom = viewTop + region.clientHeight;
    return (
        el.offsetHeight > 0 && top >= viewTop - 1 && bottom <= viewBottom + 1
    );
}

function _refreshToastVisibility() {
    var region = _toastRegion;
    if (!region || !document.body.contains(region)) return;
    _toastStack = _toastStack.filter(function (t) {
        return !t.closed();
    });
    region.classList.toggle(
        "is-scrollable",
        region.scrollHeight > region.clientHeight + 1
    );
    var pageVisible = document.visibilityState !== "hidden";
    _toastStack.forEach(function (t) {
        t.setVisible(pageVisible && _toastFullyVisible(t.el, region));
    });
}

function _refreshToastLayout(toastEl) {
    requestAnimationFrame(function () {
        var region = _toastRegion;
        var stack = _toastStackEl;
        if (!region || !stack) return;
        if (toastEl && region.scrollHeight > region.clientHeight + 1) {
            var top = stack.offsetTop + toastEl.offsetTop;
            var bottom = top + toastEl.offsetHeight;
            var viewTop = region.scrollTop;
            var viewBottom = viewTop + region.clientHeight;
            if (bottom > viewBottom) {
                region.scrollTop = bottom - region.clientHeight;
            } else if (top < viewTop) {
                region.scrollTop = top;
            }
        }
        _refreshToastVisibility();
    });
}

// updateToastEl 更新已存在 toast 的配色与内容（保留右上角关闭按钮）
function updateToastEl(el, title, body, titleBg, bodyBg) {
    var head = el.querySelector("div:first-child");
    var bodyEl = el.querySelector("div:last-child");
    head.className =
        titleBg +
        " text-white font-semibold px-4 py-2 rounded-t-control flex items-center justify-between gap-3";
    head.querySelector("span:first-child").textContent = title;
    bodyEl.className =
        bodyBg +
        " text-white px-4 py-2 rounded-b-control max-h-[60vh] overflow-y-auto break-words" +
        (titleBg === "bg-ok" ? "" : " select-text");
    bodyEl.innerHTML = body || "";
}

function _makeToast(title, body, titleBg, bodyBg, autoCloseSec) {
    _ensureToastRegion();
    var el = document.createElement("div");
    el.className =
        "shrink-0 max-w-full rounded-control shadow-overlay text-sm transition-all duration-300";
    el.style.opacity = "0";
    el.style.transform = "translateY(8px)";
    el.innerHTML =
        '<div><span class="truncate min-w-0 flex-1"></span><button type="button" data-toast-close aria-label="关闭" class="cursor-pointer text-white opacity-60 hover:opacity-100 text-base leading-none border-0 bg-transparent p-0 shrink-0 w-6 h-6 -my-1 flex items-center justify-center">✕</button></div>' +
        "<div></div>";
    updateToastEl(el, title, body, titleBg, bodyBg);
    _toastStackEl.appendChild(el);
    requestAnimationFrame(function () {
        el.style.opacity = "1";
        el.style.transform = "translateY(0)";
    });

    var timer = null;
    var startedAt = 0;
    var remainingMs = 0;
    var ttlSec = 0;
    var visible = false;
    var hovered = false;
    var focused = false;
    var closed = false;

    function armTimer() {
        if (closed) return;
        var shouldRun =
            ttlSec > 0 &&
            remainingMs > 0 &&
            visible &&
            !hovered &&
            !focused &&
            document.visibilityState !== "hidden";
        if (shouldRun) {
            if (!timer) {
                startedAt = Date.now();
                timer = setTimeout(close, remainingMs);
            }
        } else {
            if (timer) {
                remainingMs -= Date.now() - startedAt;
                if (remainingMs < 0) remainingMs = 0;
                clearTimeout(timer);
                timer = null;
            }
            if (ttlSec > 0 && remainingMs <= 0) {
                close();
            }
        }
    }

    function setAutoClose(secs) {
        ttlSec = secs > 0 ? secs : 0;
        if (timer) {
            clearTimeout(timer);
            timer = null;
        }
        remainingMs = ttlSec * 1000;
        startedAt = 0;
        armTimer();
    }

    function close() {
        if (closed) return;
        closed = true;
        if (timer) {
            clearTimeout(timer);
            timer = null;
        }
        el.style.opacity = "0";
        el.style.transform = "translateY(8px)";
        _scheduleToastVisibility();
        setTimeout(function () {
            el.remove();
            _toastStack = _toastStack.filter(function (t) {
                return !t.closed();
            });
            _refreshToastLayout();
        }, 300);
    }

    el.querySelector("[data-toast-close]").onclick = function (e) {
        e.stopPropagation();
        close();
    };
    // 成功 toast 可整块点击关闭
    if (titleBg === "bg-ok") {
        el.style.cursor = "pointer";
        el.onclick = close;
    }

    el.addEventListener("mouseenter", function () {
        hovered = true;
        armTimer();
    });
    el.addEventListener("mouseleave", function () {
        hovered = false;
        armTimer();
    });
    el.addEventListener("focusin", function () {
        focused = true;
        armTimer();
    });
    el.addEventListener("focusout", function (e) {
        focused = el.contains(e.relatedTarget);
        armTimer();
    });

    var toast = {
        el: el,
        closed: function () {
            return closed;
        },
        setVisible: function (v) {
            if (visible === v) return;
            visible = v;
            armTimer();
        },
        close: close,
        // done(body, level, ttl, title)
        //   level: "ok" | "warn" | "err"  决定配色与默认标题
        //   ttl:   秒；0 = 常驻不自动消失；省略则取 TOAST_TTL[level]
        // 传 true/false 作为 level 视为旧的 isError，兼容旧调用。
        done: function (body, level, ttl, title) {
            if (level === true || level === false) {
                level = level ? "err" : "ok";
                ttl = undefined;
                title = undefined;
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
            if (level !== "err" && secs > 0) {
                el.style.cursor = "pointer";
                el.onclick = close;
            } else {
                el.style.cursor = "";
                el.onclick = null;
            }
            setAutoClose(secs);
            _refreshToastLayout(el);
        }
    };
    _toastStack.push(toast);
    if (autoCloseSec > 0) {
        setAutoClose(autoCloseSec);
    } else {
        ttlSec = 0;
    }
    _refreshToastVisibility();
    _refreshToastLayout(el);

    return toast;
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
