import { showCheckDone } from "./check-errors.js";

export function triggerDevDebug() {
    window._makeToast("完成", "这是一条完成提示。", "bg-ok", "bg-ok/80", 5);
    window._makeToast(
        "警告",
        "这是一条警告提示，会在数秒后自动消失。",
        "bg-warn",
        "bg-warn/80",
        8
    );
    window._makeToast("错误", "这是一条错误提示。", "bg-err", "bg-err/80", 0);
    var errs = [
        {
            tracker: "桌面：开发",
            app_id: "Blender",
            name: "Blender",
            os: "macos",
            message: "HTTP 403 Just a moment"
        },
        {
            tracker: "桌面：开发",
            app_id: "Blender",
            name: "Blender",
            os: "windows",
            message: "HTTP 403 (Challenge)"
        },
        {
            tracker: "桌面：开发",
            app_id: "Godot",
            name: "Godot",
            os: "macos",
            message: "未能匹配到 d_position 的下载链接"
        },
        {
            tracker: "桌面：开发",
            app_id: "Ghostty",
            name: "Ghostty",
            os: "macos",
            message:
                'Get "https://api.github.com/repos/ghostty-org/ghostty/tags?per_page=1": dial tcp 20.205.243.168:443: i/o timeout'
        },
        {
            tracker: "桌面：开发",
            app_id: "Example",
            name: "Example",
            os: "linux",
            message: "api.example.com 解析到私网地址 127.0.0.1，已拦截"
        },
        {
            tracker: "移动：iOS",
            app_id: "PowerShell",
            name: "PowerShell",
            os: "windows",
            message:
                'github: Get "https://api.github.com/repos/PowerShell/PowerShell/releases?per_page=3": dial tcp 20.205.243.168:443: i/o timeout'
        },
        {
            tracker: "移动：iOS",
            app_id: "OrbStack",
            name: "OrbStack",
            os: "macos",
            message:
                "net/http: request canceled (Client.Timeout or context cancellation while reading body)"
        },
        {
            tracker: "移动：iOS",
            app_id: "Docker Desktop",
            name: "Docker Desktop",
            os: "macos",
            message:
                'Get "https://desktop.docker.com/mac/main/arm64/appcast.xml": read tcp: connection reset by peer'
        },
        {
            tracker: "字体：中文",
            app_id: "RateLimit",
            name: "RateLimit",
            os: "windows",
            message: "API rate limit exceeded"
        }
    ];
    setTimeout(function () {
        showCheckDone(false, errs, 0, false, false);
    }, 250);
}
