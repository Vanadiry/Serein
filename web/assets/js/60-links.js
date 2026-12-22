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
    var commandTip = window.highlightLink(command, {
      kind: "command",
      tone: "success"
    });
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
  var tipHTML = window.highlightLink(href);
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
        typeof p.proxy_url === "string" ? [p.proxy_url] : p.proxy_url || [];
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
        '<div class="text-xs text-sub px-2 py-1.5">' + escapeHtml(n) + "</div>"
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
    '<button type="button" data-modal-close aria-label="' +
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
    window.highlightLink(
      url,
      it.command
        ? { kind: "command", tone: "success" }
        : { hostOnly: !!it.hostOnly }
    ) +
    "</span>" +
    '<span class="flex items-center gap-0.5 shrink-0">' +
    copyBtn +
    openBtn +
    "</span>" +
    "</div>"
  );
}

function copyLink(btn) {
  window.copyButton(btn);
}

function copyCommandText(text) {
  window.copyToClipboard(text).then(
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

// 非白名单下载链接弹窗：用 web-base modal 组合块拼装，保留“仍然发送到下载器”
function openDownloadPage(url) {
  var urlAttr = escapeAttr(url);
  var showDownloader = isLocalAccess() && hasDownloader();
  var footer =
    '<button type="button" data-url="' +
    urlAttr +
    '" data-autofocus data-external-copy class="wb-btn flex-1">' +
    escapeHtml(t("common.copy")) +
    "</button>" +
    '<button type="button" data-external-open class="wb-btn wb-btn-primary flex-1">' +
    escapeHtml(t("links.open")) +
    "</button>" +
    (showDownloader
      ? '<button type="button" data-external-download class="wb-btn w-full">' +
        escapeHtml(t("links.sendAnyway")) +
        "</button>"
      : "");
  var modal = window.createModal({
    title: t("links.externalUrl"),
    subtitle: t("links.externalOpenHint"),
    body: window.modalLinkRow(url),
    footer: footer,
    headerDivider: true
  });
  var copyBtn = modal.querySelector("[data-external-copy]");
  if (copyBtn) {
    copyBtn.onclick = function () {
      window.copyButton(copyBtn, url);
    };
  }
  var openBtn = modal.querySelector("[data-external-open]");
  if (openBtn) {
    openBtn.onclick = function () {
      openUrl(url);
      window.closeModal(modal);
    };
  }
  var downloadBtn = modal.querySelector("[data-external-download]");
  if (downloadBtn) {
    downloadBtn.onclick = function () {
      downloadFile(url);
      window.closeModal(modal);
    };
  }
}
