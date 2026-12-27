<script>
    import PlatformIcon from "../lib/PlatformIcon.svelte";
    import VersionDisplay from "./VersionDisplay.svelte";
    import { formatRelativeTime, formatLocalTime } from "./time.js";
    import { canConfirmUpdate, highlightStatusOf } from "./version.js";

    let { app, checked, onConfirm, onEdit, onOpenLinks, onRefresh } = $props();

    let highlightStatus = $derived(highlightStatusOf(app, checked));
    let canConfirm = $derived(canConfirmUpdate(app, checked));
    let st = $derived(window.statusInfo(app.status));

    let rowStyle = $derived.by(function () {
        if (app.locked || !window.highlightUpdatesEnabled()) return undefined;
        if (highlightStatus === "update") {
            return "border-color:var(--wb-warning);background:color-mix(in srgb,var(--wb-warning) 10%,var(--wb-surface-alt))";
        }
        if (highlightStatus === "older") {
            return "border-color:var(--wb-danger);background:color-mix(in srgb,var(--wb-danger) 10%,var(--wb-surface-alt))";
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
                                command: p.is_command,
                                workspaceId: app.workspace_id,
                                trackerId: app.tracker_id,
                                appId: app.app_id
                            }
                        )
                    });
                });
            });
        return out;
    });

    function softwareTooltip() {
        var parts = [];
        var top =
            window.wb.tooltipHeader({
                title: app.name || app.app_id,
                subtitle: app.description
                    ? window.t("software.descriptionPrefix", {
                          description: window.escapeHtml(app.description)
                      })
                    : ""
            }) +
            window.wb.tooltipBody(
                window.t("software.appIdPrefix", {
                    id: window.escapeHtml(app.app_id || "")
                })
            );
        parts.push(top);

        if (st) {
            var dot =
                st.level === "error" || st.level === "removed"
                    ? " is-danger"
                    : "";
            parts.push(
                window.wb.tooltipBody(
                    '<div class="flex items-start gap-2">' +
                        '<span class="ui-dot shrink-0 mt-1.5' +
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

        if (app.confirmed_at) {
            parts.push(
                window.wb.tooltipBody(
                    window.t("software.confirmedAt", {
                        time: window.escapeHtml(
                            formatLocalTime(app.confirmed_at)
                        )
                    })
                )
            );
        }

        return parts.join(window.wb.tooltipDivider());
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
                data-tip={softwareTooltip()}
                onmouseenter={(e) => window.showTooltip(e)}
                onmouseleave={() => window.hideTooltip()}
            >
                {app.name || app.app_id}
            </span>
            {#if app.confirmed_at}
                <span role="note" class="text-sub text-xs ml-1">
                    ({formatRelativeTime(app.confirmed_at)})
                </span>
            {/if}
            {#if st}
                <span
                    class="ui-dot align-middle{st.level === 'error' ||
                    st.level === 'removed'
                        ? ' is-danger'
                        : ''}"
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
                    data-tip={window.t("index.locked")}
                    onmouseenter={(e) =>
                        window.showTooltip(e, window.t("index.locked"))}
                    onmouseleave={() => window.hideTooltip()}
                >
                    <img
                        src="/assets/svg/lock.svg"
                        alt={window.t("index.locked")}
                        class="w-5 h-5"
                        draggable="false"
                    />
                </span>
            {:else if canConfirm}
                <button
                    type="button"
                    onclick={() => onConfirm(app.app_id)}
                    class="border-0 bg-transparent p-0 cursor-pointer w-7 h-7 shrink-0 inline-flex items-center justify-center"
                    data-tip={window.t("software.confirmVersionTip")}
                    onmouseenter={(e) =>
                        window.showTooltip(
                            e,
                            window.t("software.confirmVersionTip")
                        )}
                    onmouseleave={() => window.hideTooltip()}
                >
                    {@html window.iconYes(
                        window.t("software.confirmVersion"),
                        "w-5 h-5"
                    )}
                </button>
            {/if}
        </span>
        <button
            type="button"
            onclick={() => onEdit(app.app_id)}
            class="border-0 bg-transparent p-0 cursor-pointer w-7 h-7 shrink-0 inline-flex items-center justify-center"
            data-tip={window.t("index.edit")}
            onmouseenter={(e) => window.showTooltip(e, window.t("index.edit"))}
            onmouseleave={() => window.hideTooltip()}
        >
            {@html window.iconImg("edit", window.t("index.edit"), "w-5 h-5")}
        </button>
        <button
            type="button"
            onclick={() =>
                onOpenLinks(
                    app.app_id,
                    app.official_website || "",
                    app.name || app.app_id,
                    app.workspace_id,
                    app.tracker_id
                )}
            class="cursor-pointer hover:opacity-80 transition-opacity border-0 bg-transparent p-0 w-7 h-7 shrink-0 inline-flex items-center justify-center"
            data-tip={window.t("software.linksTip")}
            onmouseenter={(e) =>
                window.showTooltip(e, window.t("software.linksTip"))}
            onmouseleave={() => window.hideTooltip()}
        >
            {@html window.iconImg(
                "link",
                window.t("software.linksTip"),
                "w-5 h-5"
            )}
        </button>
        <button
            type="button"
            onclick={() => onRefresh(app.app_id)}
            class="border-0 bg-transparent p-0 cursor-pointer w-7 h-7 shrink-0 inline-flex items-center justify-center"
            data-tip={window.t("software.refreshTip")}
            onmouseenter={(e) =>
                window.showTooltip(e, window.t("software.refreshTip"))}
            onmouseleave={() => window.hideTooltip()}
        >
            {@html window.iconImg(
                "refresh",
                window.t("software.refreshTip"),
                "w-5 h-5"
            )}
        </button>
    </span>
</div>
