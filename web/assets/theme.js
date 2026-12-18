// 主题初始化：读取后端注入的偏好，避免首屏闪烁
(function () {
    function applyBySystem() {
        return window.matchMedia("(prefers-color-scheme: light)").matches;
    }
    function setTheme(theme) {
        var isLight =
            theme === "light" || (theme !== "dark" && applyBySystem());
        document.documentElement.classList.toggle("light", isLight);
    }
    function getThemePreference() {
        return (window.SEREIN_PREFS && window.SEREIN_PREFS.theme) || "auto";
    }
    setTheme(getThemePreference());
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
})();
