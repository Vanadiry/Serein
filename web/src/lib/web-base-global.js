import * as wb from "@vanadiry/web-base";

wb.configure({
  locale: window.SEREIN_LOCALE || document.documentElement.lang || "zh-CN",
  localeBase: "/locales",
  assetsBase: "/assets",
  icons: {
    close: "svg/close.svg"
  },
  theme: {
    storageKey: "theme",
    colorStorageKey: "theme_color",
    defaultMode: "auto",
    defaultColor: "teal",
    colors: ["teal", "pink", "miku"]
  },
  t(key) {
    return key;
  },
  openUrl(url) {
    if (window.openUrl) window.openUrl(url);
    else window.open(url, "_blank", "noopener");
  }
});

wb.initTheme();

var prefs = window.SEREIN_PREFS || {};
wb.setThemePreference(prefs.theme || "auto", false);
wb.setThemeColorPreference(prefs.theme_color || "teal", false);

window.wb = wb;
window.showModal = wb.showModal;
window.createModal = wb.createModal;
window.closeModal = wb.closeModal;
window.confirmDialog = wb.confirmDialog;
window.confirmAction = wb.confirmAction;
window.modalFocusables = wb.modalFocusables;
window.modalHeader = wb.modalHeader;
window.modalBody = wb.modalBody;
window.modalFooter = wb.modalFooter;
window.modalDivider = wb.modalDivider;
window.modalCloseButton = wb.modalCloseButton;
window.copyToClipboard = wb.copyToClipboard;
window.copyButton = wb.copyButton;
window.highlightLink = wb.highlightLink;
window.highlightLinkHost = wb.highlightLinkHost;
window.modalLinkRow = wb.modalLinkRow;
window.externalUrlModal = wb.externalUrlModal;
window.openExternalUrl = wb.openExternalUrl;
window.loadLicenses = wb.loadLicenses;
window.clearLicensesCache = wb.clearLicensesCache;
window.openLicensesModal = wb.openLicensesModal;
window.createToast = wb.createToast;
window.showError = wb.showError;
window.showWarn = wb.showWarn;
window.showInfo = wb.showInfo;
window.showSuccess = wb.showSuccess;
window.showLoading = wb.showLoading;
window.createProgressPanel = wb.createProgressPanel;
window.showTooltip = wb.showTooltip;
window.hideTooltip = wb.hideTooltip;
window.pinTooltip = wb.pinTooltip;
window.closeTooltip = wb.closeTooltip;
window.isTooltipPinned = wb.isTooltipPinned;
window.tooltipTitle = wb.tooltipTitle;
window.tooltipSubtitle = wb.tooltipSubtitle;
window.tooltipHeader = wb.tooltipHeader;
window.tooltipBody = wb.tooltipBody;
window.tooltipDivider = wb.tooltipDivider;
window.tooltipLinkRow = wb.tooltipLinkRow;
