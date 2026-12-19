var _tooltipEl = null;
function _ensureTooltip() {
    if (!_tooltipEl) {
        _tooltipEl = document.createElement("div");
        _tooltipEl.className =
            "fixed bg-surface-raised border border-bord-strong text-xs text-sub rounded-control px-3 py-2 shadow-overlay pointer-events-none z-[200] transition-opacity duration-150";
        _tooltipEl.style.display = "none";
        _tooltipEl.style.opacity = "0";
        _tooltipEl.style.lineHeight = "1.4";
        document.body.appendChild(_tooltipEl);
    }
    return _tooltipEl;
}

function _positionTooltip(e) {
    var tip = _ensureTooltip();
    var maxW = window.innerWidth - 32;
    var rect = e.target.getBoundingClientRect();

    // 先隐藏，测量自然宽度后再决定是否换行
    tip.style.opacity = "0";
    tip.style.display = "block";
    tip.style.visibility = "hidden";
    tip.style.whiteSpace = "nowrap";
    tip.style.maxWidth = "";
    tip.style.wordBreak = "";
    tip.style.overflowWrap = "";
    tip.style.left = "0px";
    tip.style.top = "0px";
    tip.style.transform = "";
    tip.style.right = "";

    // 测量自然单行宽度
    var naturalW = tip.getBoundingClientRect().width;
    if (naturalW > maxW) {
        tip.style.maxWidth = maxW + "px";
        tip.style.whiteSpace = "normal";
        tip.style.overflowWrap = "break-word";
    }

    // 定位
    var left = rect.left + rect.width / 2;
    var above = true;
    tip.style.left = left + "px";
    tip.style.top = rect.top - 8 + "px";
    tip.style.transform = "translate(-50%, -100%)";
    tip.style.visibility = "";

    var tipRect = tip.getBoundingClientRect();
    // 顶部溢出：翻转到元素下方
    if (tipRect.top < 16) {
        tip.style.top = rect.bottom + 8 + "px";
        tip.style.transform = "translate(-50%, 0)";
        above = false;
        tipRect = tip.getBoundingClientRect();
    }
    if (tipRect.right > window.innerWidth - 16) {
        tip.style.left = "auto";
        tip.style.right = "16px";
        tip.style.transform = above ? "translate(0, -100%)" : "translate(0, 0)";
    }
    if (tipRect.left < 16) {
        tip.style.left = "16px";
        tip.style.transform = above ? "translate(0, -100%)" : "translate(0, 0)";
    }

    tip.style.opacity = "1";
}

function showTooltip(e, html) {
    // 若 html 未传，从 data-tip 读取
    if (!html && e && e.target) {
        var el = e.target.closest("[data-tip]");
        if (el) html = el.getAttribute("data-tip");
    }
    if (!html) return;
    _ensureTooltip().innerHTML = html;
    _positionTooltip(e);
}

function hideTooltip() {
    if (_tooltipEl) {
        _tooltipEl.style.opacity = "0";
    }
}

// 下载链接白名单
function isDirectDownload(href) {
    return DOWNLOAD_EXTS.test(href);
}

async function downloadFile(url) {
    url = absoluteUrl(url);
    var ld = showLoading(t("links.downloadTitle"), t("links.sending"));
    try {
        var res = await apiPost("/api/call/downloader", { url: url });
        var failed = !res || !!res.error || res.status === "error";
        ld.done(
            res && res.message ? res.message : "",
            failed ? "err" : "ok",
            undefined,
            failed ? t("links.downloadFailed") : t("links.downloadTitle")
        );
    } catch (e) {
        ld.done(t("errors.requestFailed"), "err", 0, t("links.downloadFailed"));
    }
}

