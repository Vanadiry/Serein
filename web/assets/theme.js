// 主题初始化：固定默认配色，深浅色跟随系统
(function () {
  var DEFAULT_COLOR = "teal";
  var media = window.matchMedia("(prefers-color-scheme: light)");
  function applyTheme() {
    document.documentElement.classList.toggle("light", media.matches);
  }
  applyTheme();
  document.documentElement.dataset.themeColor = DEFAULT_COLOR;
  media.addEventListener("change", applyTheme);
})();
