// 规则状态：{ message, level } → 渲染信息
// level: ""（无等级）| warn | error | removed
function statusInfo(status) {
  if (!status || !status.message) return null;
  var level = status.level || "";
  var dot = "bg-warning";
  var nameClass = "";
  if (level === "error") {
    dot = "bg-danger";
  } else if (level === "removed") {
    dot = "bg-danger";
    nameClass = "line-through";
  }
  return {
    message: status.message,
    level: level,
    nameClass: nameClass,
    dotHTML:
      '<span class="inline-block w-2 h-2 rounded-pill ' +
      dot +
      ' align-middle"></span>'
  };
}

// 检查完成后，为"带等级"的规则状态弹 toast（无等级不弹）
function showStatusToasts(detail) {
  (detail || []).forEach(function (d) {
    var st = statusInfo(d.status);
    if (!st || !st.level) return;
    var warn = st.level === "warn";
    window.createToast({
      title: escapeHtml(d.name || d.app_id || ""),
      body: escapeHtml(st.message),
      titleClass: warn ? "bg-toast-warning" : "bg-toast-error",
      bodyClass: warn ? "bg-toast-warning/80" : "bg-toast-error/80",
      duration: warn ? 5 : 0,
      replace: false
    });
  });
}
