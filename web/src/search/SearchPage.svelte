<script>
    import { onMount } from "svelte";

    let query = $state("");
    let active = $state(false);
    let loading = $state(false);
    let searched = $state(false);
    let apps = $state([]);
    let rules = $state([]);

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
            return;
        }
        active = true;
        loading = true;
        var mySeq = ++seq;
        try {
            var d =
                (await window.api("/api/search?q=" + encodeURIComponent(q))) ||
                {};
            if (mySeq !== seq) return;
            apps = d.apps || [];
            rules = d.rules || [];
        } catch (e) {
            if (mySeq !== seq) return;
            apps = [];
            rules = [];
        }
        if (mySeq !== seq) return;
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
    <div
        class="flex items-stretch bg-input border border-bord-strong rounded-card overflow-hidden focus-within:border-accent transition-colors"
    >
        <input
            bind:this={inputEl}
            value={query}
            oninput={onInput}
            onkeydown={onKeydown}
            placeholder={window.t("search.placeholder")}
            class="flex-1 px-4 py-3 bg-transparent text-base outline-none border-0 min-w-0"
        />
    </div>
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
                    class="text-accent hover:underline"
                >
                    {window.t("search.rulesPage")}
                </a>{window.t("search.emptySuffix")}
            </p>
        </div>
    {:else}
        {#if apps.length}
            <div class="mb-6">
                <div class="flex items-center gap-2 mb-3">
                    <span class="w-[3px] h-[18px] bg-accent rounded-chip"
                    ></span>
                    <span class="font-bold text-sm">
                        {window.t("search.apps")}
                    </span>
                    <span class="text-xs text-sub">({apps.length})</span>
                </div>
                <div class="flex flex-col gap-1">
                    {#each apps as it (it.tracker_id + ":" + it.app_id)}
                        <a
                            href={"/?tracker=" +
                                encodeURIComponent(it.tracker_id) +
                                "&app=" +
                                encodeURIComponent(it.app_id)}
                            class="flex items-center gap-3 bg-surface border border-bord-mid rounded-control py-2 px-3 cursor-pointer hover:border-accent transition-colors no-underline"
                        >
                            <div class="flex-1 min-w-0">
                                <div class="text-sm font-semibold truncate">
                                    {it.name || it.app_id}
                                </div>
                                <div class="text-xs text-sub truncate mt-0.5">
                                    {versionText(it.current_version)}
                                </div>
                            </div>
                            {#if it.tracker_name}
                                <div
                                    class="text-xs text-sub shrink-0 max-w-[30%] truncate"
                                >
                                    {it.tracker_name}
                                </div>
                            {/if}
                        </a>
                    {/each}
                </div>
            </div>
        {/if}
        {#if rules.length}
            <div class="mb-6">
                <div class="flex items-center gap-2 mb-3">
                    <span class="w-[3px] h-[18px] bg-accent rounded-chip"
                    ></span>
                    <span class="font-bold text-sm">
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
                            class="flex items-center gap-3 bg-surface border border-bord-mid rounded-control py-2 px-3 cursor-pointer hover:border-accent transition-colors no-underline"
                        >
                            <div class="flex-1 min-w-0">
                                <div class="text-sm font-semibold truncate">
                                    {it.name || it.app_id}
                                </div>
                                <div class="text-xs text-sub truncate mt-0.5">
                                    {it.description ||
                                        window.t("search.noDescription")}
                                </div>
                            </div>
                            {#if it.source_name}
                                <div
                                    class="text-xs text-sub shrink-0 max-w-[30%] truncate"
                                >
                                    {it.source_name}
                                </div>
                            {/if}
                        </a>
                    {/each}
                </div>
            </div>
        {/if}
    {/if}
</div>
