<script>
    import { onMount, onDestroy } from "svelte";
    import TrackerSidebar from "./TrackerSidebar.svelte";
    import SoftwareRow from "./SoftwareRow.svelte";
    import { showCheckDone } from "./check-errors.js";
    import { isActionableUpdate } from "./version.js";

    let trackers = $state([]);
    let currentTracker = $state(null);
    let checkResults = $state({});
    let softwareList = $state([]);
    let detailLoaded = $state(false);
    let multiSelect = $state(false);
    let selectedTrackers = $state([]);
    let allChecked = $state(false);
    let checkMenuOpen = $state(false);
    let checkMenuClosing = $state(false);

    let prevMainView = "placeholder";
    let detailSeq = 0;
    let checkMenuTimer = 0;

    $effect(function () {
        window.checkResults = checkResults;
    });

    $effect(function () {
        renderCheckActions({
            trackers,
            currentTracker,
            multiSelect,
            selectedTrackers,
            allChecked,
            checkMenuOpen,
            checkMenuClosing
        });
    });

    async function loadTrackers() {
        try {
            trackers = (await window.api("/api/tracker/list/all")) || [];
        } catch (e) {
            window.showRequestError(e);
        }
    }

    async function loadCheckState() {
        try {
            var st = await window.api("/api/check/state");
            allChecked = !!(st && st.all_checked);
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

    function setCheckResults(next) {
        checkResults = next;
    }

    function mergeCheckResults(data) {
        if (!Array.isArray(data)) return;
        var next = { ...checkResults };
        for (const r of data) next[r.app_id] = r;
        setCheckResults(next);
    }

    async function reloadCheckResults() {
        if (!currentTracker) return;
        var id = currentTracker;
        var data;
        try {
            data = await window.api(
                "/api/check/result/" + encodeURIComponent(id)
            );
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        if (currentTracker !== id) return;
        mergeCheckResults((data && data.results) || []);
    }

    function hasAppUpdate(app) {
        return isActionableUpdate(app, checkResults[app.app_id]);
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
        var pageScroll = document.getElementById("page-scroll");
        if (pageScroll) pageScroll.scrollTop = 0;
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
        var first = (data || []).find((d) => hasAppUpdate(d));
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

    function countsForTracker(t) {
        return {
            missing: Number(t && t.missing) || 0,
            failed: t && Array.isArray(t.failed) ? t.failed.length : 0
        };
    }

    function sumCounts(ids) {
        var out = { missing: 0, failed: 0 };
        if (ids) {
            ids.forEach(function (id) {
                var t = trackers.find(function (x) {
                    return x.id === id;
                });
                if (!t) return;
                var c = countsForTracker(t);
                out.missing += c.missing;
                out.failed += c.failed;
            });
        } else {
            trackers.forEach(function (t) {
                var c = countsForTracker(t);
                out.missing += c.missing;
                out.failed += c.failed;
            });
        }
        return out;
    }

    function checkBtnHtml(action, label, disabled, title) {
        var cls = disabled
            ? "no-underline px-3 py-1.5 rounded-control text-sm text-sub opacity-50 cursor-not-allowed border-0 bg-transparent whitespace-nowrap"
            : "no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent whitespace-nowrap";
        return (
            '<button type="button" data-check-action="' +
            action +
            '"' +
            (disabled ? " disabled" : "") +
            (title ? ' title="' + window.escapeAttr(title) + '"' : "") +
            ' class="' +
            cls +
            '">' +
            label +
            "</button>"
        );
    }

    function checkMenuItem(action, label, disabled) {
        return { action: action, label: label, disabled: !!disabled };
    }

    function checkMenuItemHtml(item) {
        return (
            '<button type="button" data-check-action="' +
            item.action +
            '"' +
            (item.disabled ? " disabled" : "") +
            ' class="check-menu-item">' +
            item.label +
            "</button>"
        );
    }

    function moreMenuHtml(items, open, closing) {
        var hasUsable = items.some(function (item) {
            return !item.disabled;
        });
        var rendered = open || closing;
        return (
            '<div class="check-menu-wrap' +
            (open ? " is-open" : "") +
            '">' +
            '<button type="button" data-check-toggle-menu' +
            (hasUsable ? "" : ' data-check-menu-empty="1"') +
            ' class="no-underline px-3 py-1.5 rounded-control text-sm text-sub hover:bg-active hover:text-text cursor-pointer border-0 bg-transparent whitespace-nowrap"><span class="check-more-label">更多<img src="/assets/svg/chevron-down.svg" alt="" draggable="false" class="check-more-chevron"></span></button>' +
            (rendered && items.length
                ? '<div class="check-menu ' +
                  (closing ? "check-menu-closing" : "check-menu-open") +
                  '">' +
                  items.map(checkMenuItemHtml).join("") +
                  "</div>"
                : "") +
            "</div>"
        );
    }

    function openCheckMenu() {
        if (checkMenuTimer) {
            clearTimeout(checkMenuTimer);
            checkMenuTimer = 0;
        }
        checkMenuClosing = false;
        checkMenuOpen = true;
    }

    function closeCheckMenu() {
        if (!checkMenuOpen) return;
        checkMenuOpen = false;
        checkMenuClosing = true;
        if (checkMenuTimer) clearTimeout(checkMenuTimer);
        checkMenuTimer = setTimeout(function () {
            checkMenuTimer = 0;
            checkMenuClosing = false;
        }, 120);
    }

    function renderCheckActions(st) {
        var slot = document.getElementById("index-check-actions");
        if (!slot) return;
        var parts = [];
        var cur = st.currentTracker
            ? st.trackers.find(function (t) {
                  return t.id === st.currentTracker;
              })
            : null;
        if (st.multiSelect) {
            var n = st.selectedTrackers.length;
            var sc = sumCounts(st.selectedTrackers);
            var hasAnyChecked =
                st.allChecked ||
                st.trackers.some(function (t) {
                    return !!t.checked;
                });
            parts.push(
                checkBtnHtml(
                    "selected-all",
                    "检查已选 Tracker（" + n + "）",
                    n === 0,
                    "检查已选定 Tracker 中所有软件的更新"
                )
            );
            if (hasAnyChecked && sc.missing > 0) {
                parts.push(
                    checkBtnHtml(
                        "selected-missing",
                        "检查无结果的项目（" + sc.missing + "）",
                        false,
                        "检查已选定 Tracker 中 " + sc.missing + " 个无结果项目"
                    )
                );
            }
            if (hasAnyChecked && sc.failed > 0) {
                parts.push(
                    checkBtnHtml(
                        "selected-failed",
                        "检查失败的项目（" + sc.failed + "）",
                        false,
                        "重新检查已选定 Tracker 中 " + sc.failed + " 个失败应用"
                    )
                );
            }
        } else if (st.allChecked) {
            var total = sumCounts(null);
            if (total.missing > 0) {
                parts.push(
                    checkBtnHtml(
                        "all-missing",
                        "检查全部无结果项 (" + total.missing + ")",
                        false,
                        "检查所有 Tracker 中 " + total.missing + " 个无结果项目"
                    )
                );
            }
            if (total.failed > 0) {
                parts.push(
                    checkBtnHtml(
                        "all-failed",
                        "检查全部失败项 (" + total.failed + ")",
                        false,
                        "重新检查所有 Tracker 中 " +
                            total.failed +
                            " 个失败应用"
                    )
                );
            }
            var items = [checkMenuItem("all", "检查全部")];
            if (cur) {
                var cc = countsForTracker(cur);
                items.push(checkMenuItem("tracker", "检查当前 Tracker"));
                items.push(
                    checkMenuItem(
                        "tracker-missing",
                        "检查当前 Tracker 无结果项 (" + cc.missing + ")",
                        cc.missing === 0
                    )
                );
                items.push(
                    checkMenuItem(
                        "tracker-failed",
                        "检查当前 Tracker 失败项 (" + cc.failed + ")",
                        cc.failed === 0
                    )
                );
            }
            parts.push(
                moreMenuHtml(items, st.checkMenuOpen, st.checkMenuClosing)
            );
        } else if (cur && cur.checked) {
            var cc2 = countsForTracker(cur);
            if (cc2.missing > 0) {
                parts.push(
                    checkBtnHtml(
                        "tracker-missing",
                        "检查当前 Tracker 无结果项 (" + cc2.missing + ")",
                        false,
                        "检查当前 Tracker 中 " + cc2.missing + " 个无结果项目"
                    )
                );
            }
            if (cc2.failed > 0) {
                parts.push(
                    checkBtnHtml(
                        "tracker-failed",
                        "检查当前 Tracker 失败项 (" + cc2.failed + ")",
                        false,
                        "重新检查当前 Tracker 中 " + cc2.failed + " 个失败应用"
                    )
                );
            }
            parts.push(
                checkBtnHtml(
                    "all",
                    "检查全部",
                    false,
                    "检查所有 Tracker 中所有软件的更新"
                )
            );
            parts.push(
                moreMenuHtml(
                    [checkMenuItem("tracker", "检查当前 Tracker")],
                    st.checkMenuOpen,
                    st.checkMenuClosing
                )
            );
        } else if (cur) {
            parts.push(
                checkBtnHtml(
                    "all",
                    "检查全部",
                    false,
                    "检查所有 Tracker 中所有软件的更新"
                )
            );
            parts.push(
                checkBtnHtml(
                    "tracker",
                    "检查当前 Tracker",
                    false,
                    "检查当前 Tracker 中所有软件的更新"
                )
            );
        } else {
            parts.push(
                checkBtnHtml(
                    "all",
                    "检查全部",
                    false,
                    "检查所有 Tracker 中所有软件的更新"
                )
            );
        }
        slot.innerHTML = parts.join("");
    }

    function executeCheckAction(action) {
        if (action === "all") checkAll();
        else if (action === "all-missing") checkMissing();
        else if (action === "all-failed") checkFailedAll();
        else if (action === "tracker") checkTrackerScope("trackers");
        else if (action === "tracker-missing") checkTrackerScope("missing");
        else if (action === "tracker-failed") checkTrackerScope("failed");
        else if (action === "selected-all") checkSelected("trackers");
        else if (action === "selected-missing") checkSelected("missing");
        else if (action === "selected-failed") checkSelected("failed");
    }

    function onTopbarActionsClick(e) {
        var slot = document.getElementById("index-check-actions");
        if (!slot || !slot.contains(e.target)) return;
        // 阻止冒泡到 document，避免重绘替换按钮后全局点击监听误判为“点了外部”而立即关闭菜单
        e.stopPropagation();
        var toggle = e.target.closest("[data-check-toggle-menu]");
        if (toggle) {
            if (checkMenuOpen) {
                closeCheckMenu();
                return;
            }
            if (toggle.hasAttribute("data-check-menu-empty")) {
                window._makeToast(
                    "更多检查",
                    "当前没有可检查的项目",
                    "bg-warn",
                    "bg-warn/80",
                    3
                );
                return;
            }
            openCheckMenu();
            return;
        }
        var btn = e.target.closest("[data-check-action]");
        if (!btn || btn.disabled) return;
        closeCheckMenu();
        executeCheckAction(btn.getAttribute("data-check-action"));
    }

    function onDocumentClick(e) {
        if (!checkMenuOpen) return;
        if (
            e.target &&
            e.target.closest &&
            e.target.closest("#index-check-actions")
        )
            return;
        closeCheckMenu();
    }

    function onDocumentKeydown(e) {
        if (e.key === "Escape" && checkMenuOpen) closeCheckMenu();
    }

    function runCheck(body, onDone, confirmMsg) {
        var done = async function (cancelled, errs, overflow, empty, lost) {
            await loadCheckState();
            if (onDone) onDone(cancelled, errs, overflow, empty, lost);
        };
        if (confirmMsg) {
            window.confirmDialog(
                confirmMsg,
                () => window.asyncCheck("/api/check", body, done),
                { title: "检查更新", okText: "开始检查" }
            );
        } else {
            window.asyncCheck("/api/check", body, done);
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

    function checkSelected(scope) {
        if (!selectedTrackers.length) return;
        var ids = selectedTrackers.slice();
        var counts = sumCounts(ids);
        var msg;
        if (scope === "missing") {
            msg =
                "将检查已选定的 " +
                ids.length +
                " 个 Tracker 中 " +
                counts.missing +
                " 个无结果项目";
        } else if (scope === "failed") {
            msg =
                "将重新检查已选定的 " +
                ids.length +
                " 个 Tracker 中 " +
                counts.failed +
                " 个失败应用";
        } else {
            msg =
                "将检查已选定的 " + ids.length + " 个 Tracker 中所有软件的更新";
        }
        runCheck(
            { scope: scope || "trackers", tracker_ids: ids },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (lost) {
                    loadTrackers();
                    return;
                }
                afterCheckJump(ids);
            },
            msg
        );
    }

    function checkTrackerScope(scope) {
        if (!currentTracker) return;
        var t = trackers.find(function (x) {
            return x.id === currentTracker;
        });
        var counts = countsForTracker(t);
        var msg;
        if (scope === "missing") {
            msg = "将检查当前 Tracker 中 " + counts.missing + " 个无结果项目";
        } else if (scope === "failed") {
            msg = "将重新检查当前 Tracker 中 " + counts.failed + " 个失败应用";
        } else {
            msg = "将检查当前 Tracker 中所有软件的更新";
        }
        runCheck(
            { scope: scope || "trackers", tracker_ids: [currentTracker] },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (lost) {
                    loadTrackers();
                    return;
                }
                finishCheckTracker(cancelled);
            },
            msg
        );
    }

    function checkAll() {
        runCheck(
            { scope: "all" },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (cancelled) {
                    if (currentTracker) finishCheckTracker(true);
                    else loadTrackers();
                    return;
                }
                if (empty) {
                    loadTrackers();
                    return;
                }
                afterCheckJump(null);
            },
            "将检查所有 Tracker 中所有软件的更新"
        );
    }

    function checkMissing() {
        var total = sumCounts(null);
        runCheck(
            { scope: "missing" },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (lost) {
                    loadTrackers();
                    return;
                }
                if (cancelled) {
                    if (currentTracker) finishCheckTracker(true);
                    else loadTrackers();
                    return;
                }
                if (empty) {
                    loadTrackers();
                    return;
                }
                afterCheckJump(null);
            },
            "将检查所有 Tracker 中 " + total.missing + " 个无结果项目"
        );
    }

    function checkFailedAll() {
        var total = sumCounts(null);
        runCheck(
            { scope: "failed" },
            function (cancelled, errs, overflow, empty, lost) {
                showCheckDone(cancelled, errs, overflow, empty, lost);
                if (lost) {
                    loadTrackers();
                    return;
                }
                if (currentTracker) {
                    reloadCheckResults();
                    loadTrackerDetail(currentTracker);
                }
                loadTrackers();
            },
            "将重新检查所有 Tracker 中 " + total.failed + " 个失败应用"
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
            if (
                (p.version_status === "update" ||
                    p.version_status === "older") &&
                p.latest_version
            ) {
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
        await reloadCheckResults();
        await loadTrackerDetail(currentTracker);
        loadTrackers();
    }

    function showNewTrackerModal() {
        var modal = window.showModal(`
      <div>
        <div class="text-base font-bold mb-4">新建 Tracker</div>
        <input id="new-tracker-name" class="input w-full mb-3" placeholder="Tracker 名称">
        <div class="flex gap-2">
          <button onclick="closeModal(this.closest('.fixed'))" class="flex-1 px-4 py-1.5 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">取消</button>
          <button id="btn-create-tracker" class="flex-1 px-4 py-1.5 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer hover:opacity-90 disabled:opacity-50 disabled:cursor-default">创建</button>
        </div>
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
        var detail;
        try {
            detail = await window.api(
                "/api/tracker/list/" + encodeURIComponent(currentTracker)
            );
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        var entry = (detail || []).find(function (e) {
            return e.app_id === appId;
        });
        var platforms =
            entry && entry.current_version
                ? Object.keys(entry.current_version).sort(window.cmpPlatform)
                : [];
        var originalVersions = {};
        platforms.forEach(function (os) {
            originalVersions[os] =
                (entry && entry.current_version && entry.current_version[os]) ||
                "";
        });
        var originalLocked = !!(entry && entry.locked);
        var appName = (entry && entry.name) || appId;
        var subtitle =
            appName === appId ? appName : appName + "（" + appId + "）";
        var rows = platforms
            .map(function (os) {
                var cur = originalVersions[os] || "";
                return (
                    '<div class="flex items-center gap-2 rounded-control px-2 py-1.5 hover:bg-active transition-colors">' +
                    '<span class="shrink-0 w-[96px] flex items-center gap-2 min-w-0">' +
                    window.platformIcon(os, "w-4 h-4") +
                    '<span class="text-sm text-text truncate">' +
                    window.escapeHtml(window.platformLabel(os)) +
                    "</span></span>" +
                    '<span class="flex flex-1 items-center gap-2 min-w-0">' +
                    '<span class="shrink-0 w-28 truncate text-right text-[13px] ' +
                    (cur ? "text-sub" : "italic text-sub") +
                    '" title="' +
                    window.escapeAttr(cur) +
                    '">' +
                    window.escapeHtml(cur || "未记录") +
                    "</span>" +
                    '<span class="shrink-0 text-sub text-sm font-ui">→</span>' +
                    '<input class="input input-compact flex-1 min-w-0" value="' +
                    window.escapeAttr(cur) +
                    '" placeholder="输入版本" data-os="' +
                    window.escapeAttr(os) +
                    '">' +
                    "</span>" +
                    "</div>"
                );
            })
            .join("");
        if (!rows) {
            rows =
                '<div class="text-xs text-sub px-2 py-1.5">没有可编辑的平台版本</div>';
        }
        var modal = window.showModal(
            '<div class="flex flex-col max-h-[72vh]">' +
                '<div class="flex items-center justify-between gap-4 pl-2 pb-2 mb-2 border-b border-bord-light shrink-0">' +
                '<div class="min-w-0">' +
                '<div class="text-base font-bold">编辑</div>' +
                '<div class="text-xs text-sub truncate mt-0.5">' +
                window.escapeHtml(subtitle) +
                "</div>" +
                "</div>" +
                '<button type="button" onclick="closeModal(this.closest(\'.fixed\'))" aria-label="关闭" class="modal-close"><img src="/assets/svg/close.svg" alt="" draggable="false"></button>' +
                "</div>" +
                '<div id="edit-platforms" class="flex flex-col gap-1 overflow-y-auto min-h-0">' +
                rows +
                "</div>" +
                '<div class="mt-1 pt-3 border-t border-bord-light shrink-0 flex flex-col gap-3">' +
                '<label class="flex items-start gap-2 px-2 py-1.5 rounded-control cursor-pointer hover:bg-active transition-colors">' +
                '<span class="icon-bg inline-flex shrink-0">' +
                '<img src="/assets/svg/lock.svg" class="w-4 h-4 inline-block" alt="" draggable="false">' +
                "</span>" +
                '<span class="flex-1 min-w-0">' +
                '<span class="flex items-center gap-2">' +
                '<span class="text-sm text-text">锁定版本</span>' +
                '<span class="ml-auto flex items-center gap-2 shrink-0">' +
                '<span id="edit-lock-state" class="text-xs text-sub">' +
                (originalLocked ? "已锁定" : "") +
                "</span>" +
                window.switchHtml("edit-locked", originalLocked) +
                "</span>" +
                "</span>" +
                '<span class="block text-xs text-sub mt-0.5 leading-relaxed">锁定后将仅检查并展示版本变化，不再计入更新提示，也无法确认更新</span>' +
                "</span>" +
                "</label>" +
                '<button id="btn-save-version" class="w-full px-4 py-1.5 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer border-0 hover:opacity-90 disabled:opacity-50 disabled:cursor-default">保存</button>' +
                "</div>" +
                "</div>"
        );
        var lockedInput = modal.querySelector("#edit-locked");
        var lockedState = modal.querySelector("#edit-lock-state");
        if (lockedInput) {
            lockedInput.addEventListener("change", function () {
                if (lockedState) {
                    lockedState.textContent = lockedInput.checked
                        ? "已锁定"
                        : "";
                }
                var sw = modal.querySelector("#edit-locked + .switch");
                if (sw) sw.classList.toggle("is-on", lockedInput.checked);
            });
        }
        var saveBtn = modal.querySelector("#btn-save-version");
        saveBtn.onclick = async function () {
            if (saveBtn.disabled) return;
            var body = { app_id: appId };
            var changedVersions = {};
            modal
                .querySelectorAll("#edit-platforms input")
                .forEach(function (inp) {
                    var os = inp.dataset.os;
                    var val = inp.value.trim();
                    var orig = (originalVersions[os] || "").trim();
                    if (val !== orig) changedVersions[os] = val;
                });
            var lockedEl = modal.querySelector("#edit-locked");
            var locked = !!(lockedEl && lockedEl.checked);
            var versionsChanged = Object.keys(changedVersions).length > 0;
            var lockChanged = locked !== originalLocked;
            if (!versionsChanged && !lockChanged) {
                window.closeModal(modal);
                return;
            }
            if (versionsChanged) body.versions = changedVersions;
            if (lockChanged) body.locked = locked;
            var label = saveBtn.textContent;
            saveBtn.disabled = true;
            saveBtn.textContent = "保存中…";
            var res;
            try {
                res = await window.apiPost("/api/check/edit", body);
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
            if (versionsChanged) {
                await reloadCheckResults();
            }
            await loadTrackerDetail(currentTracker);
            loadTrackers();
        };
    }

    onMount(function () {
        window.renderTopbar("应用");
        window.loadTrackers = loadTrackers;
        var slot = document.getElementById("index-check-actions");
        if (slot) slot.addEventListener("click", onTopbarActionsClick);
        document.addEventListener("click", onDocumentClick);
        document.addEventListener("keydown", onDocumentKeydown);
        renderCheckActions({
            trackers,
            currentTracker,
            multiSelect,
            selectedTrackers,
            allChecked,
            checkMenuOpen,
            checkMenuClosing
        });
        loadCheckState();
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
        if (checkMenuTimer) {
            clearTimeout(checkMenuTimer);
            checkMenuTimer = 0;
        }
        document.removeEventListener("click", onDocumentClick);
        document.removeEventListener("keydown", onDocumentKeydown);
        var slot = document.getElementById("index-check-actions");
        if (slot) {
            slot.removeEventListener("click", onTopbarActionsClick);
            slot.innerHTML = "";
        }
        if (window.loadTrackers === loadTrackers) delete window.loadTrackers;
    });
</script>

<div
    class="max-w-[1200px] mx-auto px-6 pt-6 flex gap-6 min-h-[calc(100vh-49px)]"
>
    <TrackerSidebar
        {trackers}
        {currentTracker}
        {multiSelect}
        {selectedTrackers}
        onSelect={selectTracker}
        onJumpUpdate={jumpToTrackerUpdate}
        onToggleMulti={toggleMultiSelect}
        onNewTracker={showNewTrackerModal}
    />

    <main class="flex-1 min-w-0 pb-6">
        {#if multiSelect}
            <div class="flex min-h-[calc(100vh-97px)] items-center">
                <div
                    id="multi-view"
                    class="text-sub text-sm max-w-[600px] w-full pl-2"
                >
                    <h2 class="text-lg font-semibold text-text mb-3">
                        多选模式
                    </h2>
                    {#if selectedTrackers.length === 0}
                        <p class="mb-4">
                            点击左侧 Tracker 来选中，再次点击它可取消选中。
                        </p>
                    {/if}
                    <div
                        id="multi-list"
                        class="flex flex-col gap-1 max-w-[320px]"
                    >
                        {#if selectedTrackers.length === 0}
                            <div class="text-sub">尚未选择任何 Tracker。</div>
                        {:else}
                            <ul class="list-disc pl-5 space-y-0.5">
                                {#each selectedTrackers as id (id)}
                                    <li>{trackerName(id)}</li>
                                {/each}
                            </ul>
                        {/if}
                    </div>
                </div>
            </div>
        {:else if currentTracker && detailLoaded && softwareList.length > 0}
            {#key currentTracker}
                <div id="software-list" class="flex flex-col gap-0">
                    {#each softwareList as d (d.app_id)}
                        <SoftwareRow
                            app={d}
                            checked={checkResults[d.app_id]}
                            onConfirm={confirmUpdate}
                            onEdit={editVersion}
                            onOpenLinks={(id, site, name) =>
                                window.openLinksModal(id, site, name)}
                            onRefresh={refreshApp}
                        />
                    {/each}
                </div>
            {/key}
        {:else if currentTracker && detailLoaded && softwareList.length === 0}
            <div class="flex min-h-[calc(100vh-97px)] items-center">
                <div
                    id="placeholder"
                    class="text-sub text-sm max-w-[600px] w-full pl-2"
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
            </div>
        {:else}
            <div class="flex min-h-[calc(100vh-97px)] items-center">
                <div
                    id="placeholder"
                    class="text-sub text-sm max-w-[600px] w-full pl-2"
                >
                    <h2 class="text-lg font-semibold text-text mb-3">
                        欢迎使用 Serein
                    </h2>
                    <p class="mb-2">
                        在左侧栏选择一个 Tracker 来查看对应列表中追踪的软件。
                    </p>
                    <p class="mb-2">
                        按 / 或顶栏“搜索”，可全局搜索应用与规则。
                    </p>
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
                        当前使用：{#if typeof window.SEREIN_DOWNLOADER !== "undefined"}{@html window.formatArrowHtml(
                                window.SEREIN_DOWNLOADER
                            )}{:else}无{/if}
                    </p>
                    <h2 class="text-lg font-semibold text-text mb-3">关于</h2>
                    <p class="mb-2">
                        Serein 在{" "}
                        <a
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
                        </a>{" "}
                        开源。前后端分离，你可以在 GitHub 项目中查看 API 文档。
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
            </div>
        {/if}
    </main>
</div>