function linkWithTooltip(href, innerHTML, os, opts) {
    opts = opts || {};
    if (opts.command) {
        var command = String(href);
        var space = command.search(/\s/);
        var first = space < 0 ? command : command.slice(0, space);
        var rest = space < 0 ? "" : command.slice(space);
        var commandTip =
            '<span class="text-ok font-semibold">' +
            escapeHtml(first) +
            "</span>" +
            escapeHtml(rest);
        return (
            "<span" +
            ' data-dl="' +
            escapeAttr(command) +
            '" class="cursor-pointer inline-flex items-center justify-center w-7 h-7 shrink-0" data-tip="' +
            escapeAttr(commandTip) +
            '" onmouseenter="showTooltip(event)" onmouseleave="hideTooltip()"' +
            ' onclick="event.stopPropagation();copyCommandText(this.dataset.dl)">' +
            innerHTML +
            "</span>"
        );
    }
    var tipHTML = highlightLinkText(href, false);
    var hrefAttr = escapeAttr(href);
    var dl = opts.proxy || href;
    var attrs =
        ' href="' +
        hrefAttr +
        '" data-url="' +
        hrefAttr +
        '" data-dl="' +
        escapeAttr(dl) +
        '" class="no-underline inline-flex items-center justify-center w-7 h-7 shrink-0" data-tip="' +
        escapeAttr(tipHTML) +
        '" onmouseenter="showTooltip(event)" onmouseleave="hideTooltip()"';
    var method = opts.method || "";
    var canDownload = isLocalAccess() && hasDownloader();
    var action;
    if (method === "browser") {
        action = "openUrl(this.dataset.dl)";
    } else if (method === "downloader") {
        action = canDownload
            ? "downloadFile(this.dataset.dl)"
            : "openUrl(this.dataset.dl)";
    } else if (os === "msvsix" || os === "openvsx" || isDirectDownload(href)) {
        action = canDownload
            ? "downloadFile(this.dataset.dl)"
            : "openUrl(this.dataset.dl)";
    } else {
        action = "openDownloadPage(this.dataset.dl)";
    }
    return (
        "<a" +
        attrs +
        ' onclick="event.stopPropagation();event.preventDefault();' +
        action +
        '">' +
        innerHTML +
        "</a>"
    );
}

