<script>
    import { onMount } from "svelte";

    const PREF_DEFS = [
        {
            key: "theme",
            label: "界面主题",
            section: "外观",
            choices: [
                { k: "auto", l: "同步系统" },
                { k: "dark", l: "深色" },
                { k: "light", l: "浅色" }
            ]
        },
        {
            key: "highlight_updates",
            label: "高亮未确认更新",
            section: "外观",
            choices: [
                { k: "true", l: "开启" },
                { k: "false", l: "关闭" }
            ]
        }
    ];

    const PREF_SECTIONS = [];
    for (const d of PREF_DEFS) {
        var sec = PREF_SECTIONS.find(function (s) {
            return s.title === d.section;
        });
        if (!sec) {
            sec = { title: d.section, items: [] };
            PREF_SECTIONS.push(sec);
        }
        sec.items.push(d);
    }

    const CONFIG_SECTIONS = [
        { title: "服务器", keys: ["监听地址", "拉取并发"] },
        {
            title: "下载",
            keys: ["下载器", "aria2 端点", "aria2 密钥", "命令参数"]
        },
        { title: "Tracker", keys: ["默认平台"] },
        { title: "规则和配置", keys: ["规则源", "动态配置", "代理"] }
    ];

    let prefs = $state({ theme: "auto", highlight_updates: "true" });
    let config = $state({});
    let about = $state(null);
    let saving = $state(false);

    function onPrefChange(key, value) {
        prefs[key] = value;
        if (key === "theme") window.setThemePreference(value);
    }

    async function loadSettings() {
        var data;
        try {
            data = await window.api("/api/settings");
        } catch (e) {
            window.showRequestError(e);
            return;
        }
        if (!data) return;
        prefs = data.prefs || { theme: "auto", highlight_updates: "true" };
        if (prefs.theme) window.setThemePreference(prefs.theme);
        config = data.config || {};
    }

    async function loadAbout() {
        try {
            about = await window.api("/api/info");
        } catch (e) {}
    }

    async function saveSettings() {
        if (saving) return;
        saving = true;
        var updates = {};
        for (const d of PREF_DEFS) {
            updates[d.key] = prefs[d.key] !== undefined ? prefs[d.key] : "";
        }
        try {
            var res = await window.apiPost("/api/settings", updates);
            if (!res) return;
            if (res.error) {
                window._makeToast(
                    "错误",
                    window.escapeHtml(res.error),
                    "bg-err",
                    "bg-err/80",
                    0
                );
                return;
            }
            await loadSettings();
        } catch (e) {
            window.showRequestError(e);
        } finally {
            saving = false;
        }
    }

    function isMultiline(k) {
        return k === "规则源" || k === "动态配置";
    }

    onMount(function () {
        window.renderTopbar("设置");
        loadSettings();
        loadAbout();
    });
</script>

{#snippet sectionTitle(title)}
    <div class="flex items-center gap-2 mt-6 mb-3 first:mt-0">
        <span class="w-[3px] h-[18px] bg-accent rounded-chip"></span>
        <span class="font-bold text-sm">{title}</span>
    </div>
{/snippet}

<div class="flex-1 min-w-0">
    <div class="flex flex-col lg:flex-row gap-8">
        <div class="flex-1 min-w-0">
            <h2 class="text-lg font-bold text-text mb-1">前端设置</h2>
            <p class="text-xs text-sub mb-4">修改后即时生效，无需重启</p>
            {#each PREF_SECTIONS as sec (sec.title)}
                {@render sectionTitle(sec.title)}
                {#each sec.items as d (d.key)}
                    <div
                        class="flex items-center gap-3 py-1.5 px-2 -mx-2 rounded-control transition-colors duration-200 hover:bg-active"
                    >
                        <div class="flex-1 min-w-0">
                            <div class="text-sm text-text truncate">
                                {d.label}
                            </div>
                            <div class="text-[11px] text-sub truncate mt-0.5">
                                {d.key}
                            </div>
                        </div>
                        {#if d.choices}
                            <select
                                id={"f-" + d.key}
                                bind:value={prefs[d.key]}
                                onchange={(e) =>
                                    onPrefChange(d.key, e.currentTarget.value)}
                                class="input w-[140px] shrink-0 cursor-pointer"
                            >
                                {#each d.choices as c (c.k)}
                                    <option value={c.k}>{c.l}</option>
                                {/each}
                            </select>
                        {:else}
                            <input
                                id={"f-" + d.key}
                                bind:value={prefs[d.key]}
                                class="input w-[200px] shrink-0"
                            />
                        {/if}
                    </div>
                {/each}
            {/each}
            <button
                onclick={saveSettings}
                disabled={saving}
                class="w-full mt-6 px-4 py-2.5 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer border-0 hover:opacity-90 transition-all active:scale-[0.98] disabled:opacity-50 disabled:cursor-default"
            >
                保存设置
            </button>
        </div>

        <div class="hidden lg:block w-px bg-bord-light shrink-0"></div>

        <div class="flex-1 min-w-0 hidden lg:block">
            <div class="sticky top-6">
                <h2 class="text-lg font-bold text-text mb-1">后端参数</h2>
                <p class="text-xs text-sub mb-4">
                    修改需编辑 config.toml 并重启应用
                </p>
                {#each CONFIG_SECTIONS as sec (sec.title)}
                    {@render sectionTitle(sec.title)}
                    {#each sec.keys as k (k)}
                        {#if Object.prototype.hasOwnProperty.call(config, k)}
                            <div
                                class="flex items-start gap-3 py-1.5 px-2 -mx-2 rounded-control transition-colors duration-200 hover:bg-active"
                            >
                                <div class="flex-1 min-w-0">
                                    <div class="text-sm text-text truncate">
                                        {k}
                                    </div>
                                </div>
                                <div
                                    class="text-sm text-sub shrink-0 text-right max-w-[60%] break-all"
                                >
                                    {#if config[k]}
                                        {#if isMultiline(k)}
                                            {#each String(config[k]).split("\n") as line, i}
                                                {#if i > 0}<br />{/if}{line}
                                            {/each}
                                        {:else}
                                            {@html window.formatArrowHtml(
                                                config[k]
                                            )}
                                        {/if}
                                    {:else}
                                        <span class="italic text-sub">
                                            未设置
                                        </span>
                                    {/if}
                                </div>
                            </div>
                        {/if}
                    {/each}
                {/each}
            </div>
        </div>
    </div>

    <div id="about" class="mt-10 border-t border-bord pt-6 text-center">
        {#if about}
            <div class="text-sm text-text">{about.name || "Serein"}</div>
            <div
                class="text-xs text-sub mt-1 flex items-center justify-center gap-1 flex-wrap"
            >
                {#if about.version}<span>版本：{about.version}</span>{/if}
                <span class="opacity-50">｜</span>
                {#if about.license}<span>许可证：{about.license}</span>{/if}
                <span class="opacity-50">｜</span>
                <button
                    type="button"
                    onclick={() => window.openExternalUrl(about.repository)}
                    class="text-accent hover:underline cursor-pointer border-0 bg-transparent p-0 text-xs"
                >
                    项目仓库
                </button>
                <span class="opacity-50">｜</span>
                <button
                    type="button"
                    onclick={() => window.openLicensesModal()}
                    class="text-accent hover:underline cursor-pointer border-0 bg-transparent p-0 text-xs"
                >
                    第三方许可
                </button>
            </div>
            {#if about.copyright}
                <div class="text-xs text-sub mt-1">{about.copyright}</div>
            {/if}
        {/if}
    </div>
</div>
