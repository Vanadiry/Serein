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

function formatElapsed(sec) {
    sec = Math.max(0, Math.floor(sec));
    if (sec < 60) return sec + "s";
    var m = Math.floor(sec / 60);
    var s = sec % 60;
    return m + ":" + (s < 10 ? "0" : "") + s;
}

function showProgressModal(title, cancel, opts) {
    opts = opts || {};
    var prevFocus = document.activeElement;
    var overlay = document.createElement("div");
    overlay.className =
        "fixed inset-0 z-[200] bg-scrim backdrop-blur-md flex items-center justify-center transition-opacity duration-200";
    overlay.style.opacity = "0";
    overlay.id = "progress-overlay";

    var card = document.createElement("div");
    card.className =
        "flex flex-col items-center text-center transition-all duration-200";
    card.style.width = opts.wide ? "min(92vw, 960px)" : "440px";
    card.style.maxWidth = opts.wide ? "92vw" : "90vw";
    card.tabIndex = -1;
    card.style.outline = "none";
    card.style.opacity = "0";
    card.style.transform = "scale(.95)";
    card.innerHTML =
        '<h3 id="prog-title" class="text-lg font-bold text-text mb-3">' +
        escapeHtml(title) +
        "</h3>" +
        '<p id="prog-status" class="text-xs text-sub mb-3">' +
        escapeHtml(t("progress.preparing")) +
        "</p>" +
        '<div class="w-full bg-[rgba(128,128,128,.2)] rounded-pill h-2 overflow-hidden">' +
        '<div id="prog-bar" class="bg-accent h-full rounded-pill transition-all duration-300" style="width:0%"></div>' +
        "</div>" +
        '<div id="prog-active-wrap" class="hidden w-full mt-4">' +
        '<div class="flex items-center justify-between text-xs text-sub mb-2">' +
        '<span id="prog-active-count"></span>' +
        '<span id="prog-elapsed"></span>' +
        "</div>" +
        '<div id="prog-active" class="grid gap-x-3 gap-y-1.5 content-start pr-3 text-left"></div>' +
        "</div>" +
        '<button id="prog-cancel" class="mt-5 h-10 px-5 rounded-control border border-[rgba(220,38,38,.45)] bg-transparent text-[#dc2626] text-sm cursor-pointer hover:bg-[rgba(220,38,38,.1)]">' +
        escapeHtml(t("progress.terminate")) +
        "</button>";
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
            card.querySelector("#prog-title").textContent = t(
                "progress.terminating",
                { title: title }
            );
            card.querySelector("#prog-status").textContent = "";
            var activeWrap = card.querySelector("#prog-active-wrap");
            if (activeWrap) activeWrap.classList.add("hidden");
            card.querySelector("#prog-cancel").remove();
            // 被移除的按钮会把焦点丢到 body，拉回卡片，Tab 循环才不会断
            card.focus({ preventScroll: true });
            // 兜底：终止请求可能失败，任务也可能卡住不发 done，
            // 超时后给出明确状态并允许收起遮罩，避免永久阻断界面。
            cancelTimer = setTimeout(function () {
                cancelTimer = null;
                var status = card.querySelector("#prog-status");
                if (status) status.textContent = t("progress.cancelNoResponse");
                var activeWrap = card.querySelector("#prog-active-wrap");
                if (activeWrap) activeWrap.classList.add("hidden");
                var actions = document.createElement("div");
                actions.className = "mt-3 flex justify-center";
                var btn = document.createElement("button");
                btn.textContent = t("progress.close");
                btn.className =
                    "px-3 py-1 rounded-control border border-bord bg-transparent text-sub text-xs cursor-pointer hover:bg-active hover:text-text";
                btn.onclick = close;
                actions.appendChild(btn);
                card.appendChild(actions);
            }, 15000);
        };
    }

    var closed = false;
    var activeItems = [];
    function applyActiveTimes(times) {
        var listEl = card.querySelector("#prog-active");
        if (!listEl) return;
        var rows = listEl.children;
        for (var i = 0; i < rows.length && i < activeItems.length; i++) {
            var el = rows[i].querySelector("[data-prog-time]");
            if (!el) continue;
            var sec = times ? times[String(activeItems[i].id)] : undefined;
            el.textContent = sec === undefined || sec === null ? "" : sec + "s";
            var slow = sec !== undefined && sec !== null && sec >= 10;
            var labels = rows[i].querySelectorAll("[data-prog-label]");
            for (var j = 0; j < labels.length; j++) {
                labels[j].classList.toggle("text-warn", slow);
            }
            el.classList.toggle("text-warn", slow);
            el.classList.toggle("text-sub", !slow);
        }
    }
    function updateActiveOverflow() {
        var listEl = card.querySelector("#prog-active");
        if (!listEl) return;
        listEl.classList.toggle(
            "is-scrollable",
            listEl.scrollHeight > listEl.clientHeight + 1
        );
    }
    function close() {
        if (closed) return;
        closed = true;
        window.removeEventListener("resize", updateActiveOverflow);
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
                card.querySelector("#prog-title").textContent = t(
                    "progress.titleProgress",
                    { title: title, done: done, total: total }
                );
            }
            card.querySelector("#prog-bar").style.width = pct + "%";
        },
        setStatus: function (text) {
            if (cancelling || closed) return;
            card.querySelector("#prog-status").textContent = text || "";
        },
        setActive: function (slots, times) {
            if (cancelling || closed) return;
            var raw = Array.isArray(slots) ? slots : [];
            var list = raw
                .filter(function (item) {
                    return item && typeof item === "object";
                })
                .sort(function (a, b) {
                    return (a.slot || 0) - (b.slot || 0);
                });
            activeItems = list;
            var wrap = card.querySelector("#prog-active-wrap");
            var count = card.querySelector("#prog-active-count");
            var listEl = card.querySelector("#prog-active");
            var statusEl = card.querySelector("#prog-status");
            if (!wrap || !listEl || !count || !statusEl) return;
            statusEl.classList.add("hidden");
            wrap.classList.remove("hidden");
            count.textContent = t("progress.runningCount", {
                count: list.length
            });
            if (!list.length) {
                listEl.innerHTML =
                    '<div class="text-xs text-sub">' +
                    escapeHtml(t("progress.finishing")) +
                    "</div>";
                return;
            }
            listEl.innerHTML = list
                .map(function (item) {
                    var tracker = item.tracker_name || "";
                    var appId = item.app_id || item.label || "";
                    return (
                        '<div class="grid grid-cols-[7em_minmax(0,1fr)_auto] items-center gap-3 min-w-0 text-sm text-text" data-prog-id="' +
                        escapeAttr(String(item.id)) +
                        '">' +
                        '<span class="truncate text-left" data-prog-label title="' +
                        escapeAttr(tracker) +
                        '">' +
                        escapeHtml(tracker) +
                        "</span>" +
                        '<span class="truncate text-left" data-prog-label title="' +
                        escapeAttr(appId) +
                        '">' +
                        escapeHtml(appId) +
                        "</span>" +
                        '<span class="shrink-0 text-xs text-sub" data-prog-time></span>' +
                        "</div>"
                    );
                })
                .join("");
            applyActiveTimes(times);
            updateActiveOverflow();
        },
        setActiveTimes: function (times) {
            if (cancelling || closed) return;
            applyActiveTimes(times);
        },
        setElapsed: function (seconds) {
            if (cancelling || closed) return;
            var el = card.querySelector("#prog-elapsed");
            if (el)
                el.textContent = t("progress.elapsed", {
                    time: formatElapsed(seconds)
                });
        },
        close: close
    };
    window.addEventListener("resize", updateActiveOverflow);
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
        t("progress.checkTitle"),
        API + "/api/progress/cancel/" + taskId,
        { wide: true }
    );
    var settled = false;
    var reconnects = 0;
    var startedAt = Date.now();
    var activeStarted = new Map();
    var lastActive = [];
    var pendingActive = [];
    var activeRaf = 0;
    var elapsedTimer = setInterval(function () {
        if (settled) return;
        var now = Date.now();
        pm.setElapsed(Math.floor((now - startedAt) / 1000));
        if (lastActive.length) {
            pm.setActiveTimes(buildActiveTimes(now));
        }
    }, 1000);
    var evt = new EventSource(API + "/api/progress/" + taskId);

    function buildActiveTimes(now) {
        var times = {};
        for (var i = 0; i < lastActive.length; i++) {
            var item = lastActive[i];
            var key = String(item.id);
            var st = activeStarted.has(key) ? activeStarted.get(key) : now;
            times[key] = Math.floor((now - st) / 1000);
        }
        return times;
    }

    pm.setElapsed(0);

    function flushActive() {
        activeRaf = 0;
        if (settled) return;
        pm.setActive(pendingActive, buildActiveTimes(Date.now()));
    }

    function finish(d, lost) {
        if (settled) return;
        settled = true;
        if (elapsedTimer) {
            clearInterval(elapsedTimer);
            elapsedTimer = null;
        }
        if (activeRaf) {
            cancelAnimationFrame(activeRaf);
            activeRaf = 0;
        }
        evt.close();
        pm.close();
        // 终止提示统一由 showCheckDone 展示，这里不再额外弹一个
        onDone(
            !!d.cancelled,
            d.errors || [],
            d.overflow || 0,
            false,
            !!lost,
            d.failed || {},
            d.checked || {}
        );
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
        if (d.step === "active") {
            var slots = Array.isArray(d.slots) ? d.slots : [];
            var items = slots.filter(function (item) {
                return item && typeof item === "object";
            });
            var now = Date.now();
            var nextStart = new Map();
            for (var i = 0; i < items.length; i++) {
                var item = items[i];
                var key = String(item.id);
                nextStart.set(
                    key,
                    activeStarted.has(key) ? activeStarted.get(key) : now
                );
            }
            activeStarted = nextStart;
            lastActive = items;
            pendingActive = slots;
            if (!activeRaf) activeRaf = requestAnimationFrame(flushActive);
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
function cleanSyncError(msg) {
    msg = String(msg || "");
    var m = msg.match(/^Get "[^"]+": ([\s\S]*)$/);
    return m ? m[1] : msg;
}

function startSyncProgress(taskId) {
    var sourcesSkipped = 0,
        sourcesUpdated = 0,
        filesTotal = 0,
        fileErrors = 0;
    var pm = showProgressModal(
        t("progress.syncTitle"),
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
            t("progress.errorTitle"),
            t("progress.syncLostBody"),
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
            if (d.cancelled) {
                _makeToast(
                    t("progress.cancelled"),
                    t("progress.syncCancelledBody"),
                    "bg-warn",
                    "bg-warn/80",
                    5
                );
                if (typeof loadSources === "function") loadSources();
                return;
            }
            var failures = d.failures || [];
            var failedSources = d.sources_failed || 0;
            var fileErrors = d.file_errors || 0;
            var updated = d.sources_updated || 0;
            var skipped = d.sources_skipped || 0;
            var files = d.files || 0;
            var hasError =
                fileErrors > 0 || failedSources > 0 || failures.length > 0;
            if (!hasError) {
                var lines = [];
                if (updated > 0) {
                    lines.push(
                        t("progress.syncUpdated", {
                            updated: updated,
                            files: files
                        })
                    );
                }
                if (skipped > 0) {
                    lines.push(
                        updated > 0
                            ? t("progress.syncSkippedOthers", {
                                  skipped: skipped
                              })
                            : t("progress.syncAllLatest")
                    );
                }
                if (!lines.length) lines.push(t("progress.syncDone"));
                _makeToast(
                    t("progress.syncTitle"),
                    lines.map(escapeHtml).join("<br>"),
                    "bg-ok",
                    "bg-ok/80",
                    5
                );
            } else {
                var heading = function (title, count) {
                    return (
                        '<div class="check-error-heading">' +
                        escapeHtml(title) +
                        (count
                            ? '<span class="check-error-count">' +
                              escapeHtml(count) +
                              "</span>"
                            : "") +
                        "</div>"
                    );
                };
                var line = function (text) {
                    return '<div class="check-error-line">' + text + "</div>";
                };
                var body = "";
                var resultLines = [];
                if (updated > 0) {
                    resultLines.push(
                        t("progress.syncUpdated", {
                            updated: updated,
                            files: files
                        })
                    );
                }
                if (skipped > 0) {
                    resultLines.push(
                        t("progress.syncSkipped", { skipped: skipped })
                    );
                }
                if (resultLines.length) {
                    body +=
                        '<div class="check-error-section">' +
                        heading(t("progress.resultHeading")) +
                        resultLines
                            .map(function (text) {
                                return line(escapeHtml(text));
                            })
                            .join("") +
                        "</div>";
                }
                if (failures.length) {
                    body +=
                        '<div class="check-error-section">' +
                        heading(
                            t("progress.failureHeading"),
                            t("progress.failureCount", {
                                count: failures.length
                            })
                        ) +
                        failures
                            .map(function (f) {
                                var where =
                                    escapeHtml(f.source || "") +
                                    (f.file ? "/" + escapeHtml(f.file) : "");
                                return line(
                                    escapeHtml(
                                        t("progress.whereError", {
                                            where: where,
                                            error: cleanSyncError(f.error)
                                        })
                                    )
                                );
                            })
                            .join("") +
                        "</div>";
                } else {
                    body +=
                        '<div class="check-error-section">' +
                        heading(t("progress.failureHeading")) +
                        line(
                            t("progress.fileErrors", {
                                count: fileErrors
                            })
                        ) +
                        "</div>";
                }
                var failCount = failures.length || fileErrors;
                _makeToast(
                    t("progress.syncDoneFailTitle", { count: failCount }),
                    body,
                    "bg-err",
                    "toast-error-body",
                    0
                );
            }
            if (typeof loadSources === "function") loadSources();
            return;
        }
        if (d.step === "error") {
            pm.setStatus(t("progress.sourceFetchFailed", { name: d.name }));
            return;
        }
        if (d.step === "list") {
            pm.setStatus(t("progress.sourceFetching", { name: d.name }));
            return;
        }
        if (d.step === "skip") {
            sourcesSkipped++;
            pm.setStatus(t("progress.sourceLatest", { name: d.name }));
            return;
        }
        if (d.step === "source") {
            sourcesUpdated++;
            pm.setStatus(t("progress.sourceStart", { name: d.name }));
            return;
        }
        if (d.step === "file") {
            if (d.done) pm.setProgress(d.done, d.total);
            if (
                d.name.indexOf("(失败)") >= 0 ||
                d.name.indexOf("(failed)") >= 0
            ) {
                fileErrors++;
            }
            pm.setStatus(d.name);
        }
        if (d.step === "write") {
            // 落盘阶段：进度条已满，只换状态文案
            pm.setStatus(d.name || t("progress.writingDisk"));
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
