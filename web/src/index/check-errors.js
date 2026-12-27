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
    var msg = window.escapeHtml(rawMsg);
    if (/^HTTP 403/.test(msg)) {
      msg = window.isChallengeError(rawMsg)
        ? "HTTP 403 (Challenge)"
        : "HTTP 403";
    }
    var label =
      '<span class="text-warning">' +
      window.escapeHtml(e.name || e.app_id || "") +
      "</span>";
    if (e.os) {
      label +=
        ' <span class="text-white" style="opacity:.85">[' +
        window.escapeHtml(e.os) +
        "]</span>";
    }
    out.push({
      workspace: e.workspace_name || e.workspace_id || "",
      tracker: e.tracker || "",
      text: label + ": " + msg,
      raw: rawMsg
    });
  });
  return out;
}

export function showCheckDone(cancelled, errs, overflow, empty, lost) {
  if (lost) {
    window.showError(window.t("check.lostBody"));
    return;
  }
  if (empty) {
    window.createToast({
      title: window.t("common.success"),
      body: window.t("check.emptyBody"),
      titleClass: "bg-toast-success",
      bodyClass: "bg-toast-success/80",
      duration: 5,
      replace: false
    });
    return;
  }
  var items = formatCheckErrors(errs);
  var title = cancelled
    ? window.t("check.cancelledTitle")
    : window.t("check.doneTitle");
  if (!items.length) {
    window.createToast({
      title: title,
      body: cancelled
        ? window.t("check.cancelledNoIssues")
        : window.t("check.doneBody"),
      titleClass: "bg-toast-success",
      bodyClass: "bg-toast-success/80",
      duration: 5,
      replace: false
    });
    return;
  }
  var tips = window
    .errorHintKeys(
      items.map(function (e) {
        return e.raw;
      })
    )
    .map(function (key) {
      return window.t(key);
    });

  var heading = function (title, count) {
    return (
      '<div class="check-error-heading">' +
      title +
      (count ? '<span class="check-error-count">' + count + "</span>" : "") +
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
  var workspaceSet = {};
  items.forEach(function (it) {
    if (it.workspace) workspaceSet[it.workspace] = true;
  });
  var showWorkspace = Object.keys(workspaceSet).length > 1;
  var groups = [];
  var byName = {};
  items.forEach(function (it) {
    var key =
      (showWorkspace ? it.workspace || "" : "") + "\u0000" + (it.tracker || "");
    if (!byName[key]) {
      var name = it.tracker || "";
      if (showWorkspace && it.workspace) {
        name = name ? it.workspace + " / " + name : it.workspace;
      }
      byName[key] = { name: name, lines: [] };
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
  window.createToast({
    title: window.t("check.errorCountTitle", {
      title: title,
      count: items.length
    }),
    body: body,
    titleClass: "bg-toast-error",
    bodyClass: "toast-error-body",
    duration: 0,
    replace: false
  });
}