// 链接弹窗：官网 + 各平台下载链接（含代理链接）
function openLinksModal(appId, site, appName) {
    var r =
        typeof checkResults !== "undefined" && checkResults
            ? checkResults[appId]
            : null;
    if (!site && r) site = r.official_website;

    var sections = [];
    var notes = [];
    if (site) {
        sections.push({
            title: t("links.officialWebsite"),
            items: [{ url: site, hostOnly: true }]
        });
    } else {
        notes.push(t("links.noOfficial"));
    }

    if (!r || !r.platforms || Object.keys(r.platforms).length === 0) {
        notes.push(t("links.notChecked"));
    } else {
        var oses = Object.keys(r.platforms).sort(cmpPlatform);
        var noLink = [];
        oses.forEach(function (os) {
            var p = r.platforms[os];
            var urls = typeof p.url === "string" ? [p.url] : p.url || [];
            var proxies =
                typeof p.proxy_url === "string"
                    ? [p.proxy_url]
                    : p.proxy_url || [];
            if (urls.length === 0) {
                noLink.push(platformLabel(os));
                return;
            }
            var rows = [];
            urls.forEach(function (u, i) {
                rows.push({
                    url: u,
                    command: !!p.is_command,
                    tag: ""
                });
                if (!p.is_command && proxies[i]) {
                    rows.push({
                        url: proxies[i],
                        command: false,
                        tag: t("links.proxyTag")
                    });
                }
            });
            sections.push({
                title: platformLabel(os),
                os: os,
                items: rows
            });
        });
        if (noLink.length > 0) {
            notes.push(
                t("links.noLinksWith", {
                    items: noLink.join(t("common.listSeparator"))
                })
            );
        } else if (sections.length === 0) {
            notes.push(t("links.noLinks"));
        }
    }

    var first = true;
    var body = sections
        .map(function (sec) {
            var title =
                (sec.os ? window.platformIcon(sec.os, "w-4 h-4") : "") +
                '<span class="text-xs font-semibold text-sub">' +
                escapeHtml(sec.title) +
                "</span>";
            var rows = sec.items
                .map(function (it) {
                    var autofocus = first;
                    first = false;
                    return linkRow(it, autofocus);
                })
                .join("");
            return (
                '<div class="mb-3 last:mb-0">' +
                '<div class="flex items-center gap-2 mb-1 px-2">' +
                title +
                "</div>" +
                '<div class="flex flex-col">' +
                rows +
                "</div>" +
                "</div>"
            );
        })
        .join("");
    body += notes
        .map(function (n) {
            return (
                '<div class="text-xs text-sub px-2 py-1.5">' +
                escapeHtml(n) +
                "</div>"
            );
        })
        .join("");

    var displayName = appName || (r && r.name) || appId || "";
    var subtitle =
        displayName && appId && displayName !== appId
            ? t("index.nameWithId", { name: displayName, id: appId })
            : displayName;
    var html =
        '<div class="flex flex-col max-h-[72vh]">' +
        '<div class="flex items-center justify-between gap-4 pl-2 pb-2.5 mb-2.5 border-b border-bord-light shrink-0">' +
        '<div class="min-w-0">' +
        '<div class="text-base font-bold">' +
        escapeHtml(t("links.modalTitle")) +
        "</div>" +
        (subtitle
            ? '<div class="text-xs text-sub truncate mt-0.5">' +
              escapeHtml(subtitle) +
              "</div>"
            : "") +
        "</div>" +
        '<button type="button" onclick="closeModal(this.closest(\'.fixed\'))" aria-label="' +
        escapeAttr(t("common.close")) +
        '" class="modal-close"><img src="/assets/svg/close.svg" alt="" draggable="false"></button>' +
        "</div>" +
        '<div class="overflow-y-auto min-h-0">' +
        body +
        "</div>" +
        "</div>";
    var modal = showModal(html, true);
    Array.prototype.forEach.call(
        modal.querySelectorAll(".link-row"),
        setupLinkRowHover
    );
}

// 链接行悬浮展开动画
function setupLinkRowHover(row) {
    var anim = null;
    function expand(open) {
        var oldH = row.getBoundingClientRect().height;
        if (anim) {
            anim.cancel();
            anim = null;
        }
        row.classList.toggle("is-expanded", open);
        var newH = row.getBoundingClientRect().height;
        if (
            Math.abs(newH - oldH) < 0.5 ||
            (window.matchMedia &&
                window.matchMedia("(prefers-reduced-motion: reduce)").matches)
        ) {
            row.style.overflow = "";
            return;
        }
        row.style.overflow = "hidden";
        var current = row.animate(
            [{ height: oldH + "px" }, { height: newH + "px" }],
            { duration: 180, easing: "ease" }
        );
        anim = current;
        current.onfinish = function () {
            if (anim === current) {
                anim = null;
                row.style.overflow = "";
            }
        };
        current.oncancel = function () {
            if (anim === current) anim = null;
        };
    }
    row.addEventListener("mouseenter", function () {
        expand(true);
    });
    row.addEventListener("mouseleave", function () {
        expand(false);
    });
}

