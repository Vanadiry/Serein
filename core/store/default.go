package store

const DefaultConfigTOML = `# Serein 配置
[serein]
host = "127.0.0.1"               # 监听地址，设为 0.0.0.0 则允许局域网访问
port = 12510                     # 监听端口
api_token = ""                   # 本地 API 令牌，首次创建时自动生成；留空则不校验 POST
fetch_concurrency = 16           # 检查更新的并发数
rule_fetch_concurrency = 4       # 规则拉取的并发数
platforms = ["macos", "windows"] # 全局平台偏好，可被 Tracker 中的记录覆盖
# allow_private = false          # 是否允许访问私网与保留地址

[downloader]
# method = ["browser"]            # 下载器数组：browser | aria2 | command，按顺序回退到浏览器
# download_dir = ""              # 下载目录基础路径，留空则跟随下载器
# aria2.endpoint = "http://127.0.0.1:6800/jsonrpc" # JSON-RPC 地址
# aria2.secret = "xxx"            # 密钥
# command.args = ["aria2c", "{url}"] # 第一项为程序路径，{url} 会替换为下载链接，路径可包含空格

[access]
# token.github = "github_xxx"    # GitHub 令牌，用于提升请求限制，对所有发往 api.github.com 的请求生效

# [rule_values]                  # 规则变量，用于填充规则中的自定义变量
# app_id.values = "xxx"

[proxy]
host = ""                        # HTTP 代理，留空则不启用
port = 0

[sources]
# 规则源，默认为 Vanadiry 维护的规则源。你可以添加更多 url
rules = [
    "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/_source.json",
]
# 可选：本地开发目录，用于校验数据。若你不是开发者，无须配置此项。
# source_dev = ["~/Project/SereinRulesList"]
# 动态配置，用于热更新前端参数与版本处理行为，可填写多个 url 或本地路径
profiles = [
    "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/profile.json",
]
`

const DefaultTrackerTOML = `# Serein Tracker
display_name = "新建追踪列表" # 可选，仅供前端展示
# order = 1                   # 可选，排序（数字小的在前）
# type = "app"                # 可选，类型："app"（默认）或 "msvsix"（VSCode 扩展）
# download_dir = ""           # 可选，Tracker 默认下载目录，留空则继承工作区/全局设置

# [[tracker]]
# app_id = "abc-123"
# platforms = ["macos"]       # 未指定则使用config.toml中的platforms
# download_dir = ""           # 可选，条目级下载目录，覆盖 Tracker 默认目录

# [[tracker]]
# app_id = "def-456"
`

const DefaultProfileJSON = `{
    "profile_id": "official",
    "known_extensions": [
        "exe",
        "zip",
        "dmg",
        "pkg",
        "msi",
        "msix",
        "msixbundle",
        "apk",
        "deb",
        "rpm",
        "AppImage",
        "tar.gz",
        "tar.xz",
        "txz",
        "tar.bz2",
        "gz",
        "bz2",
        "xz",
        "7z",
        "rar",
        "ipa",
        "iso",
        "jar",
        "ttf",
        "otf",
        "ttc",
        "woff",
        "woff2"
    ],
    "version_prefixes": [
        "v",
        "V",
        "Version ",
        "v-",
        "V-",
        "ver-",
        "Ver-"
    ],
    "version_suffixes": [
        "\n",
        " "
    ]
}
`
