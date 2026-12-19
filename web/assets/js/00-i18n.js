// 多语言加载与文案替换
var I18N_LOCALE = "zh-CN";
var I18N_MESSAGES = {};

function flattenI18n(raw, prefix, out) {
    Object.keys(raw || {}).forEach(function (key) {
        if (key.charAt(0) === "_") return;
        var value = raw[key];
        var full = prefix ? prefix + "." + key : key;
        if (value && typeof value === "object" && !Array.isArray(value)) {
            flattenI18n(value, full, out);
        } else if (typeof value === "string") {
            out[full] = value;
        }
    });
}

function t(key, params) {
    var text = I18N_MESSAGES[key];
    if (text === undefined) return key;
    if (params) {
        text = text.replace(/\{(\w+)\}/g, function (match, name) {
            return Object.prototype.hasOwnProperty.call(params, name)
                ? String(params[name])
                : match;
        });
    }
    return text;
}
window.t = t;

function fetchLocaleFile(code) {
    return fetch("/locales/" + encodeURIComponent(code) + ".json").then(
        function (res) {
            if (!res.ok) throw new Error("locale " + code + ": " + res.status);
            return res.json();
        }
    );
}

window.i18nReady = (function () {
    var requested = window.SEREIN_LOCALE || "zh-CN";
    var loaded = requested;
    return fetchLocaleFile(requested)
        .catch(function () {
            loaded = "zh-CN";
            return fetchLocaleFile("zh-CN");
        })
        .then(function (data) {
            I18N_LOCALE = loaded;
            I18N_MESSAGES = {};
            flattenI18n(data, "", I18N_MESSAGES);
            document.documentElement.lang = loaded;
        })
        .catch(function () {
            I18N_LOCALE = loaded;
            I18N_MESSAGES = {};
        });
})();
