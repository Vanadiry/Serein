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
        var lowerMsg = rawMsg.toLowerCase();
        if (
            (rawMsg.indexOf("私网地址") !== -1 &&
                rawMsg.indexOf("已拦截") !== -1) ||
            (lowerMsg.indexOf("private address") !== -1 &&
                lowerMsg.indexOf("blocked") !== -1)
        ) {
            window._hasPrivateBlocked = true;
        }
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
            window.t("check.lostTitle"),
            window.t("check.lostBody"),
            "bg-err",
            "bg-err/80",
            0
        );
        return;
    }
    if (empty) {
        window
            .showLoading(window.t("check.dialogTitle"), "")
            .done(window.t("check.emptyBody"));
        return;
    }
    var items = formatCheckErrors(errs);
    var title = cancelled
        ? window.t("check.cancelledTitle")
        : window.t("check.doneTitle");
    if (!items.length) {
        window
            .showLoading(title, "")
            .done(
                cancelled
                    ? window.t("check.cancelledNoIssues")
                    : window.t("check.doneBody"),
                "ok",
                undefined,
                title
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
    if (hasRateLimit) tips.push(window.t("check.tipRateLimit"));
    if (hasAbuse) tips.push(window.t("check.tipAbuse"));
    if (window._hasChallenge) tips.push(window.t("check.tipChallenge"));
    window._hasChallenge = false;
    if (window._hasPrivateBlocked) tips.push(window.t("check.tipPrivate"));
    window._hasPrivateBlocked = false;
    if (window._hasNetworkError) tips.push(window.t("check.tipNetwork"));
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
            heading(window.t("check.tipHeading")) +
            lines(tips) +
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
                ? heading(
                      window.escapeHtml(g.name),
                      window.t("check.groupCount", { count: g.lines.length })
                  )
                : "") +
            lines(g.lines) +
            "</div>";
    });
    window._makeToast(
        window.t("check.errorCountTitle", {
            title: title,
            count: items.length
        }),
        body,
        "bg-err",
        "toast-error-body",
        0
    );
}
