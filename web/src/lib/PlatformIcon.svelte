<script>
    let { os, cls = "w-5 h-5" } = $props();

    const ICON_MAP = {
        macos: "apple",
        windows: "windows",
        linux: "linux",
        ios: "ios",
        android: "android",
        extra: "extra",
        firmware: "firmware",
        font: "font",
        key: "key",
        code: "code",
        release: "release",
        msvsix: "plugin",
        openvsx: "plugin"
    };

    let icon = $derived(ICON_MAP[os]);
    let label = $derived(window.platformLabel(os));
    let fallback = $derived(
        String(os || "")
            .slice(0, 2)
            .toUpperCase()
    );
</script>

<span class="icon-bg icon-bg-tight inline-flex">
    {#if icon}
        <img
            src={window.wb.iconSrc(icon, "svg/" + icon + ".svg")}
            class="{cls} inline-block"
            alt={label}
            draggable="false"
        />
    {:else}
        <span
            class="{cls} text-xs text-sub font-semibold inline-flex items-center justify-center"
        >
            {fallback}
        </span>
    {/if}
</span>
