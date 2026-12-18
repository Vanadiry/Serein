export function versionStatusOf(checked) {
    if (!checked) return "";
    var platforms = Object.values(checked.platforms || {});
    if (platforms.some((p) => p.version_status === "update")) return "update";
    if (platforms.some((p) => p.version_status === "older")) return "older";
    return "";
}
