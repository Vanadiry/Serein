// 主题初始化：读取后端注入的偏好，避免首屏闪烁
(function () {
    var THEME_COLORS = ["teal", "pink", "miku"];
    function applyBySystem() {
        return window.matchMedia("(prefers-color-scheme: light)").matches;
    }
    function setTheme(theme) {
        var isLight =
            theme === "light" || (theme !== "dark" && applyBySystem());
        document.documentElement.classList.toggle("light", isLight);
    }
    function setThemeColor(color) {
        var next =
            THEME_COLORS.indexOf(color) >= 0 ? color : THEME_COLORS[0];
        document.documentElement.dataset.themeColor = next;
    }
    function getThemePreference() {
        return (window.SEREIN_PREFS && window.SEREIN_PREFS.theme) || "auto";
    }
    function getThemeColorPreference() {
        return (
            (window.SEREIN_PREFS && window.SEREIN_PREFS.theme_color) || "teal"
        );
    }
    setTheme(getThemePreference());
    setThemeColor(getThemeColorPreference());
    window
        .matchMedia("(prefers-color-scheme: light)")
        .addEventListener("change", function () {
            if (getThemePreference() === "auto") setTheme("auto");
        });
    window.setThemePreference = function (theme) {
        window.SEREIN_PREFS = window.SEREIN_PREFS || {};
        window.SEREIN_PREFS.theme = theme;
        setTheme(theme);
    };
    window.getThemePreference = getThemePreference;
    window.setThemeColorPreference = function (color) {
        window.SEREIN_PREFS = window.SEREIN_PREFS || {};
        window.SEREIN_PREFS.theme_color = color;
        setThemeColor(color);
    };
    window.getThemeColorPreference = function () {
        return document.documentElement.dataset.themeColor || "teal";
    };
})();
