export function cleanGitHubError(msg) {
    var m = msg.match(/"message"\s*:\s*"([^"]+)"/);
    if (m) msg = m[1];
    var idx = msg.indexOf("(But here's the good news");
    if (idx >= 0) msg = msg.substring(0, idx).trim();
    return msg;
}

export function formatCheckErrors(errs) {
    if (!Array.isArray(errs)) return [];
    var out = [];
    errs.forEach(function (e) {
        var rawMsg = cleanGitHubError(String(e.message || ""));
        if (
            rawMsg.indexOf("私网地址") !== -1 &&
            rawMsg.indexOf("已拦截") !== -1
        ) {
            window._hasPrivateBlocked = true;
        }
        var lowerMsg = rawMsg.toLowerCase();
        if (
            lowerMsg.indexOf("reset by peer") !== -1 ||
            lowerMsg.indexOf("connection reset") !== -1 ||
            lowerMsg.indexOf("broken pipe") !== -1 ||
            lowerMsg.indexOf("unexpected eof") !== -1 ||
            lowerMsg.indexOf("i/o timeout") !== -1 ||
            lowerMsg.indexOf("tls handshake timeout") !== -1 ||
            lowerMsg.indexOf("client.timeout") !== -1 ||
            lowerMsg.indexOf("no such host") !== -1
        ) {
            window._hasNetworkError = true;
        }
        var msg = window.escapeHtml(rawMsg);
        if (/^HTTP 403/.test(msg)) {
            var challengePatterns = [
                "challenges.cloudflare.com",
                "_cf_chl_opt",
                "cf_chl",
                "turnstile",
                "captcha",
                "recaptcha",
                "hcaptcha",
                "/cdn-cgi/challenge-platform",
                "akamai",
                "challenge-platform",
                "distil",
                "perimeterx",
                "datadome",
                "imperva",
                "incapsula",
                "sucuri",
                "Just a moment",
                "Checking your browser"
            ];
            var isChallenge = false;
            for (var ci = 0; ci < challengePatterns.length; ci++) {
                if (msg.indexOf(challengePatterns[ci]) !== -1) {
                    isChallenge = true;
                    break;
                }
            }
            if (isChallenge) {
                window._hasChallenge = true;
                msg = "HTTP 403 (Challenge)";
            } else {
                msg = "HTTP 403";
            }
        }
        var label =
            '<span class="text-warn">' +
            window.escapeHtml(e.name || e.app_id || "") +
            "</span>";
        if (e.os) {
            label +=
                ' <span class="text-white" style="opacity:.85">[' +
                window.escapeHtml(e.os) +
                "]</span>";
        }
        out.push({
            tracker: e.tracker || "",
            text: label + ": " + msg,
            raw: String(e.message || "")
        });
    });
    return out;
}

export function showCheckDone(cancelled, errs, overflow, empty, lost) {
    if (lost) {
        window._makeToast(
            "错误",
            "进度连接中断，检查可能仍在后台继续",
            "bg-err",
            "bg-err/80",
            0
        );
        return;
    }
    if (empty) {
        window.showLoading("检查更新", "").done("没有可检查的内容");
        return;
    }
    var items = formatCheckErrors(errs);
    var title = cancelled ? "检查已终止" : "检查完成";
    if (!items.length) {
        window
            .showLoading(title, "")
            .done(
                cancelled ? "已终止，未发现问题" : "检查完成",
                cancelled ? "warn" : "ok"
            );
        return;
    }
    var hasRateLimit = items.some(function (e) {
        return e.raw.indexOf("API rate limit exceeded") >= 0;
    });
    var hasAbuse = items.some(function (e) {
        return e.raw.indexOf("abuse detection") >= 0;
    });
    var tips = [];
    if (hasRateLimit)
        tips.push(
            "你似乎达到了 GitHub 请求速率限制，查看 Serein 文档获取更多信息。"
        );
    if (hasAbuse)
        tips.push(
            "你似乎在短时间大量请求 GitHub API 导致被暂时封禁。请降低并发，不要频繁操作，稍等片刻再继续尝试。"
        );
    if (window._hasChallenge) tips.push("似乎触发了人机验证，请尝试手动访问页面。");
    window._hasChallenge = false;
    if (window._hasPrivateBlocked)
        tips.push(
            "部分请求因解析到私网地址被拦截。若确认当前网络环境安全，可将配置中 allow_private 设置为 true 放行私网与保留地址。"
        );
    window._hasPrivateBlocked = false;
    if (window._hasNetworkError)
        tips.push(
            "部分请求出现连接被重置、超时或 DNS 解析失败，可能是网络环境或代理问题。"
        );
    window._hasNetworkError = false;

    var heading = function (title, count) {
        return (
            '<div class="check-error-heading">' +
            title +
            (count
                ? '<span class="check-error-count">' + count + "</span>"
                : "") +
            "</div>"
        );
    };
    var lines = function (arr) {
        return arr
            .map(function (line) {
                return '<div class="check-error-line">' + line + "</div>";
            })
            .join("");
    };
    var body = "";
    if (tips.length) {
        body +=
            '<div class="check-error-section">' +
            heading("提示") +
            lines(tips) +
            "</div>";
    }
    if (cancelled) {
        body +=
            '<div class="check-error-section">' +
            lines(["以下是已检查完的部分发现的问题："]) +
            "</div>";
    }
    var groups = [];
    var byName = {};
    items.forEach(function (it) {
        var key = it.tracker || "";
        if (!byName[key]) {
            byName[key] = { name: key, lines: [] };
            groups.push(byName[key]);
        }
        byName[key].lines.push(it.text);
    });
    groups.forEach(function (g) {
        body +=
            '<div class="check-error-section">' +
            (g.name
                ? heading(window.escapeHtml(g.name), g.lines.length + " 条")
                : "") +
            lines(g.lines) +
            "</div>";
    });
    window._makeToast(
        items.length + " 个错误",
        body,
        "bg-err",
        "toast-error-body",
        0
    );
}
