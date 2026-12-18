export function formatRelativeTime(ts) {
    if (!ts) return "";
    var diff = Math.floor(Date.now() / 1000) - parseInt(ts);
    if (diff < 0) return "";
    if (diff < 180) return "刚刚";
    if (diff > 172800) return Math.floor(diff / 86400) + "天前";
    if (diff > 28800) return Math.floor(diff / 3600) + "小时前";
    return Math.max(1, Math.floor(diff / 60)) + "分钟前";
}

export function formatUTCTime(ts) {
    if (!ts) return "";
    var d = new Date(parseInt(ts) * 1000);
    return (
        d
            .toISOString()
            .replace("T", " ")
            .replace(/\.\d+Z/, "") + " UTC"
    );
}
