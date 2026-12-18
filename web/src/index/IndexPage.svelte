<script>
    import { onMount, onDestroy } from "svelte";

    let trackers = $state([]);
    let currentTracker = $state(null);
    let checkResults = $state({});
    let softwareList = $state([]);
    let detailLoaded = $state(false);
    let multiSelect = $state(false);
    let selectedTrackers = $state([]);

    let prevMainView = "placeholder";
    let detailSeq = 0;

    $effect(function () {
        window.checkResults = checkResults;
    });

    $effect(function () {
        var btn = document.getElementById("btn-tracker-check");
        if (!btn) return;
        if (multiSelect) {
            var n = selectedTrackers.length;
            btn.style.display = "";
            btn.textContent = "检查已选定 (" + n + ")";
            btn.disabled = n === 0;
            btn.classList.toggle("opacity-50", n === 0);
        } else {
            btn.textContent = "检查当前 Tracker";
            btn.disabled = false;
            btn.classList.remove("opacity-50");
            btn.style.display = currentTracker ? "" : "none";
        }
    });

    function formatRelativeTime(ts) {
        if (!ts) return "";
        var diff = Math.floor(Date.now() / 1000) - parseInt(ts);
        if (diff < 0) return "";
        if (diff < 180) return "刚刚";
        if (diff > 172800) return Math.floor(diff / 86400) + "天前";
        if (diff > 28800) return Math.floor(diff / 3600) + "小时前";
        return Math.max(1, Math.floor(diff / 60)) + "分钟前";
    }

    function formatUTCTime(ts) {
        if (!ts) return "";
        var d = new Date(parseInt(ts) * 1000);
        return (
            d
                .toISOString()
                .replace("T", " ")
                .replace(/\.\d+Z/, "") + " UTC"
        );
    }

    async function loadTrackers() {
        try {
            trackers = (await window.api("/api/tracker/list/all")) || [];
        } catch (e) {
            window.showRequestError(e);
        }
    }

    function trackerName(id) {
        var t = trackers.find(function (x) {
            return x.id === id;
        });
        return t ? t.display_name || t.id : id;
    }

    function trackerCls(t) {
        var on = multiSelect
            ? selectedTrackers.indexOf(t.id) >= 0
            : currentTracker === t.id;
        return on
            ? "text-text bg-surface border-l-[2px] border-l-accent"
            : "text-sub hover:text-text border-l-[2px] border-l-transparent hover:bg-surface hover:border-l-bord";
    }

    function badgeCls() {
        return window.highlightUpdatesEnabled() ? "text-warn" : "text-sub";
    }

    function setCheckResults(next) {
        checkResults = next;
    }

    function mergeCheckResults(data) {
        if (!Array.isArray(data)) return;
        var next = { ...checkResults };
        for (const r of data) next[r.app_id] = r;
        setCheckResults(next);
    }

    function appVersionStatus(appId) {
        var checked = checkResults[appId];
        if (!checked) return "";
        var platforms = Object.values(checked.platforms || {});
        if (platforms.some((p) => p.version_status === "update"))
            return "update";
        if (platforms.some((p) => p.version_status === "older")) return "older";
        return "";
    }

    function hasAppUpdate(appId) {
        return appVersionStatus(appId) === "update";
    }

    function highlightRow(el) {
        if (!el) return;
        el.scrollIntoView({ block: "center" });
        el.classList.add("ring-2", "ring-accent");
        setTimeout(function () {
            el.classList.remove("ring-2", "ring-accent");
        }, 2500);
    }

    async function jumpToTrackerUpdate(id) {
        await selectTracker(id, true);
    }

    async function selectTracker(id, jumpToUpdate) {
        if (multiSelect) {
            toggleTrackerSel(id);
            return;
        }
        window.scrollTo(0, 0);
        currentTracker = id;
        checkResults = {};
        var cache;
        try {
            cache = await window.api(
                "/api/check/result/" + encodeURIComponent(id)
            );
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        if (currentTracker !== id) return;
        mergeCheckResults((cache && cache.results) || []);
        loadTrackers();
        var data = await loadTrackerDetail(id);
        if (currentTracker !== id || !jumpToUpdate) return;
        var first = (data || []).find((d) => hasAppUpdate(d.app_id));
        if (!first) return;
        setTimeout(function () {
            var el = document.querySelector(
                '#software-list [data-appid="' + CSS.escape(first.app_id) + '"]'
            );
            highlightRow(el);
        }, 150);
    }

    async function loadTrackerDetail(id) {
        var mySeq = ++detailSeq;
        var data;
        try {
            data =
                (await window.api(
                    "/api/tracker/list/" + encodeURIComponent(id)
                )) || [];
        } catch (e) {
            window.showRequestError(e);
            return [];
        }
        if (mySeq !== detailSeq) return data;
        softwareList = data;
        detailLoaded = true;
        return data;
    }

    function toggleTrackerSel(id) {
        if (selectedTrackers.indexOf(id) >= 0) {
            selectedTrackers = selectedTrackers.filter(function (x) {
                return x !== id;
            });
        } else {
            selectedTrackers = [...selectedTrackers, id];
        }
    }

    function toggleMultiSelect(skipRestore) {
        multiSelect = !multiSelect;
        selectedTrackers = [];
        if (multiSelect) {
            prevMainView =
                currentTracker && detailLoaded && softwareList.length > 0
                    ? "software-list"
                    : "placeholder";
        } else if (skipRestore) {
            // 保持当前视图，由后续 selectTracker 接管
        } else if (currentTracker && prevMainView === "software-list") {
            loadTrackerDetail(currentTracker);
        }
        loadTrackers();
    }

    function cleanGitHubError(msg) {
        var m = msg.match(/"message"\s*:\s*"([^"]+)"/);
        if (m) msg = m[1];
        var idx = msg.indexOf("(But here's the good news");
        if (idx >= 0) msg = msg.substring(0, idx).trim();
        return msg;
    }

    function formatCheckErrors(errs) {
        if (!Array.isArray(errs)) return [];
        var out = [];
        errs.forEach(function (e) {
            var msg = cleanGitHubError(String(e.message || ""));
            msg = window.escapeHtml(msg);
            if (/^HTTP 403/.test(msg)) {
                var challengePatterns = [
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
                var isChallenge = false;
                for (var ci = 0; ci < challengePatterns.length; ci++) {
                    if (msg.indexOf(challengePatterns[ci]) !== -1) {
                        isChallenge = true;
                        break;
                    }
                }
                if (isChallenge) {
                    window._hasChallenge = true;
                    msg = "HTTP 403 (Challenge)";
                } else {
                    msg = "HTTP 403";
                }
            }
            var label = window.escapeHtml(e.name || e.app_id || "");
            if (e.os) label += " " + window.escapeHtml(e.os);
            out.push({
                tracker: e.tracker || "",
                text: '<span class="text-warn">' + label + "</span>: " + msg,
                raw: String(e.message || "")
            });
        });
        return out;
    }

    function showCheckDone(cancelled, errs, overflow, empty, lost) {
        if (lost) {
            window._makeToast(
                "错误",
                "进度连接中断，检查可能仍在后台继续",
                "bg-err",
                "bg-err/80",
                0
            );
            return;
        }
        if (empty) {
            window.showLoading("检查更新", "").done("没有可检查的内容");
            return;
        }
        var items = formatCheckErrors(errs);
        var title = cancelled ? "检查已终止" : "检查完成";
        var ld = window.showLoading(title, "");
        if (!items.length) {
            ld.done(
                cancelled ? "已终止，未发现问题" : "检查完成",
                cancelled ? "warn" : "ok"
            );
            return;
        }
        var hasRateLimit = items.some(function (e) {
            return e.raw.indexOf("API rate limit exceeded") >= 0;
        });
        var hasAbuse = items.some(function (e) {
            return e.raw.indexOf("abuse detection") >= 0;
        });
        var body = "";
        if (cancelled) body += "以下是已检查完的部分发现的问题：<br><br>";
        if (hasRateLimit)
            body +=
                "提示：你似乎达到了 GitHub 请求速率限制，查看 Serein 文档获取更多信息。<br><br>";
        if (hasAbuse)
            body +=
                "提示：你似乎在短时间大量请求 GitHub API 导致被暂时封禁。请降低并发，不要频繁操作，稍等片刻再继续尝试。<br><br>";
        if (window._hasChallenge)
            body += "提示：似乎触发了人机验证，请尝试手动更新。<br><br>";
        window._hasChallenge = false;

        var groups = [];
        var byName = {};
        items.forEach(function (it) {
            var key = it.tracker || "";
            if (!byName[key]) {
                byName[key] = { name: key, lines: [] };
                groups.push(byName[key]);
            }
            byName[key].lines.push(it.text);
        });
        groups.forEach(function (g) {
            if (g.name) {
                body +=
                    '<span class="font-semibold">' +
                    window.escapeHtml(g.name) +
                    "</span><br>";
            }
            body += g.lines.join("<br>");
            body += "<br>";
        });
        if (overflow > 0) body += "…还有 " + overflow + " 条未显示<br>";
        ld.done(body, "err", 0, items.length + " 个错误");
    }

    async function finishCheckTracker(cancelled) {
        if (!currentTracker) return;
        var data;
        try {
            data = await window.api(
                "/api/check/result/" + encodeURIComponent(currentTracker)
            );
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        mergeCheckResults((data && data.results) || []);
        var detail = await loadTrackerDetail(currentTracker);
        loadTrackers();
        if (cancelled) return;
        window.showStatusToasts(detail);
    }

    function runCheck(body, onDone, confirmMsg) {
        if (confirmMsg) {
            window.confirmDialog(
                confirmMsg,
                () => window.asyncCheck("/api/check", body, onDone),
                { title: "检查更新", okText: "开始检查" }
            );
        } else {
            window.asyncCheck("/api/check", body, onDone);
        }
    }

    async function afterCheckJump(orderIds) {
        await loadTrackers();
        var order =
            orderIds && orderIds.length
                ? orderIds
                : trackers.map(function (t) {
                      return t.id;
                  });
        var target = null;
        for (var i = 0; i < order.length; i++) {
            var t = trackers.find(function (x) {
                return x.id === order[i];
            });
            if (t && t.updated > 0) {
                target = order[i];
                break;
            }
        }
        if (target) {
            if (multiSelect) toggleMultiSelect(true);
            await selectTracker(target);
        } else if (multiSelect) {
            toggleMultiSelect();
        } else if (currentTracker) {
            await selectTracker(currentTracker);
        }
    }

    function checkSelected() {
        if (!selectedTrackers.length) return;
        var ids = selectedTrackers.slice();
        runCheck(
            { scope: "trackers", tracker_ids: ids },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (cancelled || empty) {
                    loadTrackers();
                    return;
                }
                afterCheckJump(ids);
            },
            "将检查选定的 " + ids.length + " 个 Tracker"
        );
    }

    function checkTracker() {
        runCheck(
            { scope: "trackers", tracker_ids: [currentTracker] },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                return finishCheckTracker(cancelled);
            },
            "将检查当前 Tracker 中所有软件的更新"
        );
    }

    function checkAll() {
        runCheck(
            { scope: "all" },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (cancelled || empty) {
                    loadTrackers();
                    return;
                }
                afterCheckJump(null);
            },
            "将检查所有 Tracker 中所有软件的更新"
        );
    }

    function refreshApp(appId) {
        runCheck(
            { scope: "ids", ids: { [currentTracker]: [appId] } },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                return finishCheckTracker(cancelled);
            },
            null
        );
    }

    async function confirmUpdate(appId) {
        var cr = checkResults[appId];
        if (!cr) return;
        var body = { app_id: appId };
        for (const [os, p] of Object.entries(cr.platforms || {})) {
            if (p.version_status === "update" && p.latest_version) {
                body[os] = p.latest_version;
            }
        }
        var res;
        try {
            res = await window.apiPost("/api/check/confirm", body);
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        if (res && res.error) return;
        var next = { ...checkResults };
        delete next[appId];
        setCheckResults(next);
        await loadTrackerDetail(currentTracker);
        loadTrackers();
    }

    function showNewTrackerModal() {
        var modal = window.showModal(`
      <div class="text-base font-bold mb-4">新建 Tracker</div>
      <input id="new-tracker-name" class="input w-full mb-3" placeholder="Tracker 名称">
      <div class="flex gap-2">
        <button onclick="closeModal(this.closest('.fixed'))" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">取消</button>
        <button id="btn-create-tracker" class="flex-1 px-4 py-2 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer hover:opacity-90 disabled:opacity-50 disabled:cursor-default">创建</button>
      </div>`);
        var createBtn = modal.querySelector("#btn-create-tracker");
        createBtn.onclick = async function () {
            if (createBtn.disabled) return;
            var name = modal.querySelector("#new-tracker-name").value.trim();
            if (!name) return;
            var label = createBtn.textContent;
            createBtn.disabled = true;
            createBtn.textContent = "创建中…";
            var res;
            try {
                res = await window.apiPost("/api/tracker/new", { id: name });
            } catch (e) {
                createBtn.disabled = false;
                createBtn.textContent = label;
                window.showRequestError(e);
                return;
            }
            if (res && res.error) {
                createBtn.disabled = false;
                createBtn.textContent = label;
                return;
            }
            window.closeModal(modal);
            loadTrackers();
        };
    }

    async function editVersion(appId) {
        var modal = window.showModal(`
      <div class="text-base font-bold mb-4">编辑版本 — ${window.escapeHtml(appId)}</div>
      <div id="edit-platforms" class="flex flex-col gap-2 mb-4"></div>
      <div class="flex gap-2">
        <button onclick="closeModal(this.closest('.fixed'))" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">取消</button>
        <button id="btn-save-version" class="flex-1 px-4 py-2 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer hover:opacity-90 disabled:opacity-50 disabled:cursor-default">保存</button>
      </div>`);
        var detail;
        try {
            detail = await window.api(
                "/api/tracker/list/" + encodeURIComponent(currentTracker)
            );
        } catch (e) {
            window.showRequestError(e);
            window.closeModal(modal);
            return;
        }
        var entry = (detail || []).find(function (e) {
            return e.app_id === appId;
        });
        var platforms =
            entry && entry.current_version
                ? Object.keys(entry.current_version)
                : [];
        modal.querySelector("#edit-platforms").innerHTML = platforms
            .map(function (os) {
                var cur =
                    (entry &&
                        entry.current_version &&
                        entry.current_version[os]) ||
                    "";
                return (
                    '<div class="flex items-center gap-2"><span class="text-sm text-sub w-16">' +
                    window.escapeHtml(os) +
                    '</span><input class="input flex-1" value="' +
                    window.escapeAttr(cur) +
                    '" data-os="' +
                    window.escapeAttr(os) +
                    '"></div>'
                );
            })
            .join("");
        var firstInput = modal.querySelector("#edit-platforms input");
        if (firstInput) {
            firstInput.focus();
            firstInput.select();
        }
        var saveBtn = modal.querySelector("#btn-save-version");
        saveBtn.onclick = async function () {
            if (saveBtn.disabled) return;
            var body = { app_id: appId };
            modal
                .querySelectorAll("#edit-platforms input")
                .forEach(function (inp) {
                    body[inp.dataset.os] = inp.value.trim();
                });
            var label = saveBtn.textContent;
            saveBtn.disabled = true;
            saveBtn.textContent = "保存中…";
            var res;
            try {
                res = await window.apiPost("/api/check/confirm", body);
            } catch (e) {
                saveBtn.disabled = false;
                saveBtn.textContent = label;
                window.showRequestError(e);
                return;
            }
            if (res && res.error) {
                saveBtn.disabled = false;
                saveBtn.textContent = label;
                return;
            }
            window.closeModal(modal);
            var next = { ...checkResults };
            delete next[appId];
            setCheckResults(next);
            await loadTrackerDetail(currentTracker);
            loadTrackers();
        };
    }

    function checkedAny(d) {
        var checked = checkResults[d.app_id];
        return !!(
            checked &&
            Object.values(checked.platforms || {}).some(
                (p) => !p.error && p.latest_version
            )
        );
    }

    function versionGroups(d) {
        var checked = checkResults[d.app_id];
        if (!checked || !checked.platforms) return [];
        var sortedOS = Object.keys(checked.platforms).sort(window.cmpPlatform);
        var groups = {};
        var order = [];
        sortedOS.forEach(function (os) {
            var p = checked.platforms[os];
            var ok = !p.error && !!p.latest_version;
            var cur = ok
                ? p.current_version || ""
                : p.current_version ||
                  (d.current_version && d.current_version[os]) ||
                  "";
            var lat = ok ? p.latest_version : "";
            var status = ok ? p.version_status || "unknown" : "";
            var key = (ok ? "ok|" : "raw|") + status + "|" + cur + "|" + lat;
            if (!groups[key]) {
                groups[key] = {
                    ok: ok,
                    status: status,
                    current: cur,
                    latest: lat,
                    oses: []
                };
                order.push(key);
            }
            groups[key].oses.push(os);
        });
        return order.map(function (k) {
            return groups[k];
        });
    }

    function currentVersionGroups(d) {
        var groups = {};
        var order = [];
        Object.keys(d.current_version || {})
            .sort(window.cmpPlatform)
            .forEach(function (os) {
                var v = (d.current_version || {})[os] || "-";
                if (!groups[v]) {
                    groups[v] = { value: v, oses: [] };
                    order.push(v);
                }
                groups[v].oses.push(os);
            });
        return order.map(function (v) {
            return groups[v];
        });
    }

    function downloadLinks(d) {
        var checked = checkResults[d.app_id];
        if (!checked || !checked.platforms) return [];
        var out = [];
        Object.keys(checked.platforms)
            .sort(window.cmpPlatform)
            .forEach(function (os) {
                var p = checked.platforms[os];
                if (!p.url) return;
                var urls = typeof p.url === "string" ? [p.url] : p.url || [];
                var proxies =
                    typeof p.proxy_url === "string"
                        ? [p.proxy_url]
                        : p.proxy_url || [];
                urls.forEach(function (url, i) {
                    out.push({
                        key: os + ":" + i,
                        html: window.linkWithTooltip(
                            url,
                            window.platformIcon(os, "w-5 h-5"),
                            os,
                            {
                                method: p.download_method,
                                proxy: proxies[i],
                                command: p.is_command
                            }
                        )
                    });
                });
            });
        return out;
    }

    function rowStyle(status) {
        if (!window.highlightUpdatesEnabled()) return undefined;
        if (status === "update") {
            return "border-color:var(--c-warn);background:color-mix(in srgb,var(--c-warn) 10%,var(--c-surface-alt))";
        }
        if (status === "older") {
            return "border-color:var(--c-err);background:color-mix(in srgb,var(--c-err) 10%,var(--c-surface-alt))";
        }
        return undefined;
    }

    function nameTooltip(d) {
        var st = window.statusInfo(d.status);
        return (
            window.escapeHtml(d.app_id || "") +
            (d.description ? "<br>" + window.escapeHtml(d.description) : "") +
            (st ? "<br>状态：" + window.escapeHtml(st.message) : "")
        );
    }

    function confirmedTooltip(ts) {
        return window.escapeHtml("确认于 " + formatUTCTime(ts));
    }

    onMount(function () {
        window.renderTopbar("应用");
        window.loadTrackers = loadTrackers;
        var btnCheckAll = document.getElementById("btn-check-all");
        if (btnCheckAll) btnCheckAll.onclick = checkAll;
        var btnTrackerCheck = document.getElementById("btn-tracker-check");
        if (btnTrackerCheck) {
            btnTrackerCheck.onclick = function () {
                if (multiSelect) checkSelected();
                else checkTracker();
            };
        }
        loadTrackers();
        (async function () {
            var qp = new URLSearchParams(location.search);
            var tid = qp.get("tracker");
            var aid = qp.get("app");
            if (!tid) return;
            await selectTracker(tid);
            if (!aid) return;
            setTimeout(function () {
                var el = document.querySelector(
                    '[data-appid="' + CSS.escape(aid) + '"]'
                );
                highlightRow(el);
            }, 150);
        })();
    });

    onDestroy(function () {
        detailSeq++;
        var btnCheckAll = document.getElementById("btn-check-all");
        if (btnCheckAll) btnCheckAll.onclick = null;
        var btnTrackerCheck = document.getElementById("btn-tracker-check");
        if (btnTrackerCheck) btnTrackerCheck.onclick = null;
        if (window.loadTrackers === loadTrackers) delete window.loadTrackers;
    });
</script>

<div class="max-w-[1200px] mx-auto p-6 flex gap-6 min-h-[calc(100vh-49px)]">
    <aside class="w-[200px] shrink-0 pr-4 border-r border-bord-mid">
        <div class="sticky top-[72px] flex flex-col max-h-[calc(100vh-96px)]">
            <div
                class="shrink-0 flex items-center justify-between gap-2 pb-2 mb-2 border-b border-bord-mid"
            >
                <div class="text-sm text-sub font-semibold">Tracker</div>
                <button
                    id="btn-multi"
                    onclick={() => toggleMultiSelect()}
                    class="text-xs cursor-pointer border rounded-chip bg-transparent px-2 py-0.5 transition-colors {multiSelect
                        ? 'text-accent font-semibold border-accent'
                        : 'text-sub hover:text-text border-bord'}"
                    title="多选 Tracker"
                >
                    多选
                </button>
            </div>
            <div class="flex-1 min-h-0 overflow-y-auto scrollbar-hidden">
                <nav id="tracker-nav" class="flex flex-col gap-0.5">
                    {#each trackers as t (t.id)}
                        <div
                            role="button"
                            tabindex="0"
                            onclick={() => selectTracker(t.id)}
                            onkeydown={(e) => {
                                if (e.key === "Enter" || e.key === " ") {
                                    e.preventDefault();
                                    selectTracker(t.id);
                                }
                            }}
                            class="cursor-pointer text-left flex items-center justify-between gap-2 px-3 py-2 text-sm rounded-r-chip transition-colors {trackerCls(
                                t
                            )}"
                        >
                            <span class="flex-1 min-w-0 truncate">
                                {t.display_name || t.id}
                            </span>
                            {#if t.count > 0}
                                {#if t.checked && t.updated > 0}
                                    <button
                                        onclick={(e) => {
                                            e.stopPropagation();
                                            jumpToTrackerUpdate(t.id);
                                        }}
                                        class="shrink-0 text-xs {badgeCls()} cursor-pointer hover:underline border-0 bg-transparent p-0"
                                    >
                                        ({t.updated}/{t.count})
                                    </button>
                                {:else}
                                    <span class="shrink-0 text-xs text-sub">
                                        ({t.count})
                                    </span>
                                {/if}
                            {/if}
                        </div>
                    {/each}
                </nav>
                <button
                    id="btn-new-tracker"
                    onclick={showNewTrackerModal}
                    class="mt-3 w-full text-center text-xs text-sub hover:text-text border border-dashed border-bord-strong rounded-control py-1.5 cursor-pointer hover:border-accent transition-colors"
                >
                    新建 Tracker
                </button>
            </div>
        </div>
    </aside>

    <main class="flex-1 min-w-0">
        {#if multiSelect}
            <div
                id="multi-view"
                class="text-sub text-sm max-w-[600px] pt-[25vh] pl-2"
            >
                <h2 class="text-lg font-semibold text-text mb-3">多选模式</h2>
                <p class="mb-4">
                    点击左侧 Tracker
                    进行选择，再点取消；顶栏“检查已选定”执行检查。
                </p>
                <div id="multi-list" class="flex flex-col gap-1 max-w-[320px]">
                    {#if selectedTrackers.length === 0}
                        <div class="text-sub">尚未选择任何 Tracker</div>
                    {:else}
                        <ul class="list-disc pl-5 space-y-0.5">
                            {#each selectedTrackers as id (id)}
                                <li>{trackerName(id)}</li>
                            {/each}
                        </ul>
                    {/if}
                </div>
            </div>
        {:else if currentTracker && detailLoaded && softwareList.length > 0}
            <div id="software-list" class="flex flex-col gap-0">
                {#each softwareList as d (d.app_id)}
                    {@const checked = checkResults[d.app_id]}
                    {@const st = window.statusInfo(d.status)}
                    {@const versionStatus = appVersionStatus(d.app_id)}
                    <div
                        data-appid={d.app_id}
                        class="flex items-center bg-surface-alt border border-bord-mid rounded-control pl-2 pr-4 h-16 hover:border-bord transition-colors mb-2 overflow-hidden"
                        style={rowStyle(versionStatus)}
                    >
                        <div
                            class="flex-1 min-w-0 pr-4 flex flex-col justify-center"
                        >
                            <div class="text-base font-semibold truncate pl-1">
                                <span
                                    role="note"
                                    class="select-text{st && st.nameClass
                                        ? ' ' + st.nameClass
                                        : ''}"
                                    data-tip={nameTooltip(d)}
                                    onmouseenter={(e) =>
                                        window.showTooltip(e, nameTooltip(d))}
                                    onmouseleave={() => window.hideTooltip()}
                                >
                                    {d.name || d.app_id}
                                </span>
                                {#if d.confirmed_at}
                                    <span
                                        role="note"
                                        class="text-sub text-xs ml-1"
                                        data-tip={confirmedTooltip(
                                            d.confirmed_at
                                        )}
                                        onmouseenter={(e) =>
                                            window.showTooltip(
                                                e,
                                                confirmedTooltip(d.confirmed_at)
                                            )}
                                        onmouseleave={() =>
                                            window.hideTooltip()}
                                    >
                                        ({formatRelativeTime(d.confirmed_at)})
                                    </span>
                                {/if}
                                {#if st}
                                    <span
                                        class="inline-block w-2 h-2 rounded-pill align-middle {st.level ===
                                            'error' || st.level === 'removed'
                                            ? 'bg-err'
                                            : 'bg-warn'}"
                                    ></span>
                                {/if}
                            </div>
                            <div class="mt-0.5">
                                {#if d.rule_missing}
                                    <span class="text-yellow-500 text-sm">
                                        ⚠ 规则缺失
                                    </span>
                                {:else if checkedAny(d)}
                                    <span
                                        class="select-text text-sm text-sub inline-flex items-center gap-1"
                                    >
                                        {#each versionGroups(d) as g, gi (gi)}
                                            {#if gi > 0}&nbsp;&nbsp;{/if}
                                            <span class="opacity-50">
                                                <span
                                                    class="inline-flex gap-px"
                                                >
                                                    {#each g.oses as os (os)}
                                                        {@html window.platformIcon(
                                                            os,
                                                            "w-4 h-4"
                                                        )}
                                                    {/each}
                                                </span>
                                            </span>
                                            {#if !g.ok}
                                                <span class="text-sub">
                                                    {g.current || "-"}
                                                </span>
                                            {:else if g.status === "update"}
                                                <span class="text-warn">
                                                    {g.current || "-"}
                                                </span>
                                                <span class="text-sub">→</span>
                                                <span class="text-ok">
                                                    {g.latest}
                                                </span>
                                            {:else if g.status === "older"}
                                                <span class="text-ok">
                                                    {g.current || "-"}
                                                </span>
                                                <span class="text-sub">→</span>
                                                <span class="text-err">
                                                    {g.latest}
                                                </span>
                                            {:else if g.status === "same"}
                                                <span class="text-ok">
                                                    {g.current || g.latest}
                                                </span>
                                                <span class="text-sub">
                                                    (无更新)
                                                </span>
                                            {:else}
                                                <span class="text-sub">
                                                    {g.current ||
                                                        g.latest ||
                                                        "-"}
                                                </span>
                                            {/if}
                                        {/each}
                                    </span>
                                {:else}
                                    {@const groups = currentVersionGroups(d)}
                                    <span
                                        class="select-text text-sm text-sub inline-flex items-center gap-1"
                                    >
                                        {#if groups.length === 0}
                                            未记录版本
                                        {:else}
                                            {#each groups as g, gi (gi)}
                                                {#if gi > 0}&nbsp;&nbsp;{/if}
                                                <span class="opacity-50">
                                                    <span
                                                        class="inline-flex gap-px"
                                                    >
                                                        {#each g.oses as os (os)}
                                                            {@html window.platformIcon(
                                                                os,
                                                                "w-4 h-4"
                                                            )}
                                                        {/each}
                                                    </span>
                                                </span>
                                                {g.value}
                                            {/each}
                                        {/if}
                                    </span>
                                {/if}
                            </div>
                        </div>
                        <span class="flex items-center gap-2 shrink-0">
                            {#each downloadLinks(d) as link (link.key)}
                                {@html link.html}
                            {/each}
                            {#if versionStatus === "update"}
                                <button
                                    type="button"
                                    onclick={() => confirmUpdate(d.app_id)}
                                    class="mx-3 border-0 bg-transparent p-0 cursor-pointer"
                                    data-tip="确认这个更新"
                                    onmouseenter={(e) =>
                                        window.showTooltip(e, "确认这个更新")}
                                    onmouseleave={() => window.hideTooltip()}
                                >
                                    {@html window.iconYes(
                                        "应用更新",
                                        "w-5 h-5"
                                    )}
                                </button>
                            {/if}
                            <button
                                type="button"
                                onclick={() => editVersion(d.app_id)}
                                class="border-0 bg-transparent p-0 cursor-pointer"
                                data-tip="修改已记录的版本号"
                                onmouseenter={(e) =>
                                    window.showTooltip(e, "修改已记录的版本号")}
                                onmouseleave={() => window.hideTooltip()}
                            >
                                {@html window.iconImg(
                                    "edit",
                                    "修改已记录的版本号",
                                    "w-5 h-5"
                                )}
                            </button>
                            <button
                                type="button"
                                onclick={() =>
                                    window.openLinksModal(
                                        d.app_id,
                                        d.official_website || ""
                                    )}
                                class="cursor-pointer hover:opacity-80 transition-opacity border-0 bg-transparent p-0"
                                data-tip="官网/下载地址"
                                onmouseenter={(e) =>
                                    window.showTooltip(e, "官网/下载地址")}
                                onmouseleave={() => window.hideTooltip()}
                            >
                                {@html window.iconImg(
                                    "earth",
                                    "官网/下载地址",
                                    "w-5 h-5"
                                )}
                            </button>
                            <button
                                type="button"
                                onclick={() => refreshApp(d.app_id)}
                                class="border-0 bg-transparent p-0 cursor-pointer"
                                data-tip="检查更新"
                                onmouseenter={(e) =>
                                    window.showTooltip(e, "检查更新")}
                                onmouseleave={() => window.hideTooltip()}
                            >
                                {@html window.iconImg(
                                    "refresh",
                                    "检查更新",
                                    "w-5 h-5"
                                )}
                            </button>
                        </span>
                    </div>
                {/each}
            </div>
        {:else if currentTracker && detailLoaded && softwareList.length === 0}
            <div
                id="placeholder"
                class="text-sub text-sm max-w-[600px] pt-[25vh] pl-2"
            >
                <h2 class="text-lg font-semibold text-text mb-3">
                    空的 Tracker
                </h2>
                <p class="mb-2">
                    这个 Tracker 尚未添加任何软件。前往<a
                        href="/rules"
                        class="text-accent hover:underline"
                    >
                        规则页
                    </a>搜索并添加软件。
                </p>
            </div>
        {:else}
            <div
                id="placeholder"
                class="text-sub text-sm max-w-[600px] pt-[25vh] pl-2"
            >
                <h2 class="text-lg font-semibold text-text mb-3">
                    欢迎使用 Serein
                </h2>
                <p class="mb-2">
                    在左侧栏选择一个 Tracker 来查看对应列表中追踪的软件。
                </p>
                <p class="mb-2">按 / 或顶栏“搜索”，可全局搜索应用与规则。</p>
                <p class="mb-8">
                    若是你第一次启动，请前往<a
                        href="/rules"
                        class="text-accent hover:underline"
                    >
                        规则页
                    </a>，点击右上角的“拉取规则”来拉取内置的规则表。
                </p>
                <h2 class="text-lg font-semibold text-text mb-3">下载器</h2>
                <p id="downloader-info" class="mb-8 text-sub text-sm">
                    当前使用：{typeof window.SEREIN_DOWNLOADER !== "undefined"
                        ? window.SEREIN_DOWNLOADER
                        : "无"}
                </p>
                <h2 class="text-lg font-semibold text-text mb-3">关于</h2>
                <p class="mb-2">
                    Serein 在<a
                        href="https://github.com/Vanadiry/Serein/"
                        onclick={(e) => {
                            e.preventDefault();
                            window.openExternalUrl(
                                "https://github.com/Vanadiry/Serein/"
                            );
                        }}
                        class="text-accent hover:underline"
                    >
                        GitHub
                    </a>开源。前后端分离，你可以在 GitHub 项目中查看 API 文档。
                </p>
                <p>
                    规则表也依赖社区贡献，内置的规则源项目：<a
                        href="https://github.com/Vanadiry/SereinRulesList/"
                        onclick={(e) => {
                            e.preventDefault();
                            window.openExternalUrl(
                                "https://github.com/Vanadiry/SereinRulesList/"
                            );
                        }}
                        class="text-accent hover:underline"
                    >
                        SereinRulesList
                    </a>。
                </p>
            </div>
        {/if}
    </main>
</div>
