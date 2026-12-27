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
    let allWorkspaceCounts = $state({ missing: 0, failed: 0 });
    let currentWorkspaceId = $state("");
    let workspaces = $state([]);

    let prevMainView = "placeholder";
    let detailSeq = 0;
    let checkMenuHandle = null;
    let checkMenuTrigger = null;
    let checkMenuItems = [];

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
            workspaces,
            allWorkspaceCounts
        });
    });

    async function loadTrackers() {
        try {
            trackers = (await window.api("/api/tracker/list/all")) || [];
            if (typeof window.refreshWorkspaceSwitcher === "function") {
                window.refreshWorkspaceSwitcher();
            }
        } catch (e) {
            window.showRequestError(e);
        }
    }

    async function loadCheckState() {
        try {
            var st = await window.api("/api/check/state");
            allChecked = !!(st && st.all_checked);
            allWorkspaceCounts = {
                missing: Number(st && st.all_workspaces_missing) || 0,
                failed: Number(st && st.all_workspaces_failed) || 0
            };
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
        el.classList.add("ring-2", "ring-primary");
        setTimeout(function () {
            el.classList.remove("ring-2", "ring-primary");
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
        var cls = "wb-btn wb-btn-ghost whitespace-nowrap";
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

    function moreMenuButtonHtml(items) {
        var hasUsable = items.some(function (item) {
            return !item.disabled;
        });
        return (
            '<button type="button" data-check-toggle-menu' +
            (hasUsable ? "" : ' data-check-menu-empty="1"') +
            ' class="wb-btn wb-btn-ghost whitespace-nowrap"><span class="check-more-label">' +
            window.t("index.more") +
            '<img src="' +
            window.wb.iconSrc("chevron-down", "svg/chevron-down.svg") +
            '" alt="" draggable="false" class="check-more-chevron"></span></button>'
        );
    }

    function menuContentHtml() {
        if (
            !checkMenuItems.some(function (item) {
                return !item.disabled;
            })
        ) {
            return "";
        }
        return (
            '<div class="check-menu-list">' +
            checkMenuItems.map(checkMenuItemHtml).join("") +
            "</div>"
        );
    }

    function destroyCheckMenu() {
        if (checkMenuHandle) {
            checkMenuHandle.destroy();
            checkMenuHandle = null;
        }
        checkMenuTrigger = null;
    }

    function checkableCount(t) {
        if (!t) return 0;
        var v = Number(t.checkable);
        if (!Number.isFinite(v)) v = Number(t.count) || 0;
        return v;
    }

    function buildCheckActionList(st) {
        var cur = st.currentTracker
            ? st.trackers.find(function (t) {
                  return t.id === st.currentTracker;
              })
            : null;
        var total = sumCounts(null);
        var cc = countsForTracker(cur);
        var totalCheckable = st.trackers.reduce(function (sum, t) {
            return sum + checkableCount(t);
        }, 0);
        var multiWorkspace = (st.workspaces || []).length > 1;
        var wsCounts = st.allWorkspaceCounts || { missing: 0, failed: 0 };
        return {
            cur: cur,
            actions: {
                all: {
                    action: "all",
                    label: window.t("check.all"),
                    enabled: totalCheckable > 0,
                    title: window.t("check.allTitle")
                },
                tracker: {
                    action: "tracker",
                    label: window.t("check.current"),
                    enabled: !!cur && checkableCount(cur) > 0,
                    title: window.t("check.currentTitle")
                },
                trackerMissing: {
                    action: "tracker-missing",
                    label: window.t("check.currentMissing", {
                        count: cc.missing
                    }),
                    enabled: !!cur && cc.missing > 0,
                    title: window.t("check.currentMissingTitle", {
                        count: cc.missing
                    })
                },
                trackerFailed: {
                    action: "tracker-failed",
                    label: window.t("check.currentFailed", {
                        count: cc.failed
                    }),
                    enabled: !!cur && cc.failed > 0,
                    title: window.t("check.currentFailedTitle", {
                        count: cc.failed
                    })
                },
                allMissing: {
                    action: "all-missing",
                    label: window.t("check.allMissing", {
                        count: total.missing
                    }),
                    enabled: total.missing > 0,
                    title: window.t("check.allMissingTitle", {
                        count: total.missing
                    })
                },
                allFailed: {
                    action: "all-failed",
                    label: window.t("check.allFailed", {
                        count: total.failed
                    }),
                    enabled: total.failed > 0,
                    title: window.t("check.allFailedTitle", {
                        count: total.failed
                    })
                },
                allWorkspaces: {
                    action: "all-workspaces",
                    label: window.t("check.allWorkspaces"),
                    enabled: multiWorkspace,
                    title: window.t("check.allWorkspacesTitle")
                },
                allWorkspacesMissing: {
                    action: "all-workspaces-missing",
                    label: window.t("check.allWorkspacesMissing", {
                        count: wsCounts.missing
                    }),
                    enabled: multiWorkspace && wsCounts.missing > 0,
                    title: window.t("check.allWorkspacesMissingTitle", {
                        count: wsCounts.missing
                    })
                },
                allWorkspacesFailed: {
                    action: "all-workspaces-failed",
                    label: window.t("check.allWorkspacesFailed", {
                        count: wsCounts.failed
                    }),
                    enabled: multiWorkspace && wsCounts.failed > 0,
                    title: window.t("check.allWorkspacesFailedTitle", {
                        count: wsCounts.failed
                    })
                }
            }
        };
    }

    function renderCheckActions(st) {
        var slot = document.getElementById("index-check-actions");
        if (!slot) return;
        destroyCheckMenu();
        checkMenuItems = [];
        var parts = [];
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
                    window.t("check.selectedAll", { count: n }),
                    n === 0,
                    window.t("check.selectedAllTitle")
                )
            );
            if (hasAnyChecked && sc.missing > 0) {
                parts.push(
                    checkBtnHtml(
                        "selected-missing",
                        window.t("check.selectedMissing", {
                            count: sc.missing
                        }),
                        false,
                        window.t("check.selectedMissingTitle", {
                            count: sc.missing
                        })
                    )
                );
            }
            if (hasAnyChecked && sc.failed > 0) {
                parts.push(
                    checkBtnHtml(
                        "selected-failed",
                        window.t("check.selectedFailed", {
                            count: sc.failed
                        }),
                        false,
                        window.t("check.selectedFailedTitle", {
                            count: sc.failed
                        })
                    )
                );
            }
            slot.innerHTML = parts.join("");
            return;
        }

        var data = buildCheckActionList(st);
        var actions = data.actions;
        var order = [
            "all",
            "tracker",
            "allMissing",
            "allFailed",
            "trackerMissing",
            "trackerFailed"
        ];
        if ((st.workspaces || []).length > 1) {
            order = order.concat([
                "allWorkspaces",
                "allWorkspacesMissing",
                "allWorkspacesFailed"
            ]);
        }
        var outside;
        if (st.allChecked) {
            outside = ["allMissing", "allFailed"];
        } else if (data.cur && data.cur.checked) {
            outside = ["all", "trackerMissing", "trackerFailed"];
        } else if (data.cur) {
            outside = ["all", "tracker"];
        } else {
            outside = ["all"];
        }
        outside.forEach(function (key) {
            var a = actions[key];
            parts.push(checkBtnHtml(a.action, a.label, !a.enabled, a.title));
        });
        var menuItems = [];
        order.forEach(function (key) {
            if (outside.indexOf(key) >= 0) return;
            var a = actions[key];
            menuItems.push(checkMenuItem(a.action, a.label, !a.enabled));
        });
        checkMenuItems = menuItems;
        parts.push(moreMenuButtonHtml(menuItems));
        slot.innerHTML = parts.join("");
        var trigger = slot.querySelector("[data-check-toggle-menu]");
        if (trigger) {
            checkMenuTrigger = trigger;
            checkMenuHandle = window.wb.bindFloatingCard(trigger, {
                content: menuContentHtml,
                placement: "bottom",
                align: "end",
                ariaLabel: window.t("index.more")
            });
            if (trigger.hasAttribute("data-check-menu-empty")) {
                trigger.addEventListener("click", function () {
                    window.createToast({
                        title: window.t("check.moreTitle"),
                        body: window.t("check.moreEmpty"),
                        titleClass: "bg-toast-warning",
                        bodyClass: "bg-toast-warning/80",
                        duration: 3,
                        replace: false
                    });
                });
            }
        }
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
        else if (action === "all-workspaces") checkAllWorkspaces("all");
        else if (action === "all-workspaces-missing")
            checkAllWorkspaces("missing");
        else if (action === "all-workspaces-failed")
            checkAllWorkspaces("failed");
    }

    function onTopbarActionsClick(e) {
        var slot = document.getElementById("index-check-actions");
        if (!slot || !slot.contains(e.target)) return;
        if (e.target.closest("[data-check-toggle-menu]")) return;
        var btn = e.target.closest("[data-check-action]");
        if (!btn || btn.disabled) return;
        executeCheckAction(btn.getAttribute("data-check-action"));
    }

    function onCheckMenuClick(e) {
        if (!e.target || !e.target.closest) return;
        var btn = e.target.closest(
            ".wb-floating-card .check-menu-list [data-check-action]"
        );
        if (!btn || btn.disabled) return;
        if (checkMenuHandle) checkMenuHandle.close();
        executeCheckAction(btn.getAttribute("data-check-action"));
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
                {
                    title: window.t("check.dialogTitle"),
                    okText: window.t("check.start")
                }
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
            msg = window.t("check.confirmSelectedMissing", {
                trackers: ids.length,
                count: counts.missing
            });
        } else if (scope === "failed") {
            msg = window.t("check.confirmSelectedFailed", {
                trackers: ids.length,
                count: counts.failed
            });
        } else {
            msg = window.t("check.confirmSelectedAll", {
                trackers: ids.length
            });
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
            msg = window.t("check.confirmCurrentMissing", {
                count: counts.missing
            });
        } else if (scope === "failed") {
            msg = window.t("check.confirmCurrentFailed", {
                count: counts.failed
            });
        } else {
            msg = window.t("check.confirmCurrentAll");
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
            window.t("check.confirmAll")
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
            window.t("check.confirmAllMissing", { count: total.missing })
        );
    }

    function checkAllWorkspaces(scope) {
        var msg;
        if (scope === "missing") {
            msg = window.t("check.confirmAllWorkspacesMissing", {
                count: allWorkspaceCounts.missing
            });
        } else if (scope === "failed") {
            msg = window.t("check.confirmAllWorkspacesFailed", {
                count: allWorkspaceCounts.failed
            });
        } else {
            msg = window.t("check.confirmAllWorkspaces");
        }
        runCheck(
            { scope: scope, all_workspaces: true },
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
                if (scope === "all") {
                    afterCheckJump(null);
                    return;
                }
                if (currentTracker) {
                    reloadCheckResults();
                    loadTrackerDetail(currentTracker);
                }
                loadTrackers();
            },
            msg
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
            window.t("check.confirmAllFailed", { count: total.failed })
        );
    }

    async function loadCurrentWorkspace() {
        try {
            var data = await window.api("/api/workspaces");
            currentWorkspaceId = (data && data.current) || "";
            workspaces = (data && data.workspaces) || [];
        } catch (e) {
            window.showRequestError(e);
        }
    }

    async function refreshApp(appId) {
        if (!currentWorkspaceId) await loadCurrentWorkspace();
        runCheck(
            {
                scope: "ids",
                ids: { [currentWorkspaceId]: { [currentTracker]: [appId] } }
            },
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
        var modal = window.createModal({
            title: window.t("index.newTracker"),
            body:
                '<input id="new-tracker-name" class="wb-input w-full" data-autofocus placeholder="' +
                window.escapeAttr(window.t("index.trackerNamePlaceholder")) +
                '">',
            footer:
                '<button type="button" data-modal-close class="wb-btn flex-1">' +
                window.escapeHtml(window.t("common.cancel")) +
                "</button>" +
                '<button id="btn-create-tracker" type="button" class="wb-btn wb-btn-primary flex-1">' +
                window.escapeHtml(window.t("common.create")) +
                "</button>",
            headerDivider: true,
            footerDivider: true
        });
        var createBtn = modal.querySelector("#btn-create-tracker");
        createBtn.onclick = async function () {
            if (createBtn.disabled) return;
            var name = modal.querySelector("#new-tracker-name").value.trim();
            if (!name) return;
            var label = createBtn.textContent;
            createBtn.disabled = true;
            createBtn.textContent = window.t("common.creating");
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
            appName === appId
                ? appName
                : window.t("index.nameWithId", { name: appName, id: appId });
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
                    window.escapeHtml(cur || window.t("common.notRecorded")) +
                    "</span>" +
                    '<span class="shrink-0 text-sub text-sm font-ui">→</span>' +
                    '<input class="wb-input flex-1 min-w-0" value="' +
                    window.escapeAttr(cur) +
                    '" placeholder="' +
                    window.escapeAttr(window.t("index.versionPlaceholder")) +
                    '" data-os="' +
                    window.escapeAttr(os) +
                    '">' +
                    "</span>" +
                    "</div>"
                );
            })
            .join("");
        if (!rows) {
            rows =
                '<div class="text-xs text-sub px-2 py-1.5">' +
                window.escapeHtml(window.t("index.noEditablePlatforms")) +
                "</div>";
        }
        var modal = window.createModal({
            title: window.t("index.edit"),
            subtitle: subtitle,
            body:
                '<div id="edit-platforms" class="flex flex-col gap-1">' +
                rows +
                "</div>",
            footer:
                '<div class="flex flex-col gap-3 w-full">' +
                '<label class="flex items-start gap-2 px-2 py-1.5 rounded-control cursor-pointer hover:bg-active transition-colors">' +
                '<span class="icon-bg inline-flex shrink-0">' +
                '<img src="/assets/svg/lock.svg" class="w-4 h-4 inline-block" alt="" draggable="false">' +
                "</span>" +
                '<span class="flex-1 min-w-0">' +
                '<span class="flex items-center gap-2">' +
                '<span class="text-sm text-text">' +
                window.escapeHtml(window.t("index.lockVersion")) +
                "</span>" +
                '<span class="ml-auto flex items-center gap-2 shrink-0">' +
                '<span id="edit-lock-state" class="text-xs text-sub">' +
                (originalLocked
                    ? window.escapeHtml(window.t("index.locked"))
                    : "") +
                "</span>" +
                window.switchHtml("edit-locked", originalLocked) +
                "</span>" +
                "</span>" +
                '<span class="block text-xs text-sub mt-0.5 leading-relaxed">' +
                window.escapeHtml(window.t("index.lockHint")) +
                "</span>" +
                "</span>" +
                "</label>" +
                '<button id="btn-save-version" type="button" class="wb-btn wb-btn-primary" style="--wb-btn-width:100%">' +
                window.escapeHtml(window.t("common.save")) +
                "</button>" +
                "</div>",
            headerDivider: true,
            footerDivider: true
        });
        var lockedInput = modal.querySelector("#edit-locked");
        var lockedState = modal.querySelector("#edit-lock-state");
        if (lockedInput) {
            lockedInput.addEventListener("change", function () {
                if (lockedState) {
                    lockedState.textContent = lockedInput.checked
                        ? window.t("index.locked")
                        : "";
                }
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
            saveBtn.textContent = window.t("common.saving");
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

    function onWorkspaceChanged(e) {
        currentWorkspaceId = (e && e.detail && e.detail.current) || "";
        detailSeq++;
        trackers = [];
        currentTracker = null;
        checkResults = {};
        softwareList = [];
        detailLoaded = false;
        multiSelect = false;
        selectedTrackers = [];
        allChecked = false;
        loadCurrentWorkspace();
        loadCheckState();
        loadTrackers();
    }

    onMount(function () {
        window.renderTopbar(window.t("nav.apps"));
        window.loadTrackers = loadTrackers;
        var slot = document.getElementById("index-check-actions");
        if (slot) slot.addEventListener("click", onTopbarActionsClick);
        document.addEventListener("click", onCheckMenuClick);
        document.addEventListener(
            "serein:workspace-changed",
            onWorkspaceChanged
        );
        renderCheckActions({
            trackers,
            currentTracker,
            multiSelect,
            selectedTrackers,
            allChecked,
            workspaces,
            allWorkspaceCounts
        });
        loadCurrentWorkspace();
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
        destroyCheckMenu();
        document.removeEventListener("click", onCheckMenuClick);
        document.removeEventListener(
            "serein:workspace-changed",
            onWorkspaceChanged
        );
        var slot = document.getElementById("index-check-actions");
        if (slot) {
            slot.removeEventListener("click", onTopbarActionsClick);
            slot.innerHTML = "";
        }
        if (window.loadTrackers === loadTrackers) delete window.loadTrackers;
    });
</script>

<div
    class="max-w-[1200px] mx-auto px-6 pt-6 flex gap-6 min-h-[calc(100vh-47px)]"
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
            <div class="flex min-h-[calc(100vh-95px)] items-center">
                <div
                    id="multi-view"
                    class="text-sub text-sm max-w-[820px] w-full pl-2"
                >
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("index.multiTitle")}
                    </h2>
                    {#if selectedTrackers.length === 0}
                        <p class="mb-4">{window.t("index.multiHint")}</p>
                    {/if}
                    <div
                        id="multi-list"
                        class="flex flex-col gap-1 max-w-[420px]"
                    >
                        {#if selectedTrackers.length === 0}
                            <div class="text-sub">
                                {window.t("index.multiEmpty")}
                            </div>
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
            <div class="flex min-h-[calc(100vh-95px)] items-center">
                <div
                    id="placeholder"
                    class="text-sub text-sm max-w-[820px] w-full pl-2"
                >
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("index.emptyTrackerTitle")}
                    </h2>
                    <p class="mb-2">
                        {window.t("index.emptyTrackerPrefix")}<a
                            href="/rules"
                            class="text-primary hover:underline"
                        >
                            {window.t("search.rulesPage")}
                        </a>{window.t("index.emptyTrackerSuffix")}
                    </p>
                </div>
            </div>
        {:else}
            <div class="flex min-h-[calc(100vh-95px)] items-center">
                <div
                    id="placeholder"
                    class="text-sub text-sm max-w-[820px] w-full pl-2"
                >
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("index.welcomeTitle")}
                    </h2>
                    <p class="mb-2">{window.t("index.welcomeTrackerHint")}</p>
                    <p class="mb-2">{window.t("index.welcomeSearchHint")}</p>
                    <p class="mb-8">
                        {window.t("index.welcomeRulesPrefix")}<a
                            href="/rules"
                            class="text-primary hover:underline"
                        >
                            {window.t("search.rulesPage")}
                        </a>{window.t("index.welcomeRulesSuffix")}
                    </p>
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("index.downloader")}
                    </h2>
                    <p id="downloader-info" class="mb-8 text-sub text-sm">
                        {window.t(
                            "index.currentDownloader"
                        )}{#if typeof window.SEREIN_DOWNLOADER !== "undefined"}{@html window.formatArrowHtml(
                                window.SEREIN_DOWNLOADER
                            )}{:else}{window.t("common.none")}{/if}
                    </p>
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("index.about")}
                    </h2>
                    <p class="mb-2">
                        {window.t("index.aboutPrefix")}<a
                            href="https://github.com/Vanadiry/Serein/"
                            onclick={(e) => {
                                e.preventDefault();
                                window.openExternalUrl(
                                    "https://github.com/Vanadiry/Serein/"
                                );
                            }}
                            class="text-primary hover:underline"
                        >
                            GitHub
                        </a>{window.t("index.aboutSuffix")}
                    </p>
                    <p>
                        {window.t("index.rulesSourcePrefix")}<a
                            href="https://github.com/Vanadiry/SereinRulesList/"
                            onclick={(e) => {
                                e.preventDefault();
                                window.openExternalUrl(
                                    "https://github.com/Vanadiry/SereinRulesList/"
                                );
                            }}
                            class="text-primary hover:underline"
                        >
                            SereinRulesList
                        </a>{window.t("index.rulesSourceSuffix")}
                    </p>
                </div>
            </div>
        {/if}
    </main>
</div>
