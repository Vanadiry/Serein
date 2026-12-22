<script>
    import { onMount } from "svelte";

    let languages = $state([
        { code: "zh-CN", name: "简体中文" },
        { code: "en-US", name: "English" }
    ]);

    let prefSections = $derived.by(function () {
        const defs = [
            {
                key: "theme",
                label: window.t("settings.theme"),
                section: window.t("settings.appearance"),
                choices: [
                    { k: "auto", l: window.t("settings.themeAuto") },
                    { k: "dark", l: window.t("settings.themeDark") },
                    { k: "light", l: window.t("settings.themeLight") }
                ]
            },
            {
                key: "theme_color",
                label: window.t("settings.themeColor"),
                section: window.t("settings.appearance"),
                choices: [
                    { k: "teal", l: window.t("settings.themeColorTeal") },
                    { k: "pink", l: window.t("settings.themeColorPink") },
                    { k: "miku", l: window.t("settings.themeColorMiku") }
                ]
            },
            {
                key: "language",
                label: window.t("settings.language"),
                section: window.t("settings.appearance"),
                choices: [
                    { k: "auto", l: window.t("settings.languageAuto") }
                ].concat(
                    (languages || []).map(function (lang) {
                        return { k: lang.code, l: lang.name };
                    })
                )
            },
            {
                key: "highlight_updates",
                label: window.t("settings.highlightUpdates"),
                section: window.t("settings.appearance"),
                choices: [
                    { k: "true", l: window.t("settings.on") },
                    { k: "false", l: window.t("settings.off") }
                ]
            }
        ];
        const sections = [];
        for (const d of defs) {
            var sec = sections.find(function (item) {
                return item.title === d.section;
            });
            if (!sec) {
                sec = { title: d.section, items: [] };
                sections.push(sec);
            }
            sec.items.push(d);
        }
        return sections;
    });

    let configSections = $derived([
        {
            title: window.t("settings.server"),
            keys: ["listen_address", "fetch_concurrency"]
        },
        {
            title: window.t("settings.download"),
            keys: [
                "downloader",
                "aria2_endpoint",
                "aria2_secret",
                "command_args"
            ]
        },
        { title: window.t("settings.tracker"), keys: ["default_platforms"] },
        {
            title: window.t("settings.rulesAndConfig"),
            keys: ["rule_sources", "profile_sources", "proxy"]
        }
    ]);

    let prefs = $state({
        theme: "auto",
        theme_color: "teal",
        highlight_updates: "true",
        language: "auto"
    });
    let config = $state({});
    let about = $state(null);
    let saving = $state(false);

    function prefKeys() {
        var keys = [];
        prefSections.forEach(function (sec) {
            sec.items.forEach(function (d) {
                keys.push(d.key);
            });
        });
        return keys;
    }

    function onPrefChange(key, value) {
        prefs[key] = value;
        if (key === "theme") window.setThemePreference(value);
        if (key === "theme_color") window.setThemeColorPreference(value);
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
        prefs = data.prefs || {
            theme: "auto",
            theme_color: "teal",
            highlight_updates: "true",
            language: "auto"
        };
        if (!prefs.theme_color) prefs.theme_color = "teal";
        if (prefs.theme) window.setThemePreference(prefs.theme);
        window.setThemeColorPreference(prefs.theme_color);
        if (Array.isArray(data.languages) && data.languages.length) {
            languages = data.languages;
        }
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
        var oldLanguage = prefs.language || "auto";
        var updates = {};
        prefKeys().forEach(function (key) {
            updates[key] = prefs[key] !== undefined ? prefs[key] : "";
        });
        try {
            var res = await window.apiPost("/api/settings", updates);
            if (!res) return;
            if (res.error) {
                window._makeToast(
                    window.t("common.error"),
                    window.escapeHtml(res.error),
                    "bg-err",
                    "bg-err/80",
                    0
                );
                return;
            }
            await loadSettings();
            if ((prefs.language || "auto") !== oldLanguage) {
                window.location.reload();
            }
        } catch (e) {
            window.showRequestError(e);
        } finally {
            saving = false;
        }
    }

    function isMultiline(k) {
        return k === "rule_sources" || k === "profile_sources";
    }

    onMount(function () {
        window.renderTopbar("设置");
        loadSettings();
        loadAbout();
    });
</script>