function highlightLinkText(text, isCommand, hostOnly) {
    var s = String(text || "");
    if (isCommand) {
        var space = s.search(/\s/);
        if (space < 0) {
            return (
                '<span class="text-ok font-semibold">' +
                escapeHtml(s) +
                "</span>"
            );
        }
        return (
            '<span class="text-ok font-semibold">' +
            escapeHtml(s.slice(0, space)) +
            "</span>" +
            escapeHtml(s.slice(space))
        );
    }
    var ranges = [];
    try {
        var u = new URL(s);
        var schemeEnd = s.indexOf("://");
        var hostStart = schemeEnd >= 0 ? schemeEnd + 3 : 0;
        var hostEnd = hostStart;
        while (hostEnd < s.length && "/?#".indexOf(s[hostEnd]) < 0) hostEnd++;
        var host = s.slice(hostStart, hostEnd);
        if (host) ranges.push([hostStart, hostEnd]);
        var pathEnd = s.length;
        var q = s.search(/[?#]/);
        if (q >= 0) pathEnd = q;
        var slash = s.lastIndexOf("/", pathEnd - 1);
        if (!hostOnly && slash >= hostEnd && slash + 1 < pathEnd) {
            ranges.push([slash + 1, pathEnd]);
        }
    } catch (e) {}
    if (!ranges.length) return escapeHtml(s);
    var out = "";
    var pos = 0;
    ranges.forEach(function (r) {
        if (r[0] > pos) out += escapeHtml(s.slice(pos, r[0]));
        out +=
            '<span class="text-ok font-semibold">' +
            escapeHtml(s.slice(r[0], r[1])) +
            "</span>";
        pos = r[1];
    });
    out += escapeHtml(s.slice(pos));
    return out;
}

function linkRow(it, autofocus) {
    var url = it.command ? String(it.url) : absoluteUrl(it.url);
    var urlAttr = escapeAttr(url);
    var cls =
        "shrink-0 px-2 py-1 rounded-chip border-0 bg-transparent text-xs cursor-pointer hover:bg-active transition-colors";
    var copyBtn =
        '<button data-url="' +
        urlAttr +
        (autofocus ? " data-autofocus" : "") +
        '" onclick="copyLink(this)" class="' +
        cls +
        ' text-sub hover:text-text">' +
        escapeHtml(t("common.copy")) +
        "</button>";
    var openBtn = it.command
        ? ""
        : '<button data-url="' +
          urlAttr +
          '" onclick="openUrl(this.dataset.url)" class="' +
          cls +
          ' text-accent">' +
          escapeHtml(t("links.open")) +
          "</button>";
    var tag = it.tag
        ? '<span class="shrink-0 px-1.5 py-0.5 rounded-chip bg-active text-[10px] text-sub">' +
          escapeHtml(it.tag) +
          "</span>"
        : "";
    return (
        '<div class="link-row flex items-center gap-2 min-w-0 rounded-control px-2 py-1.5 hover:bg-active transition-colors">' +
        tag +
        '<span class="link-row-url select-text text-[13px] text-text" title="' +
        urlAttr +
        '">' +
        highlightLinkText(url, it.command, it.hostOnly) +
        "</span>" +
        '<span class="flex items-center gap-0.5 shrink-0">' +
        copyBtn +
        openBtn +
        "</span>" +
        "</div>"
    );
}

// 复制文本；失败时返回 rejected promise，由调用方提示，避免假装成功
function copyToClipboard(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
        return navigator.clipboard.writeText(text);
    }
    // 非安全上下文（例如通过局域网 IP 访问）没有 Clipboard API，退回 execCommand
    return new Promise(function (resolve, reject) {
        var ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        var ok = false;
        try {
            ok = document.execCommand("copy");
        } catch (e) {
            ok = false;
        }
        ta.remove();
        if (ok) resolve();
        else reject(new Error(t("common.copyFailed")));
    });
}

// 复制按钮的通用反馈：成功「已复制」，失败「复制失败」，1.5 秒后还原
function copyButton(btn, text) {
    var original = btn.textContent;
    var apply = function (label) {
        btn.textContent = label;
        setTimeout(function () {
            btn.textContent = original;
        }, 1500);
    };
    copyToClipboard(text === undefined ? btn.dataset.url : text).then(
        function () {
            apply(t("common.copied"));
        },
        function () {
            apply(t("common.copyFailed"));
        }
    );
}

function copyLink(btn) {
    copyButton(btn);
}

function copyCommandText(text) {
    copyToClipboard(text).then(
        function () {
            _makeToast(
                t("links.commandCopied"),
                escapeHtml(text),
                "bg-ok",
                "bg-ok/80",
                3
            );
        },
        function () {
            _makeToast(
                t("common.copyFailed"),
                t("links.clipboardFailed"),
                "bg-err",
                "bg-err/80",
                5
            );
        }
    );
}

// 第三方许可弹窗
var _licensesPromise = null;
function loadLicenses() {
    if (!_licensesPromise) {
        _licensesPromise = fetch("/assets/licenses.json").then(function (r) {
            if (!r.ok) throw new Error("HTTP " + r.status);
            return r.json();
        });
    }
    return _licensesPromise;
}

async function openLicensesModal() {
    var data;
    try {
        data = await loadLicenses();
    } catch (e) {
        _licensesPromise = null;
        _makeToast(
            t("common.error"),
            t("links.licenseLoadFailed"),
            "bg-err",
            "bg-err/80",
            0
        );
        return;
    }
    var items = Array.isArray(data && data.licenses) ? data.licenses : [];
    var body = items.length
        ? items
              .map(function (it) {
                  var textKeys = Array.isArray(it.licenseText)
                      ? it.licenseText
                      : it.licenseText
                        ? [it.licenseText]
                        : [];
                  var textBlocks = "";
                  textKeys.forEach(function (key) {
                      var licenseText = data.texts && data.texts[key];
                      if (!licenseText) return;
                      textBlocks +=
                          '<div class="rounded-control border border-bord-mid bg-bg p-3 text-xs text-sub leading-relaxed whitespace-pre-wrap select-text max-h-48 overflow-y-auto">' +
                          escapeHtml(licenseText) +
                          "</div>";
                  });
                  var hasText = !!textBlocks;
                  var source = it.source || it.url || "";
                  var content =
                      '<div class="flex-1 min-w-0">' +
                      '<div class="flex items-center gap-1.5 min-w-0">' +
                      (source
                          ? '<button type="button" data-url="' +
                            escapeAttr(source) +
                            '" onclick="' +
                            (hasText
                                ? "event.preventDefault();event.stopPropagation();"
                                : "") +
                            'externalUrlModal(this.dataset.url)" class="truncate text-sm text-text hover:text-accent hover:underline cursor-pointer border-0 bg-transparent p-0">' +
                            escapeHtml(it.name || "") +
                            "</button>"
                          : '<span class="truncate text-sm text-text">' +
                            escapeHtml(it.name || "") +
                            "</span>") +
                      (it.author
                          ? '<span class="shrink-0 text-xs text-sub">' +
                            escapeHtml(
                                t("links.author", { author: it.author })
                            ) +
                            "</span>"
                          : "") +
                      "</div>" +
                      (it.subline
                          ? '<div class="mt-1 text-xs text-sub leading-relaxed break-words">' +
                            escapeHtml(it.subline) +
                            "</div>"
                          : "") +
                      "</div>" +
                      '<span class="shrink-0 text-xs text-sub">' +
                      escapeHtml(it.license || "") +
                      "</span>" +
                      (hasText
                          ? '<span class="license-chevron shrink-0 text-sub"></span>'
                          : "");
                  if (!hasText) {
                      return (
                          '<div class="license-item border-b border-bord-light last:border-0">' +
                          '<div class="flex items-center gap-3 px-2 py-2.5">' +
                          content +
                          "</div>" +
                          "</div>"
                      );
                  }
                  return (
                      '<details class="license-item border-b border-bord-light last:border-0">' +
                      '<summary class="flex items-center gap-3 px-2 py-2.5 rounded-control cursor-pointer list-none hover:bg-active transition-colors">' +
                      content +
                      "</summary>" +
                      '<div class="px-2 pb-3 flex flex-col gap-2">' +
                      textBlocks +
                      "</div>" +
                      "</details>"
                  );
              })
              .join("")
        : '<div class="text-xs text-sub px-2 py-2">' +
          escapeHtml(t("links.noLicenses")) +
          "</div>";

    showModal(
        '<div class="flex flex-col flex-1 min-h-0">' +
            '<div class="flex items-center justify-between gap-4 pl-2 pb-2.5 mb-2.5 border-b border-bord-light shrink-0">' +
            '<div class="min-w-0">' +
            '<div class="text-base font-bold">' +
            escapeHtml(t("settings.thirdPartyLicenses")) +
            "</div>" +
            '<div class="text-xs text-sub truncate mt-0.5">' +
            escapeHtml(t("links.licensesSubtitle")) +
            "</div>" +
            "</div>" +
            '<button type="button" onclick="closeModal(this.closest(\'.fixed\'))" aria-label="' +
            escapeAttr(t("common.close")) +
            '" class="modal-close"><img src="/assets/svg/close.svg" alt="" draggable="false"></button>' +
            "</div>" +
            '<div class="flex-1 min-h-0 overflow-y-auto">' +
            body +
            "</div>" +
            "</div>",
        true,
        { fill: true }
    );
}
window.openLicensesModal = openLicensesModal;

// 外部地址弹窗（桌面壳内无法拉起浏览器时展示）
function externalUrlModal(url, opts) {
    opts = opts || {};
    var urlAttr = escapeAttr(url);
    var extra = opts.showDownloader
        ? '<button type="button" data-url="' +
          urlAttr +
          '" onclick="downloadFile(this.dataset.url);closeModal(this.closest(\'.fixed\'))" class="w-full mt-2 px-4 py-1.5 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">' +
          escapeHtml(t("links.sendAnyway")) +
          "</button>"
        : "";

    showModal(
        '<div class="flex flex-col">' +
            '<div class="flex items-center justify-between gap-4 pl-2 pb-2.5 mb-2.5 border-b border-bord-light shrink-0">' +
            '<div class="min-w-0">' +
            '<div class="text-base font-bold">' +
            escapeHtml(t("links.externalUrl")) +
            "</div>" +
            (opts.text
                ? '<div class="text-xs text-sub mt-0.5 leading-relaxed">' +
                  opts.text +
                  "</div>"
                : "") +
            "</div>" +
            '<button type="button" onclick="closeModal(this.closest(\'.fixed\'))" aria-label="' +
            escapeAttr(t("common.close")) +
            '" class="modal-close"><img src="/assets/svg/close.svg" alt="" draggable="false"></button>' +
            "</div>" +
            '<div class="link-row is-expanded flex items-center gap-2 min-w-0 rounded-control px-2 py-1.5 hover:bg-active transition-colors">' +
            '<span class="link-row-url select-text text-[13px] text-text" title="' +
            urlAttr +
            '">' +
            highlightLinkText(url, false, true) +
            "</span>" +
            "</div>" +
            '<div class="flex gap-2 mt-3">' +
            '<button type="button" data-url="' +
            urlAttr +
            '" data-autofocus onclick="copyButton(this)" class="flex-1 px-4 py-1.5 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">' +
            escapeHtml(t("common.copy")) +
            "</button>" +
            '<button type="button" data-url="' +
            urlAttr +
            '" onclick="openUrl(this.dataset.url);closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-1.5 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer border-0 hover:opacity-90">' +
            escapeHtml(t("links.open")) +
            "</button>" +
            "</div>" +
            extra +
            "</div>"
    );
}

// 非白名单下载链接弹窗
function openDownloadPage(url) {
    externalUrlModal(url, {
        text: t("links.externalOpenHint"),
        showDownloader: isLocalAccess() && hasDownloader()
    });
}

function openExternalUrl(url) {
    externalUrlModal(url, {
        text: t("links.browserOpenHint"),
        showDownloader: false
    });
}
