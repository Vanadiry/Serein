// 本地 API 的 POST 请求统一带上令牌
(function () {
  if (!window.SEREIN_API_TOKEN || !window.fetch) return;
  var origFetch = window.fetch;
  window.fetch = function (input, init) {
    var url = typeof input === "string" ? input : (input && input.url) || "";
    var local =
      url.indexOf("/api/") === 0 ||
      url.indexOf(location.origin + "/api/") === 0;
    if (!local) return origFetch.call(window, input, init);
    var opts = init || {};
    if (String(opts.method || "GET").toUpperCase() !== "POST") {
      return origFetch.call(window, input, init);
    }
    var headers;
    if (opts.headers) {
      headers = new Headers(opts.headers);
    } else if (typeof Request !== "undefined" && input instanceof Request) {
      headers = new Headers(input.headers);
    } else {
      headers = new Headers();
    }
    headers.set("X-Serein-Token", window.SEREIN_API_TOKEN);
    opts = Object.assign({}, opts, { headers: headers });
    return origFetch.call(window, input, opts);
  };
})();

// API
async function api(path) {
  const r = await fetch(API + path);
  return _handleResponse(r);
}
async function apiPost(path, body, signal) {
  const r = await fetch(API + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
    signal: signal
  });
  return _handleResponse(r);
}
// fetch 本身失败（后端未启动、连接中断）不会走到 _handleResponse，单独提示一次
function showRequestError() {
  window.showError(t("errors.requestFailed"));
}

// 统一处理响应：非 2xx 弹一次错误提示
async function _handleResponse(r) {
  var data = null;
  try {
    data = await r.json();
  } catch (e) {
    data = null;
  }
  if (!r.ok) {
    var msg =
      (data && data.error) || t("errors.requestStatus", { status: r.status });
    window.showError(escapeHtml(msg));
  }
  return data;
}
