<script>
    import PlatformIcon from "../lib/PlatformIcon.svelte";

    let { app, checked } = $props();

    let checkedAny = $derived(
        !!(
            checked &&
            Object.values(checked.platforms || {}).some(
                (p) => !p.error && p.latest_version
            )
        )
    );

    let groups = $derived.by(function () {
        if (!checked || !checked.platforms) return [];
        var sortedOS = Object.keys(checked.platforms).sort(window.cmpPlatform);
        var map = {};
        var order = [];
        sortedOS.forEach(function (os) {
            var p = checked.platforms[os];
            var ok = !p.error && !!p.latest_version;
            var cur = ok
                ? p.current_version || ""
                : p.current_version ||
                  (app.current_version && app.current_version[os]) ||
                  "";
            var lat = ok ? p.latest_version : "";
            var status = ok ? p.version_status || "unknown" : "";
            var key = (ok ? "ok|" : "raw|") + status + "|" + cur + "|" + lat;
            if (!map[key]) {
                map[key] = {
                    ok: ok,
                    status: status,
                    current: cur,
                    latest: lat,
                    oses: []
                };
                order.push(key);
            }
            map[key].oses.push(os);
        });
        return order.map(function (k) {
            return map[k];
        });
    });

    let currentGroups = $derived.by(function () {
        var map = {};
        var order = [];
        Object.keys(app.current_version || {})
            .sort(window.cmpPlatform)
            .forEach(function (os) {
                var v = (app.current_version || {})[os] || "-";
                if (!map[v]) {
                    map[v] = { value: v, oses: [] };
                    order.push(v);
                }
                map[v].oses.push(os);
            });
        return order.map(function (v) {
            return map[v];
        });
    });
</script>

{#if app.rule_missing}
    <span class="text-yellow-500 text-sm">
        {window.t("version.ruleMissing")}
    </span>
{:else if checkedAny}
    <span class="select-text text-sm text-sub inline-flex items-center gap-1">
        {#each groups as g, gi (gi)}
            {#if gi > 0}&nbsp;&nbsp;{/if}
            <span class="opacity-50">
                <span class="inline-flex gap-px">
                    {#each g.oses as os (os)}
                        <PlatformIcon {os} cls="w-5 h-5" />
                    {/each}
                </span>
            </span>
            {#if !g.ok}
                <span class="text-sub">{g.current || "-"}</span>
            {:else if g.status === "update"}
                <span class="text-warning">{g.current || "-"}</span>
                <span class="text-sub font-ui">→</span>
                <span class="text-success">{g.latest}</span>
            {:else if g.status === "older"}
                <span class="text-success">{g.current || "-"}</span>
                <span class="text-sub font-ui">→</span>
                <span class="text-danger">{g.latest}</span>
            {:else if g.status === "same"}
                <span class="text-success">{g.current || g.latest}</span>
            {:else}
                <span class="text-sub">{g.current || g.latest || "-"}</span>
            {/if}
        {/each}
    </span>
{:else}
    <span class="select-text text-sm text-sub inline-flex items-center gap-1">
        {#if currentGroups.length === 0}
            {window.t("common.notRecorded")}
        {:else}
            {#each currentGroups as g, gi (gi)}
                {#if gi > 0}&nbsp;&nbsp;{/if}
                <span class="opacity-50">
                    <span class="inline-flex gap-px">
                        {#each g.oses as os (os)}
                            <PlatformIcon {os} cls="w-5 h-5" />
                        {/each}
                    </span>
                </span>
                {g.value}
            {/each}
        {/if}
    </span>
{/if}
