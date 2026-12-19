<script>
    import PlatformIcon from "../lib/PlatformIcon.svelte";
    import VersionDisplay from "./VersionDisplay.svelte";
    import { formatRelativeTime, formatLocalTime } from "./time.js";
    import { highlightStatusOf, isActionableUpdate } from "./version.js";

    let { app, checked, onConfirm, onEdit, onOpenLinks, onRefresh } = $props();

    let highlightStatus = $derived(highlightStatusOf(app, checked));
    let actionableUpdate = $derived(isActionableUpdate(app, checked));
    let st = $derived(window.statusInfo(app.status));

    let rowStyle = $derived.by(function () {
        if (app.locked || !window.highlightUpdatesEnabled()) return undefined;
        if (highlightStatus === "update") {
            return "border-color:var(--c-warn);background:color-mix(in srgb,var(--c-warn) 10%,var(--c-surface-alt))";
        }
        if (highlightStatus === "older") {
            return "border-color:var(--c-err);background:color-mix(in srgb,var(--c-err) 10%,var(--c-surface-alt))";
        }
        return undefined;
    });

    let links = $derived.by(function () {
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
    });

    function nameTooltip() {
        return (
            window.escapeHtml(app.app_id || "") +
            (app.description
                ? "<br>" + window.escapeHtml(app.description)
                : "") +
            (st ? "<br>状态：" + window.escapeHtml(st.message) : "")
        );
    }

    function confirmedTooltip(ts) {
        return window.escapeHtml("确认于 " + formatLocalTime(ts));
    }
</script>

<div
    data-appid={app.app_id}
    class="flex items-center bg-surface-alt border border-bord-mid rounded-control pl-2 pr-4 h-16 hover:border-bord transition-colors mb-2 overflow-hidden"
    style={rowStyle}
>
    <div class="flex-1 min-w-0 pr-4 flex flex-col justify-center">
        <div class="text-base font-semibold truncate pl-1">
            <span
                role="note"
                class="select-text{st && st.nameClass
                    ? ' ' + st.nameClass
                    : ''}"
                data-tip={nameTooltip()}
                onmouseenter={(e) => window.showTooltip(e, nameTooltip())}
                onmouseleave={() => window.hideTooltip()}
            >
                {app.name || app.app_id}
            </span>
            {#if app.confirmed_at}
                <span
                    role="note"
                    class="text-sub text-xs ml-1"
                    data-tip={confirmedTooltip(app.confirmed_at)}
                    onmouseenter={(e) =>
                        window.showTooltip(
                            e,
                            confirmedTooltip(app.confirmed_at)
                        )}
                    onmouseleave={() => window.hideTooltip()}
                >
                    ({formatRelativeTime(app.confirmed_at)})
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
            <VersionDisplay {app} {checked} />
        </div>
    </div>
    <span class="flex items-center gap-2 shrink-0">
        {#each links as link (link.key)}
            {@html link.html}
        {/each}
        <span
            class="mx-3 w-7 h-7 inline-flex items-center justify-center shrink-0"
        >
            {#if app.locked}
                <span
                    role="note"
                    class="lock-mark w-7 h-7 inline-flex items-center justify-center shrink-0"
                    data-tip="已锁定版本"
                    onmouseenter={(e) => window.showTooltip(e, "已锁定版本")}
                    onmouseleave={() => window.hideTooltip()}
                >
                    <img
                        src="/assets/svg/lock.svg"
                        alt="已锁定版本"
                        class="w-5 h-5"
                        draggable="false"
                    />
                </span>
            {:else if actionableUpdate}
                <button
                    type="button"
                    onclick={() => onConfirm(app.app_id)}
                    class="border-0 bg-transparent p-0 cursor-pointer w-7 h-7 shrink-0 inline-flex items-center justify-center"
                    data-tip="确认这个更新"
                    onmouseenter={(e) => window.showTooltip(e, "确认这个更新")}
                    onmouseleave={() => window.hideTooltip()}
                >
                    {@html window.iconYes("应用更新", "w-5 h-5")}
                </button>
            {/if}
        </span>
        <button
            type="button"
            onclick={() => onEdit(app.app_id)}
            class="border-0 bg-transparent p-0 cursor-pointer w-7 h-7 shrink-0 inline-flex items-center justify-center"
            data-tip="编辑"
            onmouseenter={(e) => window.showTooltip(e, "编辑")}
            onmouseleave={() => window.hideTooltip()}
        >
            {@html window.iconImg("edit", "编辑", "w-5 h-5")}
        </button>
        <button
            type="button"
            onclick={() =>
                onOpenLinks(
                    app.app_id,
                    app.official_website || "",
                    app.name || app.app_id
                )}
            class="cursor-pointer hover:opacity-80 transition-opacity border-0 bg-transparent p-0 w-7 h-7 shrink-0 inline-flex items-center justify-center"
            data-tip="官网/下载地址"
            onmouseenter={(e) => window.showTooltip(e, "官网/下载地址")}
            onmouseleave={() => window.hideTooltip()}
        >
            {@html window.iconImg("link", "官网/下载地址", "w-5 h-5")}
        </button>
        <button
            type="button"
            onclick={() => onRefresh(app.app_id)}
            class="border-0 bg-transparent p-0 cursor-pointer w-7 h-7 shrink-0 inline-flex items-center justify-center"
            data-tip="检查更新"
            onmouseenter={(e) => window.showTooltip(e, "检查更新")}
            onmouseleave={() => window.hideTooltip()}
        >
            {@html window.iconImg("refresh", "检查更新", "w-5 h-5")}
        </button>
    </span>
</div>