{#snippet sectionTitle(title)}
    <div class="wb-section-title mt-6 mb-3 first:mt-0">
        <span class="wb-section-bar" aria-hidden="true"></span>
        <span class="wb-section-title-label text-sm">{title}</span>
    </div>
{/snippet}

<div class="flex-1 min-w-0">
    <div class="flex flex-col min-[800px]:flex-row gap-8">
        <div class="flex-1 min-w-0">
            <h2 class="text-lg font-bold text-text mb-1">
                {window.t("settings.frontendSettings")}
            </h2>
            <p class="text-xs text-sub mb-4">
                {window.t("settings.immediateEffect")}
            </p>
            {#each prefSections as sec (sec.title)}
                {@render sectionTitle(sec.title)}
                <div class="wb-kv-list">
                    {#each sec.items as d (d.key)}
                        <div class="wb-kv-row focus-within:bg-active">
                            <div class="wb-kv-key">
                                <div class="wb-kv-label" title={d.label}>
                                    {d.label}
                                </div>
                                <div class="wb-kv-sub" title={d.key}>
                                    {d.key}
                                </div>
                            </div>
                            {#if d.choices}
                                <span class="wb-select w-full min-w-0">
                                    <select
                                        id={"f-" + d.key}
                                        value={prefs[d.key] !== undefined
                                            ? prefs[d.key]
                                            : ""}
                                        onchange={(e) =>
                                            onPrefChange(
                                                d.key,
                                                e.currentTarget.value
                                            )}
                                    >
                                        {#each d.choices as c (c.k)}
                                            <option value={c.k}>
                                                {c.l}
                                            </option>
                                        {/each}
                                    </select>
                                </span>
                            {:else}
                                <input
                                    id={"f-" + d.key}
                                    value={prefs[d.key] !== undefined
                                        ? prefs[d.key]
                                        : ""}
                                    oninput={(e) =>
                                        onPrefChange(
                                            d.key,
                                            e.currentTarget.value
                                        )}
                                    class="wb-input w-full min-w-0"
                                />
                            {/if}
                        </div>
                    {/each}
                </div>
            {/each}
            <button
                type="button"
                onclick={saveSettings}
                disabled={saving}
                class="wb-btn wb-btn-primary mt-6"
                style="--wb-btn-width:100%"
            >
                {window.t("settings.save")}
            </button>
        </div>

        <div class="hidden min-[800px]:block w-px bg-bord-light shrink-0"></div>

        <div
            class="flex-1 min-w-0 border-t border-bord-light pt-8 min-[800px]:border-0 min-[800px]:pt-0"
        >
            <div class="sticky top-6">
                <h2 class="text-lg font-bold text-text mb-1">
                    {window.t("settings.backendParams")}
                </h2>
                <p class="text-xs text-sub mb-4">
                    {window.t("settings.configRestartHint")}
                </p>
                {#each configSections as sec (sec.title)}
                    {@render sectionTitle(sec.title)}
                    <div class="wb-kv-list">
                        {#each sec.keys as k (k)}
                            {#if Object.prototype.hasOwnProperty.call(config, k)}
                                <div class="wb-kv-row" tabindex="0">
                                    <div class="wb-kv-key">
                                        <div
                                            class="wb-kv-label"
                                            title={window.t("config." + k)}
                                        >
                                            {window.t("config." + k)}
                                        </div>
                                        <div class="wb-kv-sub" title={k}>
                                            {k}
                                        </div>
                                    </div>
                                    <div
                                        class="wb-kv-value{isMultiline(k)
                                            ? ' settings-kv-multiline'
                                            : ''}"
                                        title={config[k]
                                            ? String(config[k])
                                            : window.t("settings.notSet")}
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
                                            <span class="wb-kv-empty">
                                                {window.t("settings.notSet")}
                                            </span>
                                        {/if}
                                    </div>
                                </div>
                            {/if}
                        {/each}
                    </div>
                {/each}
            </div>
        </div>
    </div>

    <div id="about" class="scroll-mt-20">
        {#if about}
            <footer class="wb-footer">
                <div class="wb-footer-title">
                    {about.name || "Serein"}
                </div>
                <div class="wb-footer-row">
                    {#if about.version}
                        <span class="wb-footer-text">
                            {window.t("settings.version", {
                                version: about.version
                            })}
                        </span>
                        <span class="wb-footer-separator" aria-hidden="true"
                        ></span>
                    {/if}
                    {#if about.license}
                        <span class="wb-footer-text">
                            {window.t("settings.license", {
                                license: about.license
                            })}
                        </span>
                        <span class="wb-footer-separator" aria-hidden="true"
                        ></span>
                    {/if}
                    {#if about.repository}
                        <a
                            href={about.repository}
                            onclick={(e) => {
                                e.preventDefault();
                                window.openExternalUrl(about.repository);
                            }}
                            class="wb-footer-link"
                        >
                            {window.t("settings.repository")}
                        </a>
                        <span class="wb-footer-separator" aria-hidden="true"
                        ></span>
                    {/if}
                    <button
                        type="button"
                        onclick={() => window.openLicensesModal()}
                        class="wb-footer-link"
                    >
                        {window.t("settings.thirdPartyLicenses")}
                    </button>
                </div>
                {#if about.copyright}
                    <div class="wb-footer-text">{about.copyright}</div>
                {/if}
            </footer>
        {/if}
    </div>
</div>
