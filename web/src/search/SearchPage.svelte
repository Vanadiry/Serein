<script>
    import { onMount } from "svelte";

    let query = $state("");
    let active = $state(false);
    let loading = $state(false);
    let searched = $state(false);
    let apps = $state([]);
    let rules = $state([]);
    let resultQuery = $state("");

    let inputEl;
    let timer;
    let seq = 0;

    async function doSearch() {
        var q = query.trim();
        if (!q) {
            seq++;
            active = false;
            loading = false;
            searched = false;
            apps = [];
            rules = [];
            resultQuery = "";
            return;
        }
        active = true;
        loading = true;
        var mySeq = ++seq;
        try {
            var d = (await window.apiPost("/api/search", { q: q })) || {};
            if (mySeq !== seq) return;
            apps = d.apps || [];
            rules = d.rules || [];
        } catch (e) {
            if (mySeq !== seq) return;
            apps = [];
            rules = [];
        }
        if (mySeq !== seq) return;
        resultQuery = q;
        searched = true;
        loading = false;
    }

    function scheduleSearch() {
        clearTimeout(timer);
        timer = setTimeout(doSearch, 220);
    }

    function onInput(e) {
        query = e.currentTarget.value;
        scheduleSearch();
    }

    function onKeydown(e) {
        if (e.key === "Enter") {
            clearTimeout(timer);
            doSearch();
        }
    }

    function onGlobalKeydown(e) {
        if (e.key !== "/" || document.activeElement === inputEl) return;
        var t = e.target;
        if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA")) return;
        e.preventDefault();
        if (inputEl) inputEl.focus();
    }

    function highlight(text) {
        return window.wb.highlightText(
            text == null ? "" : String(text),
            resultQuery
        );
    }

    function versionText(cv) {
        var parts = [];
        Object.keys(cv || {})
            .sort(window.cmpPlatform)
            .forEach(function (os) {
                parts.push(os + " " + cv[os]);
            });
        return parts.length
            ? parts.join(" · ")
            : window.t("common.notRecorded");
    }

    function appHref(it) {
        var params = new URLSearchParams();
        if (it.workspace_id) params.set("workspace_id", it.workspace_id);
        params.set("tracker", it.tracker_id);
        params.set("app", it.app_id);
        return "/?" + params.toString();
    }

    onMount(function () {
        window.renderTopbar(window.t("nav.search"));
        var q = new URLSearchParams(location.search).get("q");
        if (q) {
            query = q;
            doSearch();
        }
        if (inputEl) inputEl.focus();
        document.addEventListener("keydown", onGlobalKeydown);
        return function () {
            document.removeEventListener("keydown", onGlobalKeydown);
            clearTimeout(timer);
            seq++;
        };
    });
</script>

<div
    id="search-area"
    style="transition: margin-top 0.35s ease"
    class={active ? "" : "mt-[25vh]"}
>
    <input
        bind:this={inputEl}
        value={query}
        oninput={onInput}
        onkeydown={onKeydown}
        placeholder={window.t("search.placeholder")}
        class="wb-input wb-input-lg w-full min-w-0"
    />
</div>

<div id="results" class="mt-6">
    {#if !active}
        <div class="text-sub text-sm text-center py-16">
            <h2 class="text-lg font-semibold text-text mb-3">
                {window.t("search.title")}
            </h2>
            <p class="mb-2">{window.t("search.hint")}</p>
        </div>
    {:else if loading}
        <div class="text-center py-10 text-sub">
            {window.t("search.searching")}
        </div>
    {:else if searched && apps.length === 0 && rules.length === 0}
        <div class="text-sub text-sm text-center py-16">
            <h2 class="text-lg font-semibold text-text mb-3">
                {window.t("search.emptyTitle")}
            </h2>
            <p class="mb-2">
                {window.t("search.emptyTry")}<a
                    href="/rules"
                    class="text-primary hover:underline"
                >
                    {window.t("search.rulesPage")}
                </a>{window.t("search.emptySuffix")}
            </p>
        </div>
    {:else}
        {#if apps.length}
            <div class="mb-6">
                <div class="wb-section-title mb-3">
                    <span class="wb-section-bar" aria-hidden="true"></span>
                    <span class="wb-section-title-label text-sm">
                        {window.t("search.apps")}
                    </span>
                    <span class="text-xs text-sub">({apps.length})</span>
                </div>
                <div class="flex flex-col gap-1">
                    {#each apps as it (it.workspace_id + ":" + it.tracker_id + ":" + it.app_id)}
                        <a
                            href={appHref(it)}
                            class="wb-card wb-card-row wb-card-bordered wb-hover-border cursor-pointer no-underline"
                        >
                            <div class="wb-card-row-content">
                                <div class="wb-card-main">
                                    <div class="wb-card-title">
                                        {@html highlight(it.name || it.app_id)}
                                    </div>
                                    <div class="wb-card-subtitle">
                                        {versionText(it.current_version)}
                                    </div>
                                </div>
                                {#if it.workspace_name || it.tracker_name}
                                    <span class="wb-card-trailing">
                                        {it.workspace_name ||
                                            ""}{#if it.workspace_name && it.tracker_name}
                                            ·
                                        {/if}{it.tracker_name || ""}
                                    </span>
                                {/if}
                            </div>
                        </a>
                    {/each}
                </div>
            </div>
        {/if}
        {#if rules.length}
            <div class="mb-6">
                <div class="wb-section-title mb-3">
                    <span class="wb-section-bar" aria-hidden="true"></span>
                    <span class="wb-section-title-label text-sm">
                        {window.t("search.rules")}
                    </span>
                    <span class="text-xs text-sub">({rules.length})</span>
                </div>
                <div class="flex flex-col gap-1">
                    {#each rules as it (it.source_id + ":" + it.app_id)}
                        <a
                            href={"/rules?source=" +
                                encodeURIComponent(it.source_id) +
                                "&rule=" +
                                encodeURIComponent(it.app_id)}
                            class="wb-card wb-card-row wb-card-bordered wb-hover-border cursor-pointer no-underline"
                        >
                            <div class="wb-card-row-content">
                                <div class="wb-card-main">
                                    <div class="wb-card-title">
                                        {@html highlight(it.name || it.app_id)}
                                    </div>
                                    <div class="wb-card-subtitle">
                                        {@html highlight(
                                            it.description ||
                                                window.t("search.noDescription")
                                        )}
                                    </div>
                                </div>
                                {#if it.source_name}
                                    <span class="wb-card-trailing">
                                        {it.source_name}
                                    </span>
                                {/if}
                            </div>
                        </a>
                    {/each}
                </div>
            </div>
        {/if}
    {/if}
</div>
