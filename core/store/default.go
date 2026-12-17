package store

const DefaultConfigTOML = `# Serein 配置
[serein]
host = "127.0.0.1"                # 监听地址，设为 0.0.0.0 则允许局域网访问
port = 12510                      # 监听端口

# 可选：本地开发规则源，规则页提供校验。若你不是开发者，无须配置此项。
# rule_source_dev = "~/Project/SereinRulesList/_source.json" 

[tracker]
platforms = ["macos", "windows"]  # 全局平台偏好，可被 Tracker 中的记录覆盖

[download]
concurrency = 8                   # 检查更新时的并发数
# downloader = ["browser"]        # 下载器数组：browser | ndm | aria2 | command，按顺序回退到浏览器

# [download.aria2]
# endpoint = "http://127.0.0.1:6800/jsonrpc" # JSON-RPC 地址
# secret = "xxx"                             # 密钥

# [download.command]
# args = ["aria2c", "{url}"]                 # 第一项为程序路径，{url} 会替换为下载链接，路径可包含空格

[access]
# allow_private = false           # 是否允许访问私网与保留地址
# github_token = "github_xxx"     # GitHub 令牌，用于提升请求限制，对所有发往 api.github.com 的请求生效

# [rule_values]                   # 规则变量，用于填充规则中的自定义变量
# app_id.values = "xxx"

[proxy]
host = ""                         # HTTP 代理，留空则不启用
port = 0

[[rule_sources]]                  # 规则源，默认为 Vanadiry 维护的规则源。你可以添加新的 url 来指定更多
url = "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/_source.json"
# [[rule_sources]]                # 规则源 2
# url = "https://xxx.xx/"

[profile]                         # 动态配置，指向一个 profile.json 文件，用于热更新前端参数
url = "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/profile.json"
`

const DefaultTrackerTOML = `# Serein Tracker
display_name = "新建追踪列表"    # 可选，仅供前端展示
# order = 1                    # 可选，排序（数字小的在前）
# type = "app"              # 可选，类型："app"（默认）或 "msvsix"（VSCode 扩展）

# [[tracker]]
# app_id = "abc-123"
# platforms = ["macos"]        # 未指定则使用config.toml中的platforms

# [[tracker]]
# app_id = "def-456"
`

const DefaultProfileJSON = `{
    "version": 0,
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
