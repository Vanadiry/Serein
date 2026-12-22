<script>
    import { onMount, onDestroy } from "svelte";

    let sources = $state([]);
    let currentSource = $state(null);
    let allSourceRules = $state([]);
    let trackedApps = $state([]);
    let activeFilters = $state({});
    let showTrackedOnly = $state(false);
    let showUntrackedOnly = $state(false);
    let checked = $state({});
    let added = $state({});
    let copyFeedback = $state({});

    let sourceSeq = 0;
    let copyTimers = {};

    let platforms = $derived.by(function () {
        var allPlatforms = [];
        var seen = {};
        for (var i = 0; i < allSourceRules.length; i++) {
            var plats = allSourceRules[i].platforms || [];
            for (var j = 0; j < plats.length; j++) {
                if (!seen[plats[j]]) {
                    seen[plats[j]] = true;
                    allPlatforms.push(plats[j]);
                }
            }
        }
        return allPlatforms.sort(window.cmpPlatform);
    });

    let filteredRules = $derived.by(function () {
        var list = allSourceRules;
        if (showTrackedOnly) {
            list = list.filter(function (r) {
                return trackedApps.indexOf(r.app_id) >= 0;
            });
        }
        if (showUntrackedOnly) {
            list = list.filter(function (r) {
                return trackedApps.indexOf(r.app_id) < 0;
            });
        }
        var active = Object.keys(activeFilters).filter(function (k) {
            return activeFilters[k];
        });
        if (active.length) {
            list = list.filter(function (r) {
                return (r.platforms || []).some(function (p) {
                    return activeFilters[p];
                });
            });
        }
        return list;
    });

    async function loadSources() {
        try {
            sources = (await window.api("/api/rules")) || [];
        } catch (e) {
            window.showRequestError(e);
        }
    }

    async function loadTrackedApps() {
        try {
            trackedApps = (await window.api("/api/tracker/apps")) || [];
        } catch (e) {}
    }

    async function selectSource(id) {
        currentSource = id;
        loadSources();
        var mySeq = ++sourceSeq;
        checked = {};
        added = {};
        copyFeedback = {};
        var rules;
        try {
            rules =
                (await window.api(
                    "/api/rules?source=" + encodeURIComponent(id)
                )) || [];
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        if (mySeq !== sourceSeq) return;
        allSourceRules = rules;
        activeFilters = {};
        showTrackedOnly = false;
        showUntrackedOnly = false;
    }

    function sourceCls(s) {
        return s.source_id === currentSource
            ? "text-text bg-surface border-l-[2px] border-l-primary"
            : "text-sub hover:text-text border-l-[2px] border-l-transparent hover:bg-surface hover:border-l-bord";
    }

    function chipCls(active) {
        return active
            ? "px-2 py-0.5 rounded-chip text-xs border border-primary bg-primary text-white cursor-pointer transition-colors"
            : "px-2 py-0.5 rounded-chip text-xs border border-bord bg-transparent text-sub hover:text-text cursor-pointer transition-colors";
    }

    function orderedPlatforms(r) {
        return (r.platforms || []).slice().sort(window.cmpPlatform);
    }

    function toggleFilter(os) {
        activeFilters = { ...activeFilters, [os]: !activeFilters[os] };
    }

    function toggleTrackedFilter() {
        showTrackedOnly = !showTrackedOnly;
        if (showTrackedOnly) showUntrackedOnly = false;
    }

    function toggleUntrackedFilter() {
        showUntrackedOnly = !showUntrackedOnly;
        if (showUntrackedOnly) showTrackedOnly = false;
    }

    function isChecked(appId, os) {
        return !!(checked[appId] && checked[appId][os]);
    }

    function toggleChecked(appId, os, value) {
        checked = {
            ...checked,
            [appId]: { ...(checked[appId] || {}), [os]: value }
        };
    }

    function selectedPlatforms(r) {
        return orderedPlatforms(r).filter(function (p) {
            return isChecked(r.app_id, p);
        });
    }

    async function addToTracker(appId, platforms) {
        var res;
        try {
            res = await window.apiPost("/api/tracker/add", {
                app_id: appId,
                platforms: platforms
            });
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        if (res && res.error) return;
        added = { ...added, [appId]: true };
        if (trackedApps.indexOf(appId) < 0) {
            trackedApps = [...trackedApps, appId];
        }
    }

    function copyTrackerSnippet(appId, platforms) {
        var snippet = '[[tracker]]\napp_id = "' + appId + '"';
        if (platforms.length) {
            snippet +=
                "\nplatforms = [" +
                platforms
                    .map(function (p) {
                        return '"' + p + '"';
                    })
                    .join(", ") +
                "]";
        }
        snippet += "\n";
        var setFeedback = function (text, cls) {
            copyFeedback = {
                ...copyFeedback,
                [appId]: { text: text, cls: cls }
            };
            clearTimeout(copyTimers[appId]);
            copyTimers[appId] = setTimeout(function () {
                var next = { ...copyFeedback };
                delete next[appId];
                copyFeedback = next;
                copyTimers[appId] = null;
            }, 1500);
        };
        window.copyToClipboard(snippet).then(
            function () {
                setFeedback(window.t("rules.copied"), "text-success");
            },
            function () {
                setFeedback(window.t("rules.copyFailed"), "text-danger");
            }
        );
    }

    function devSourcesTooltipHtml(list) {
        return (list || [])
            .map(function (item) {
                var path = String(item);
                return window.wb.tooltipLinkRow(path, path, { kind: "path" });
            })
            .join("");
    }

    function tooltipHtml(r) {
        var st = window.statusInfo(r.status);
        var parts = [];
        parts.push(
            window.wb.tooltipHeader({
                title: r.name || r.app_id,
                subtitle: r.description
                    ? window.t("software.descriptionPrefix", {
                          description: window.escapeHtml(r.description)
                      })
                    : ""
            }) +
                window.wb.tooltipBody(
                    window.t("software.appIdPrefix", {
                        id: window.escapeHtml(r.app_id || "")
                    })
                )
        );
        if (st) {
            var dot =
                st.level === "error" || st.level === "removed"
                    ? "bg-danger"
                    : "bg-warning";
            parts.push(
                window.wb.tooltipBody(
                    '<div class="flex items-start gap-2">' +
                        '<span class="inline-block w-2 h-2 rounded-pill shrink-0 mt-1.5 ' +
                        dot +
                        '"></span>' +
                        "<span>" +
                        window.t("software.statusPrefix", {
                            status: window.escapeHtml(st.message)
                        }) +
                        "</span>" +
                        "</div>"
                )
            );
        }
        return parts.join(window.wb.tooltipDivider());
    }

    onMount(function () {
        window.renderTopbar(window.t("nav.rules"));
        window.loadSources = loadSources;
        window
            .api("/api/config")
            .then(function (d) {
                if (d && Array.isArray(d.source_dev) && d.source_dev.length) {
                    var b = document.getElementById("btn-rule-check-dev");
                    if (b) {
                        b.style.display = "";
                        b.removeAttribute("title");
                        b.setAttribute(
                            "data-tip",
                            devSourcesTooltipHtml(d.source_dev)
                        );
                        b.onmouseenter = function (e) {
                            window.showTooltip(e);
                        };
                        b.onmouseleave = function () {
                            window.hideTooltip();
                        };
                    }
                }
            })
            .catch(function () {});
        loadTrackedApps();
        loadSources();
        (async function () {
            var qp = new URLSearchParams(location.search);
            var sid = qp.get("source");
            var rid = qp.get("rule");
            if (!sid) return;
            await selectSource(sid);
            if (!rid) return;
            setTimeout(function () {
                var el = document.querySelector(
                    '[data-appid="' + CSS.escape(rid) + '"]'
                );
                if (!el) return;
                el.scrollIntoView({ block: "center" });
                el.classList.add("ring-2", "ring-primary");
                setTimeout(function () {
                    el.classList.remove("ring-2", "ring-primary");
                }, 2500);
            }, 200);
        })();
    });

    onDestroy(function () {
        sourceSeq++;
        for (var id in copyTimers) {
            if (copyTimers[id]) clearTimeout(copyTimers[id]);
        }
        if (window.loadSources === loadSources) delete window.loadSources;
    });
</script>

<div
    class="max-w-[1200px] mx-auto px-6 pt-6 flex gap-6 min-h-[calc(100vh-47px)]"
>
    <aside class="w-[200px] shrink-0 pr-4 border-r border-bord-mid">
        <div class="sticky top-6 flex flex-col max-h-[calc(100vh-71px)]">
            <div
                class="shrink-0 text-sm text-sub font-semibold pb-2 mb-2 border-b border-bord-mid"
            >
                {window.t("rules.sourceTitle")}
            </div>
            <div class="flex-1 min-h-0 overflow-y-auto scrollbar-hidden pb-6">
                <nav id="source-nav" class="flex flex-col gap-0.5">
                    {#each sources as s (s.source_id)}
                        <button
                            onclick={() => selectSource(s.source_id)}
                            class="text-left flex items-center justify-between gap-2 px-3 py-2 text-sm rounded-r-chip transition-colors {sourceCls(
                                s
                            )}"
                        >
                            <span class="flex-1 min-w-0 truncate">
                                {s.name || s.source_id}
                            </span>
                            <span class="shrink-0 text-xs text-sub">
                                ({s.app_count})
                            </span>
                        </button>
                    {/each}
                </nav>
            </div>
        </div>
    </aside>

    <main class="flex-1 min-w-0 pb-6">
        {#if !currentSource}
            <div class="flex min-h-[calc(100vh-95px)] items-center">
                <div
                    id="welcome-view"
                    class="text-sub text-sm max-w-[820px] w-full pl-2"
                >
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("rules.title")}
                    </h2>
                    <p class="mb-2">{window.t("rules.welcome")}</p>
                    <p class="mb-8">{window.t("rules.welcomePull")}</p>
                    <h2 class="text-lg font-semibold text-text mb-3">
                        {window.t("rules.modifyTracker")}
                    </h2>
                    <p class="mb-2">
                        {window.t("rules.modifyHint1")}<br />
                        {window.t("rules.modifyHint2")}
                    </p>
                    <p>{window.t("rules.manualHint")}</p>
                </div>
            </div>
        {:else}
            <div id="card-view">
                <div class="flex items-center gap-2 mb-4">
                    <div class="wb-section-title min-w-0">
                        <span class="wb-section-bar" aria-hidden="true"></span>
                        <span
                            id="source-title"
                            class="wb-section-title-label text-sm"
                        >
                            {currentSource}
                        </span>
                    </div>
                    <span class="flex-1"></span>
                    <span id="filter-platforms" class="flex items-center gap-1">
                        <span class="text-xs text-sub mr-1">
                            {window.t("rules.filter")}
                        </span>
                        {#each platforms as p (p)}
                            <button
                                onclick={() => toggleFilter(p)}
                                id={"btn-filter-" + p}
                                class={chipCls(!!activeFilters[p])}
                            >
                                {window.platformLabel(p)}
                            </button>
                        {/each}
                        <button
                            onclick={toggleTrackedFilter}
                            id="btn-tracked-filter"
                            class={chipCls(showTrackedOnly)}
                        >
                            {window.t("rules.tracked")}
                        </button>
                        <button
                            onclick={toggleUntrackedFilter}
                            id="btn-untracked-filter"
                            class={chipCls(showUntrackedOnly)}
                        >
                            {window.t("rules.untracked")}
                        </button>
                    </span>
                </div>
                <div
                    id="card-grid"
                    class="grid gap-3"
                    style="grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));"
                >
                    {#if allSourceRules.length === 0}
                        <div class="col-span-full">
                            <div class="text-sub text-sm text-center py-16">
                                <h2
                                    class="text-lg font-semibold text-text mb-3"
                                >
                                    {window.t("rules.emptyTitle")}
                                </h2>
                                <p class="mb-2">
                                    {window.t("rules.emptyBody")}
                                </p>
                            </div>
                        </div>
                    {:else}
                        {#each filteredRules as r (r.app_id)}
                            {@const st = window.statusInfo(r.status)}
                            {@const platList = orderedPlatforms(r)}
                            <div
                                data-appid={r.app_id}
                                class="bg-surface-alt border border-bord-mid rounded-card p-3 flex flex-col hover:border-bord-strong transition-colors"
                            >
                                <div class="text-sm font-semibold truncate">
                                    <span
                                        role="note"
                                        class="select-text{st && st.nameClass
                                            ? ' ' + st.nameClass
                                            : ''}"
                                        title={r.name || r.app_id}
                                        data-tip={tooltipHtml(r)}
                                        onmouseenter={(e) =>
                                            window.showTooltip(e)}
                                        onmouseleave={() =>
                                            window.hideTooltip()}
                                    >
                                        {r.name || r.app_id}
                                    </span>
                                    {#if st}
                                        <span
                                            class="inline-block w-2 h-2 rounded-pill align-middle {st.level ===
                                                'error' ||
                                            st.level === 'removed'
                                                ? 'bg-danger'
                                                : 'bg-warning'}"
                                        ></span>
                                    {/if}
                                </div>
                                <div
                                    class="select-text text-xs text-sub mt-1 truncate"
                                    title={r.description || r.app_id}
                                >
                                    {r.description || r.app_id}
                                </div>
                                <div
                                    class="flex-1 mt-3 grid grid-cols-2 gap-1.5 content-start"
                                >
                                    {#each platList as p (p)}
                                        <label
                                            class="flex items-center gap-1.5 px-1 py-0.5 text-xs text-sub cursor-pointer min-w-0"
                                        >
                                            <input
                                                type="checkbox"
                                                class="wb-checkbox shrink-0"
                                                data-os={p}
                                                checked={isChecked(r.app_id, p)}
                                                onchange={(e) =>
                                                    toggleChecked(
                                                        r.app_id,
                                                        p,
                                                        e.currentTarget.checked
                                                    )}
                                            />
                                            <span class="truncate">
                                                {window.platformLabel(p)}
                                            </span>
                                        </label>
                                    {/each}
                                </div>
                                <div class="mt-3 flex gap-2">
                                    <button
                                        onclick={() =>
                                            addToTracker(
                                                r.app_id,
                                                selectedPlatforms(r)
                                            )}
                                        class="flex-1 text-center text-xs border rounded-md py-1 cursor-pointer hover:border-primary transition-colors {added[
                                            r.app_id
                                        ]
                                            ? 'text-success border-success/50'
                                            : 'text-sub border-bord hover:text-text'}"
                                    >
                                        {added[r.app_id]
                                            ? "✓"
                                            : window.t("rules.track")}
                                    </button>
                                    <button
                                        onclick={() =>
                                            copyTrackerSnippet(
                                                r.app_id,
                                                selectedPlatforms(r)
                                            )}
                                        class="flex-1 text-center text-xs border rounded-md py-1 cursor-pointer hover:border-primary transition-colors {copyFeedback[
                                            r.app_id
                                        ]
                                            ? copyFeedback[r.app_id].cls +
                                              ' border-bord'
                                            : 'text-sub border-bord hover:text-text'}"
                                    >
                                        {copyFeedback[r.app_id]
                                            ? copyFeedback[r.app_id].text
                                            : window.t("common.copy")}
                                    </button>
                                </div>
                            </div>
                        {/each}
                    {/if}
                </div>
            </div>
        {/if}
    </main>
</div>
