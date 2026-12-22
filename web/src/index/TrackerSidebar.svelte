<script>
    let {
        trackers,
        currentTracker,
        multiSelect,
        selectedTrackers,
        onSelect,
        onJumpUpdate,
        onToggleMulti,
        onNewTracker
    } = $props();

    function trackerCls(t) {
        var on = multiSelect
            ? selectedTrackers.indexOf(t.id) >= 0
            : currentTracker === t.id;
        return on
            ? "text-text bg-surface border-l-[2px] border-l-primary"
            : "text-sub hover:text-text border-l-[2px] border-l-transparent hover:bg-surface hover:border-l-bord";
    }

    function badgeCls() {
        return window.highlightUpdatesEnabled() ? "text-warning" : "text-sub";
    }
</script>

<aside class="w-[200px] shrink-0 pr-4 border-r border-bord-mid">
    <div class="sticky top-6 flex flex-col max-h-[calc(100vh-71px)]">
        <div
            class="shrink-0 flex items-center justify-between gap-2 pb-2 mb-2 border-b border-bord-mid"
        >
            <div class="text-sm text-sub font-semibold">Tracker</div>
            <button
                id="btn-multi"
                onclick={() => onToggleMulti()}
                class="text-xs cursor-pointer border rounded-chip bg-transparent px-2 py-0.5 transition-colors {multiSelect
                    ? 'text-primary font-semibold border-primary'
                    : 'text-sub hover:text-text border-bord'}"
                title={window.t("sidebar.multiTitle")}
            >
                {window.t("sidebar.multi")}
            </button>
        </div>
        <div class="flex-1 min-h-0 overflow-y-auto scrollbar-hidden pb-6">
            <nav id="tracker-nav" class="flex flex-col gap-0.5">
                {#each trackers as t (t.id)}
                    <div
                        role="button"
                        tabindex="0"
                        onclick={() => onSelect(t.id)}
                        onkeydown={(e) => {
                            if (e.key === "Enter" || e.key === " ") {
                                e.preventDefault();
                                onSelect(t.id);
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
                                        onJumpUpdate(t.id);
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
                onclick={onNewTracker}
                class="mt-3 w-full text-center text-xs text-sub hover:text-text border border-dashed border-bord-strong rounded-control py-1.5 cursor-pointer hover:border-primary transition-colors"
            >
                {window.t("index.newTracker")}
            </button>
        </div>
    </div>
</aside>
