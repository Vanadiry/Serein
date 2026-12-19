// 通知组件
var _toastStack = [];
var _toastRegion = null;
var _toastStackEl = null;
var _toastVisRaf = 0;

// 各 level 的配色与默认标题
var TOAST_STYLE = {
    ok: { head: "bg-ok", body: "bg-ok/80", titleKey: "common.success" },
    warn: { head: "bg-warn", body: "bg-warn/80", titleKey: "common.warning" },
    err: { head: "bg-err", body: "bg-err/80", titleKey: "common.error" }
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
            var pad = parseFloat(getComputedStyle(stack).paddingBottom) || 0;
            var viewTop = region.scrollTop;
            var viewBottom = viewTop + region.clientHeight;
            if (bottom + pad > viewBottom) {
                region.scrollTop = bottom + pad - region.clientHeight;
            } else if (top < viewTop) {
                region.scrollTop = top;
            }
        }
        _refreshToastVisibility();
    });
}

function _toastReducedMotion() {
    return (
        window.matchMedia &&
        window.matchMedia("(prefers-reduced-motion: reduce)").matches
    );
}

function _lockToastRegionSize(region) {
    if (!region._toastSizeLocks) region._toastSizeLocks = 0;
    if (region._toastSizeLocks === 0) {
        // 内容未溢出时，动画期间锁定容器高度，避免容器先收缩把顶部 toast 裁掉
        region.style.height = region.getBoundingClientRect().height + "px";
        region.style.justifyContent = "flex-end";
    }
    region._toastSizeLocks++;
    setTimeout(function () {
        region._toastSizeLocks--;
        if (region._toastSizeLocks <= 0) {
            region._toastSizeLocks = 0;
            region.style.height = "";
            region.style.justifyContent = "";
            _refreshToastLayout();
        }
    }, 350);
}

function _toastAnimateOut(el) {
    var stack = _toastStackEl;
    if (!stack) return;
    var region = _toastRegion;
    if (region && region.scrollHeight <= region.clientHeight + 1) {
        _lockToastRegionSize(region);
    }
    var moving = [];
    _toastStack.forEach(function (t) {
        if (t.el === el || t.closed()) return;
        if (t.el.parentNode !== stack) return;
        var top = t.el.getBoundingClientRect().top;
        if (t.el._toastMoveAnim) {
            t.el._toastMoveAnim.cancel();
            t.el._toastMoveAnim = null;
        }
        moving.push({ el: t.el, top: top });
    });
    var rect = el.getBoundingClientRect();
    if (el._toastMoveAnim) {
        el._toastMoveAnim.cancel();
        el._toastMoveAnim = null;
    }
    el.style.transition = "opacity 300ms ease, transform 300ms ease";
    el.style.position = "fixed";
    el.style.left = rect.left + "px";
    el.style.top = rect.top + "px";
    el.style.width = rect.width + "px";
    el.style.right = "auto";
    el.style.bottom = "auto";
    el.style.margin = "0";
    // 退场 toast 放到其余 toast 下方，避免移动中的 toast 从它下面穿过时被遮挡
    el.style.zIndex = "199";
    el.style.pointerEvents = "none";
    document.body.appendChild(el);
    void el.offsetWidth;
    el.style.opacity = "0";
    el.style.transform = "translateY(8px)";

    var reduceMotion = _toastReducedMotion();
    moving.forEach(function (m) {
        var newTop = m.el.getBoundingClientRect().top;
        var delta = m.top - newTop;
        if (reduceMotion || Math.abs(delta) < 0.5) return;
        var anim = m.el.animate(
            [
                { transform: "translateY(" + delta + "px)" },
                { transform: "translateY(0)" }
            ],
            {
                duration: 300,
                easing: "cubic-bezier(0.4, 0, 0.2, 1)"
            }
        );
        m.el._toastMoveAnim = anim;
        anim.onfinish = function () {
            if (m.el._toastMoveAnim === anim) m.el._toastMoveAnim = null;
        };
        anim.oncancel = function () {
            if (m.el._toastMoveAnim === anim) m.el._toastMoveAnim = null;
        };
    });
}

