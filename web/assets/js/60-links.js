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
    var ld = showLoading("下载", "正在发送到下载器...");
    try {
        var res = await apiPost("/api/call/downloader", { url: url });
        var failed = !res || !!res.error || res.status === "error";
        ld.done(
            res && res.message ? res.message : "",
            failed ? "err" : "ok",
            undefined,
            failed ? "下载失败" : "下载"
        );
    } catch (e) {
        ld.done("请求失败：无法连接后端", "err", 0, "下载失败");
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
            '" class="cursor-pointer" data-tip="' +
            escapeAttr(commandTip) +
            '" onmouseenter="showTooltip(event)" onmouseleave="hideTooltip()"' +
            ' onclick="event.stopPropagation();copyCommandText(this.dataset.dl)">' +
            innerHTML +
            "</span>"
        );
    }
    var parts = href.split("/");
    var filename = parts[parts.length - 1];
    var tipHTML =
        escapeHtml(parts.slice(0, -1).join("/")) +
        "/" +
        '<span class="text-ok font-semibold">' +
        escapeHtml(filename) +
        "</span>";
    var hrefAttr = escapeAttr(href);
    var dl = opts.proxy || href;
    var attrs =
        ' href="' +
        hrefAttr +
        '" data-url="' +
        hrefAttr +
        '" data-dl="' +
        escapeAttr(dl) +
        '" class="no-underline" data-tip="' +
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
function openLinksModal(appId, site) {
    var r =
        typeof checkResults !== "undefined" && checkResults
            ? checkResults[appId]
            : null;
    if (!site && r) site = r.official_website;

    var items = [];
    var notes = [];
    if (site) {
        items.push({ label: "官网", url: site });
    } else {
        notes.push("无官网");
    }

    if (!r || !r.platforms || Object.keys(r.platforms).length === 0) {
        notes.push("尚未检查更新，暂无下载地址");
    } else {
        var oses = Object.keys(r.platforms).sort(cmpPlatform);
        var noLink = [];
        var any = false;
        oses.forEach(function (os) {
            var p = r.platforms[os];
            var urls = typeof p.url === "string" ? [p.url] : p.url || [];
            var proxies =
                typeof p.proxy_url === "string"
                    ? [p.proxy_url]
                    : p.proxy_url || [];
            if (urls.length === 0) {
                noLink.push(os);
                return;
            }
            urls.forEach(function (u, i) {
                any = true;
                items.push({
                    label: p.is_command ? os + " · 命令" : os,
                    url: u,
                    command: !!p.is_command
                });
                if (!p.is_command && proxies[i])
                    items.push({ label: os + " · 代理", url: proxies[i] });
            });
        });
        if (!any) notes.push("无下载地址");
        else if (noLink.length > 0)
            notes.push("无下载地址：" + noLink.join("、"));
    }

    var body = items
        .map(function (it, i) {
            return linkItem(it, i === 0);
        })
        .join("");
    body += notes
        .map(function (n) {
            return (
                '<div class="text-xs text-sub px-1 py-1.5">' +
                escapeHtml(n) +
                "</div>"
            );
        })
        .join("");

    showModal(
        '<div class="flex items-center justify-between mb-3">' +
            '<div class="text-base font-bold">官网/下载地址</div>' +
            '<button onclick="closeModal(this.closest(\'.fixed\'))" class="w-7 h-7 flex items-center justify-center rounded-control border border-bord bg-transparent text-sub cursor-pointer hover:bg-active hover:text-text">&times;</button>' +
            "</div>" +
            '<div class="max-h-[70vh] overflow-y-auto -mr-2 pr-2">' +
            body +
            "</div>",
        true
    );
}

function linkItem(it, autofocus) {
    var raw = escapeAttr(it.command ? it.url : absoluteUrl(it.url));
    var cls =
        'class="px-2.5 py-1 rounded-chip border border-bord bg-transparent text-sub text-xs cursor-pointer hover:bg-active hover:text-text"';
    var copyBtn =
        '<button data-url="' +
        raw +
        (autofocus ? " data-autofocus" : "") +
        ' onclick="copyLink(this)" ' +
        cls +
        ">复制</button>";
    var openBtn = it.command
        ? ""
        : '<button data-url="' +
          raw +
          '" onclick="openUrl(this.dataset.url)" ' +
          cls +
          ">打开</button>";
    return (
        '<div class="mb-5">' +
        '<div class="flex items-center justify-between mb-1.5">' +
        '<div class="text-sm text-text font-medium">' +
        escapeHtml(it.label) +
        "</div>" +
        '<div class="flex gap-2">' +
        copyBtn +
        openBtn +
        "</div>" +
        "</div>" +
        '<input value="' +
        raw +
        '" spellcheck="false" class="input w-full">' +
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
        else reject(new Error("复制失败"));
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
            apply("已复制");
        },
        function () {
            apply("复制失败");
        }
    );
}

function copyLink(btn) {
    copyButton(btn);
}

function copyCommandText(text) {
    copyToClipboard(text).then(
        function () {
            _makeToast("已复制命令", escapeHtml(text), "bg-ok", "bg-ok/80", 3);
        },
        function () {
            _makeToast("复制失败", "未能写入剪贴板", "bg-err", "bg-err/80", 5);
        }
    );
}

// 外部地址弹窗（桌面壳内无法拉起浏览器时展示）
function externalUrlModal(url, opts) {
    opts = opts || {};
    var urlAttr = escapeAttr(url);
    var cancelBtn =
        '<button onclick="closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">取消</button>';
    var copyBtn =
        '<button data-url="' +
        urlAttr +
        '" onclick="copyButton(this)" class="flex-1 px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">复制链接</button>';
    var openBtn =
        '<button data-url="' +
        urlAttr +
        '" onclick="openUrl(this.dataset.url);closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-2 rounded-control bg-accent text-white text-sm font-semibold cursor-pointer hover:opacity-90">打开</button>';
    var extra = opts.showDownloader
        ? '<button data-url="' +
          urlAttr +
          '" onclick="downloadFile(this.dataset.url);closeModal(this.closest(\'.fixed\'))" class="w-full px-4 py-2 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">仍然发送到下载器</button>'
        : "";
    showModal(
        '<div class="text-base font-bold mb-3">外部地址</div>' +
            '<p class="text-text text-sm mb-3 leading-relaxed">' +
            opts.text +
            "</p>" +
            '<p class="select-text text-text text-xs break-all bg-bg rounded-control px-3 py-2 border border-bord-mid mb-4 leading-relaxed">' +
            escapeHtml(url) +
            "</p>" +
            '<div class="flex gap-2">' +
            cancelBtn +
            copyBtn +
            openBtn +
            "</div>" +
            extra
    );
}

// 非白名单下载链接弹窗
function openDownloadPage(url) {
    externalUrlModal(url, {
        text: "此链接看起来不是一个常见的文件，或许是一个网页而非安装包。<br />是否要在外部浏览器打开？",
        showDownloader: isLocalAccess() && hasDownloader()
    });
}

function openExternalUrl(url) {
    externalUrlModal(url, {
        text: "将会在浏览器中打开此链接。",
        showDownloader: false
    });
}
