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
