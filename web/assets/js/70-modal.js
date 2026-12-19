// 确认弹窗
// opts: { title, okText, danger }
function confirmDialog(msg, cb, opts) {
    opts = opts || {};
    var title = opts.title
        ? '<div class="text-base font-bold mb-2">' +
          escapeHtml(opts.title) +
          "</div>"
        : "";
    var okText = opts.okText || t("common.confirm");
    var okClass = opts.danger
        ? "bg-err hover:opacity-90"
        : "bg-accent hover:opacity-90";
    var el = showModal(
        "<div>" +
            title +
            '<p class="text-sm mb-4 leading-relaxed">' +
            escapeHtml(msg) +
            "</p>" +
            '<div class="flex gap-2">' +
            '<button onclick="closeModal(this.closest(\'.fixed\'))" class="flex-1 px-4 py-1.5 rounded-control border border-bord bg-transparent text-sub text-sm cursor-pointer hover:bg-active hover:text-text">' +
            t("common.cancel") +
            "</button>" +
            '<button id="btn-confirm-exec" class="flex-1 px-4 py-1.5 rounded-control text-white text-sm font-semibold cursor-pointer ' +
            okClass +
            '">' +
            escapeHtml(okText) +
            "</button>" +
            "</div>" +
            "</div>"
    );
    var confirmBtn = el.querySelector("#btn-confirm-exec");
    confirmBtn.onclick = function () {
        // 弹窗有 200ms 淡出，淡出期间按钮仍可点击，避免双击重复执行
        if (confirmBtn.disabled) return;
        confirmBtn.disabled = true;
        closeModal(confirmBtn.closest(".fixed"));
        cb();
    };
}

// 弹窗内可聚焦元素，用于 Tab 循环
function modalFocusables(root) {
    return Array.prototype.filter.call(
        root.querySelectorAll(
            'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
        ),
        function (n) {
            return !n.disabled && n.getClientRects().length > 0;
        }
    );
}

// 弹窗
function showModal(html, wide, opts) {
    opts = opts || {};
    const el = document.createElement("div");
    el.className =
        "fixed inset-0 z-[51] flex items-center justify-center bg-scrim-soft backdrop-blur-sm transition-opacity duration-200";
    el.style.opacity = "0";
    // 只有按下和松开都落在遮罩本身才关闭。
    // 在弹窗内选中文本或拖到弹窗外面再松手时，click 的 target 也会是遮罩，
    // 只看 target 会误关（链接弹窗里选链接时很容易触发）。
    var downOnOverlay = false;
    var upOnOverlay = false;
    el.addEventListener("mousedown", function (e) {
        downOnOverlay = e.target === el;
    });
    el.addEventListener("mouseup", function (e) {
        upOnOverlay = e.target === el;
    });
    el.onclick = function (e) {
        if (e.target === el && downOnOverlay && upOnOverlay) closeModal(el);
        downOnOverlay = false;
        upOnOverlay = false;
    };
    // 关闭后把焦点还给打开弹窗的元素
    el._prevFocus = document.activeElement;
    el.addEventListener("keydown", function (e) {
        if (e.key === "Escape") {
            e.preventDefault();
            closeModal(el);
            return;
        }
        if (e.key !== "Tab") return;
        var items = modalFocusables(el);
        if (!items.length) return;
        var first = items[0];
        var last = items[items.length - 1];
        if (e.shiftKey && document.activeElement === first) {
            e.preventDefault();
            last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
            e.preventDefault();
            first.focus();
        }
    });
    const size = opts.fill
        ? "w-[800px] max-w-[calc(100vw-32px)] h-[85vh]"
        : wide
          ? "min-w-[500px] max-w-[800px]"
          : "min-w-[500px] max-w-[520px]";
    const cardCls = opts.fill
        ? "flex flex-col overflow-hidden"
        : "max-h-[85vh] overflow-y-auto";
    el.innerHTML = `<div class="bg-surface-alt border border-bord rounded-card p-4 ${size} ${cardCls} shadow-overlay transition-all duration-200" style="opacity:0;transform:scale(.95)">${html}</div>`;
    document.body.appendChild(el);
    lockScroll();
    requestAnimationFrame(function () {
        el.style.opacity = "1";
        el.firstElementChild.style.opacity = "1";
        el.firstElementChild.style.transform = "scale(1)";
        var preferred = el.querySelector("[data-autofocus]");
        if (preferred) {
            preferred.focus();
        } else {
            var items = modalFocusables(el);
            if (items.length) items[0].focus();
        }
    });
    return el;
}

function closeModal(el) {
    if (!el || el._closing) return;
    el._closing = true;
    var back = el._prevFocus;
    unlockScroll();
    el.style.opacity = "0";
    if (el.firstElementChild) {
        el.firstElementChild.style.opacity = "0";
        el.firstElementChild.style.transform = "scale(.95)";
    }
    setTimeout(function () {
        el.remove();
    }, 200);
    if (back && typeof back.focus === "function") back.focus();
}