// updateToastEl 更新已存在 toast 的配色与内容（保留右上角关闭按钮）
function updateToastEl(el, title, body, titleBg, bodyBg) {
    var head = el.children[0];
    var bodyEl = el.children[1];
    head.className =
        titleBg +
        " relative text-white font-semibold px-4 py-2 rounded-t-control flex items-center justify-between gap-3";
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
        "shrink-0 max-w-full rounded-control overflow-hidden shadow-overlay text-sm transition-all duration-300";
    el.style.opacity = "0";
    el.style.transform = "translateY(8px)";
    el.innerHTML =
        '<div><span class="truncate min-w-0 flex-1"></span><button type="button" data-toast-close aria-label="' +
        t("common.close") +
        '" class="cursor-pointer text-white opacity-60 hover:opacity-100 text-base leading-none border-0 bg-transparent p-0 shrink-0 w-6 h-6 -my-1 flex items-center justify-center">✕</button><div class="toast-bar" aria-hidden="true"><div class="toast-bar-fill"></div></div></div>' +
        "<div></div>";
    updateToastEl(el, title, body, titleBg, bodyBg);
    var bar = el.querySelector(".toast-bar");
    var barFill = el.querySelector(".toast-bar-fill");
    _toastStackEl.appendChild(el);
    requestAnimationFrame(function () {
        el.style.opacity = "1";
        el.style.transform = "translateY(0)";
    });

    var timer = null;
    var startedAt = 0;
    var remainingMs = 0;
    var ttlSec = 0;
    var barMode = "";
    var barTotalMs = 0;
    var barRaf = 0;
    var visible = false;
    var hovered = false;
    var focused = false;
    var closed = false;

    function showBar(mode) {
        barMode = mode;
        bar.classList.add("is-active");
        if (mode === "countdown") {
            barFill.style.transition = "none";
            renderCountdown();
        } else if (mode === "progress") {
            barFill.style.transition = "transform 0.2s linear";
        }
    }

    function hideBar() {
        barMode = "";
        stopBarLoop();
        barFill.style.transition = "none";
        bar.classList.remove("is-active");
    }

    function renderCountdown() {
        var rem = remainingMs;
        if (timer) {
            rem = Math.max(0, remainingMs - (Date.now() - startedAt));
        }
        var ratio = barTotalMs > 0 ? rem / barTotalMs : 0;
        ratio = Math.max(0, Math.min(1, ratio));
        barFill.style.transform = "scaleX(" + ratio + ")";
    }

    function stopBarLoop() {
        if (barRaf) {
            cancelAnimationFrame(barRaf);
            barRaf = 0;
        }
    }

    function startBarLoop() {
        if (barRaf || barMode !== "countdown") return;
        barRaf = requestAnimationFrame(function tick() {
            barRaf = 0;
            if (closed || barMode !== "countdown") return;
            renderCountdown();
            if (timer) {
                barRaf = requestAnimationFrame(tick);
            }
        });
    }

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
            startBarLoop();
        } else {
            if (timer) {
                remainingMs -= Date.now() - startedAt;
                if (remainingMs < 0) remainingMs = 0;
                clearTimeout(timer);
                timer = null;
            }
            stopBarLoop();
            if (barMode === "countdown") renderCountdown();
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
        barTotalMs = ttlSec * 1000;
        remainingMs = barTotalMs;
        startedAt = 0;
        if (ttlSec > 0) {
            showBar("countdown");
        } else {
            hideBar();
        }
        armTimer();
    }

    function close() {
        if (closed) return;
        closed = true;
        if (timer) {
            clearTimeout(timer);
            timer = null;
        }
        stopBarLoop();
        _toastAnimateOut(el);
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
        // setProgress(done, total) 或 setProgress(percent)
        // 用于常驻进度 toast；done() 后会自动切换为倒计时条或隐藏
        setProgress: function (done, total) {
            if (closed) return toast;
            var pct =
                total === undefined
                    ? Number(done)
                    : total > 0
                      ? (done / total) * 100
                      : 0;
            if (!isFinite(pct)) pct = 0;
            pct = Math.max(0, Math.min(100, pct));
            stopBarLoop();
            showBar("progress");
            barFill.style.transform = "scaleX(" + pct / 100 + ")";
            return toast;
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
            var tt = title || t(style.titleKey);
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
        title || t("common.loading"),
        body || "",
        "bg-warn",
        "bg-warn/80",
        0
    );
}
