export function versionStatusOf(checked) {
    if (!checked) return "";
    var platforms = Object.values(checked.platforms || {});
    if (platforms.some((p) => p.version_status === "update")) return "update";
    if (platforms.some((p) => p.version_status === "older")) return "older";
    return "";
}

// 可行动更新：锁定应用仍展示版本变化，但不再算作需要处理的更新
export function isActionableUpdate(app, checked) {
    return !!app && !app.locked && versionStatusOf(checked) === "update";
}

// 可确认版本变化：更新和较旧版本都允许手动确认（锁定后禁止）
export function canConfirmUpdate(app, checked) {
    if (!app || app.locked) return false;
    var status = versionStatusOf(checked);
    return status === "update" || status === "older";
}

// 行高亮状态：锁定应用不参与更新/较旧高亮
export function highlightStatusOf(app, checked) {
    if (app && app.locked) return "";
    return versionStatusOf(checked);
}
